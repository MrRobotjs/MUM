package main

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/server/providers/plex"
	"app/server/providers/provider"
)

// autoLanguageEvent is a playback change or a newly added episode reported
// by a Plex server's live socket.
type autoLanguageEvent struct {
	Server               int64
	Added                bool
	Session, State, Item string
}

// autoLanguageAccounts is a server's accounts: names by account ID and, for
// shared accounts, their tokens. Tokens are secrets and stay in memory.
type autoLanguageAccounts struct {
	names  map[string]string
	tokens map[string]string
	read   time.Time
}

// autoLanguageRuntime holds the servers with Auto Languages on and the
// worker's short-lived memory. Live events are hints: when the queue is full
// an event is dropped and the nightly check catches up with it.
type autoLanguageRuntime struct {
	mu         sync.Mutex
	settings   map[int64]autoLanguageSettings
	events     chan autoLanguageEvent
	reloadWake chan struct{}
	nightly    chan struct{}
	// Owned by the worker goroutine.
	sessions map[string]string
	pairs    map[string]string
	added    map[string]time.Time
	accounts map[int64]autoLanguageAccounts
}

func newAutoLanguageRuntime() *autoLanguageRuntime {
	return &autoLanguageRuntime{settings: map[int64]autoLanguageSettings{}, events: make(chan autoLanguageEvent, 256), reloadWake: make(chan struct{}, 1), nightly: make(chan struct{}, 1),
		sessions: map[string]string{}, pairs: map[string]string{}, added: map[string]time.Time{}, accounts: map[int64]autoLanguageAccounts{}}
}

// Bounds on the worker's memory and on one run's work.
const (
	autoLanguageMemory      = 2000
	autoLanguageMaxEpisodes = 500
	autoLanguageAccountTTL  = time.Hour
	autoLanguageWritePause  = 50 * time.Millisecond
	autoLanguageNewWindow   = 10 * time.Minute
)

func (r *autoLanguageRuntime) reload() {
	select {
	case r.reloadWake <- struct{}{}:
	default:
	}
}

func (r *autoLanguageRuntime) wakeNightly() {
	select {
	case r.nightly <- struct{}{}:
	default:
	}
}

// offer queues a live event when the server's settings want it.
func (r *autoLanguageRuntime) offer(event autoLanguageEvent) {
	r.mu.Lock()
	s, ok := r.settings[event.Server]
	r.mu.Unlock()
	if !ok || event.Added && !s.OnNewEpisodes || !event.Added && !s.OnPlay {
		return
	}
	select {
	case r.events <- event:
	default:
	}
}

// noteAutoLanguagePlayback passes a Plex socket frame's playback changes to
// Auto Languages; noteAutoLanguageEpisodes passes its new episodes.
func (a *App) noteAutoLanguagePlayback(server int64, events []provider.PlaybackEvent) {
	for _, e := range events {
		if !e.Barrier && e.Session != "" && slices.Contains([]string{"playing", "paused", "stopped"}, e.State) {
			a.autoLanguages.offer(autoLanguageEvent{Server: server, Session: e.Session, State: e.State, Item: e.Item})
		}
	}
}

func (a *App) noteAutoLanguageEpisodes(server int64, changes []provider.LibraryChange) {
	for _, c := range changes {
		if c.Kind == "episode" && !c.Removed && plex.NumericID(c.Item) {
			a.autoLanguages.offer(autoLanguageEvent{Server: server, Added: true, Item: c.Item})
		}
	}
}

// loadAutoLanguages reads which servers have Auto Languages on.
func (a *App) loadAutoLanguages(ctx context.Context) error {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT l.server_id,l.update_level,l.update_strategy,l.on_play,l.on_new_episodes,l.nightly,l.nightly_time,l.skip_label FROM plex_auto_languages l JOIN media_servers s ON s.id=l.server_id JOIN provider_settings p ON p.provider_id=s.service_type WHERE l.enabled=1 AND s.service_type='plex' AND s.is_active=1 AND p.enabled=1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	settings := map[int64]autoLanguageSettings{}
	for rows.Next() {
		var id int64
		s := autoLanguageSettings{Enabled: true}
		if err := rows.Scan(&id, &s.UpdateLevel, &s.Strategy, &s.OnPlay, &s.OnNewEpisodes, &s.Nightly, &s.NightlyTime, &s.SkipLabel); err != nil {
			return err
		}
		settings[id] = s
	}
	if err := rows.Err(); err != nil {
		return err
	}
	a.autoLanguages.mu.Lock()
	a.autoLanguages.settings = settings
	a.autoLanguages.mu.Unlock()
	return nil
}

func (a *App) autoLanguageSettingsFor(server int64) (autoLanguageSettings, bool) {
	a.autoLanguages.mu.Lock()
	defer a.autoLanguages.mu.Unlock()
	s, ok := a.autoLanguages.settings[server]
	return s, ok
}

// autoLanguagePlex opens a Plex server with its saved token.
func (a *App) autoLanguagePlex(ctx context.Context, server int64) (*plex.Server, error) {
	s, err := a.loadServer(ctx, server)
	if err != nil {
		return nil, err
	}
	if s.Type != "plex" || !s.EffectiveActive {
		return nil, ErrNotFound
	}
	conn, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
	if err != nil {
		return nil, err
	}
	return conn.plexServer(), nil
}

// autoLanguageAccounts reads, at most hourly, the server's account names and
// shared accounts' tokens.
func (a *App) autoLanguageAccounts(ctx context.Context, server int64, owner *plex.Server) (autoLanguageAccounts, error) {
	r := a.autoLanguages
	if cached, ok := r.accounts[server]; ok && time.Since(cached.read) < autoLanguageAccountTTL {
		return cached, nil
	}
	identity, err := owner.Identity(ctx)
	if err != nil {
		return autoLanguageAccounts{}, err
	}
	tokens, err := owner.UserTokens(ctx, identity.Machine)
	if err != nil {
		return autoLanguageAccounts{}, err
	}
	names, err := owner.Accounts(ctx)
	if err != nil {
		return autoLanguageAccounts{}, err
	}
	accounts := autoLanguageAccounts{names: names, tokens: tokens, read: time.Now()}
	r.accounts[server] = accounts
	return accounts, nil
}

// autoLanguageUser is the server as one account sees it. ok is false for an
// account MUM has no token for.
func autoLanguageUser(owner *plex.Server, accounts autoLanguageAccounts, account string) (*plex.Server, string, bool) {
	name := strings.TrimSpace(accounts.names[account])
	if account == plex.OwnerAccountID {
		return owner, nameOr(name, "Owner"), true
	}
	token, ok := accounts.tokens[account]
	if !ok {
		return nil, "", false
	}
	return owner.AsUser(token), nameOr(name, "Account "+account), true
}

func nameOr(name, fallback string) string {
	if name == "" {
		return fallback
	}
	return name
}

// remember stores a key in one of the worker's bounded maps, starting over
// when it is full.
func remember(m map[string]string, key, value string) {
	if _, ok := m[key]; !ok && len(m) >= autoLanguageMemory {
		clear(m)
	}
	m[key] = value
}

// autoLanguageRun is what one change run did, for the recent changes list.
type autoLanguageRun struct {
	Updated   int
	Audio     string
	Subtitles string
}

// applyAutoLanguages copies the reference part's choice to the other
// episodes the settings cover, or to targets when given, as user.
func (a *App) applyAutoLanguages(ctx context.Context, user *plex.Server, s autoLanguageSettings, reference plex.Episode, part plex.Part, targets []plex.Episode) (autoLanguageRun, error) {
	audio, subtitle := part.Selected()
	run := autoLanguageRun{Audio: trackLabel(audio, "None"), Subtitles: trackLabel(subtitle, "Off")}
	if s.SkipLabel != "" {
		labels, err := user.ShowLabels(ctx, reference.Show)
		if err != nil {
			return run, err
		}
		for _, label := range labels {
			if strings.EqualFold(label, s.SkipLabel) {
				return run, nil
			}
		}
	}
	if targets == nil {
		scope, season := reference.Show, false
		if s.UpdateLevel == "season" {
			scope, season = reference.Season, true
		}
		episodes, err := user.Episodes(ctx, scope, season)
		if err != nil {
			return run, err
		}
		for _, e := range episodes {
			if e.ID != reference.ID && (s.Strategy == "all" || episodeAfter(reference, e)) {
				targets = append(targets, e)
			}
		}
	}
	if len(targets) > autoLanguageMaxEpisodes {
		targets = targets[:autoLanguageMaxEpisodes]
	}
	for _, target := range targets {
		episode, ok, err := user.Episode(ctx, target.ID)
		if err != nil {
			return run, err
		}
		if !ok {
			continue
		}
		changed := false
		for _, p := range episode.Parts() {
			change, ok := chooseTracks(part, p)
			if !ok {
				continue
			}
			if err := user.SetTracks(ctx, change.Part, change.Audio, change.Subtitle); err != nil {
				return run, err
			}
			changed = true
			select {
			case <-ctx.Done():
				return run, ctx.Err()
			case <-time.After(autoLanguageWritePause):
			}
		}
		if changed {
			run.Updated++
		}
	}
	return run, nil
}

// autoLanguagePlay follows a playback change: when someone plays an episode
// with a track choice not seen before, the choice is copied to the show.
func (a *App) autoLanguagePlay(ctx context.Context, e autoLanguageEvent, s autoLanguageSettings) error {
	r := a.autoLanguages
	key := strconv.FormatInt(e.Server, 10) + "|" + e.Session
	if e.State == "stopped" {
		delete(r.sessions, key)
		return nil
	}
	if r.sessions[key] == e.State {
		return nil
	}
	remember(r.sessions, key, e.State)
	owner, err := a.autoLanguagePlex(ctx, e.Server)
	if err != nil {
		return err
	}
	session, ok, err := owner.Session(ctx, e.Session)
	if err != nil || !ok || session.Kind != "episode" {
		return err
	}
	accounts, err := a.autoLanguageAccounts(ctx, e.Server, owner)
	if err != nil {
		return err
	}
	user, name, ok := autoLanguageUser(owner, accounts, session.Account)
	if !ok {
		return nil
	}
	return a.autoLanguageFollow(ctx, e.Server, s, user, name, session.Account, session.Item, "play", true)
}

// autoLanguageFollow copies one account's choice on an episode to the rest
// of its show. With onlyNew, a choice already followed is not repeated.
func (a *App) autoLanguageFollow(ctx context.Context, server int64, s autoLanguageSettings, user *plex.Server, name, account, item, trigger string, onlyNew bool) error {
	episode, ok, err := user.Episode(ctx, item)
	if err != nil || !ok {
		return err
	}
	part, ok := referencePart(episode)
	if !ok {
		return nil
	}
	pairKey := strconv.FormatInt(server, 10) + "|" + account + "|" + item
	pair := trackPair(part)
	if onlyNew && a.autoLanguages.pairs[pairKey] == pair {
		return nil
	}
	remember(a.autoLanguages.pairs, pairKey, pair)
	run, err := a.applyAutoLanguages(ctx, user, s, episode, part, nil)
	return a.noteAutoLanguageRun(ctx, server, trigger, episode.ShowTitle, name, run, err)
}

func (a *App) noteAutoLanguageRun(ctx context.Context, server int64, trigger, show, name string, run autoLanguageRun, runErr error) error {
	if run.Updated > 0 {
		if err := a.recordAutoLanguageChange(context.WithoutCancel(ctx), server, autoLanguageChange{Trigger: trigger, Show: show, User: name, Audio: run.Audio, Subtitles: run.Subtitles, Updated: run.Updated}); err != nil {
			return errors.Join(runErr, err)
		}
	}
	return runErr
}

// autoLanguageNewEpisode gives a newly added episode each account's choice
// from the episode of the show they watched last, or else its first episode.
func (a *App) autoLanguageNewEpisode(ctx context.Context, server int64, s autoLanguageSettings, item, trigger string, recentOnly bool) error {
	r := a.autoLanguages
	key := strconv.FormatInt(server, 10) + "|" + item
	if _, done := r.added[key]; done {
		return nil
	}
	if len(r.added) >= autoLanguageMemory {
		for k, at := range r.added {
			if time.Since(at) > 48*time.Hour {
				delete(r.added, k)
			}
		}
		if len(r.added) >= autoLanguageMemory {
			clear(r.added)
		}
	}
	owner, err := a.autoLanguagePlex(ctx, server)
	if err != nil {
		return err
	}
	episode, ok, err := owner.Episode(ctx, item)
	if err != nil || !ok {
		return err
	}
	if recentOnly && time.Since(time.Unix(episode.AddedAt, 0)) > autoLanguageNewWindow {
		return nil
	}
	r.added[key] = time.Now()
	accounts, err := a.autoLanguageAccounts(ctx, server, owner)
	if err != nil {
		return err
	}
	ids := []string{plex.OwnerAccountID}
	for id := range accounts.tokens {
		if id != plex.OwnerAccountID {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids[1:])
	var errs []error
	for _, id := range ids {
		user, name, ok := autoLanguageUser(owner, accounts, id)
		if !ok {
			continue
		}
		run, err := a.autoLanguageNewEpisodeFor(ctx, user, s, episode)
		if err := a.noteAutoLanguageRun(ctx, server, trigger, episode.ShowTitle, name, run, err); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(errs...)
}

func (a *App) autoLanguageNewEpisodeFor(ctx context.Context, user *plex.Server, s autoLanguageSettings, added plex.Episode) (autoLanguageRun, error) {
	episodes, err := user.Episodes(ctx, added.Show, false)
	if err != nil {
		return autoLanguageRun{}, err
	}
	var reference *plex.Episode
	for i := range episodes {
		e := &episodes[i]
		if e.ID == added.ID {
			continue
		}
		switch {
		case reference == nil:
			reference = e
		case e.Views > 0 && e.LastViewed > reference.LastViewed:
			reference = e
		case reference.Views == 0 && e.Views == 0 && episodeAfter(*e, *reference):
			reference = e
		}
	}
	if reference == nil {
		return autoLanguageRun{}, nil
	}
	full, ok, err := user.Episode(ctx, reference.ID)
	if err != nil || !ok {
		return autoLanguageRun{}, err
	}
	part, ok := referencePart(full)
	if !ok {
		return autoLanguageRun{}, nil
	}
	return a.applyAutoLanguages(ctx, user, s, full, part, []plex.Episode{added})
}

// autoLanguageNightly follows the last day's watches and gives the last
// day's new episodes their choices.
func (a *App) autoLanguageNightly(ctx context.Context, server int64, s autoLanguageSettings) error {
	owner, err := a.autoLanguagePlex(ctx, server)
	if err != nil {
		return err
	}
	since := time.Now().Add(-24 * time.Hour)
	watches, err := owner.WatchedSince(ctx, since, 200)
	if err != nil {
		return err
	}
	accounts, err := a.autoLanguageAccounts(ctx, server, owner)
	if err != nil {
		return err
	}
	var errs []error
	seen := map[string]bool{}
	for _, w := range watches {
		if seen[w.Account+"|"+w.Item] {
			continue
		}
		seen[w.Account+"|"+w.Item] = true
		user, name, ok := autoLanguageUser(owner, accounts, w.Account)
		if !ok {
			continue
		}
		if err := a.autoLanguageFollow(ctx, server, s, user, name, w.Account, w.Item, "nightly", false); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			return errors.Join(append(errs, ctx.Err())...)
		}
	}
	added, err := owner.AddedEpisodesSince(ctx, since, 200)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, e := range added {
		if err := a.autoLanguageNewEpisode(ctx, server, s, e.ID, "nightly", false); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			return errors.Join(append(errs, ctx.Err())...)
		}
	}
	return errors.Join(errs...)
}

// runDueAutoLanguages runs at most one due nightly check. It reports whether
// one ran.
func (a *App) runDueAutoLanguages(ctx context.Context) (bool, error) {
	now := time.Now()
	var server int64
	var s autoLanguageSettings
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT l.server_id,l.update_level,l.update_strategy,l.nightly_time,l.skip_label FROM plex_auto_languages l JOIN media_servers m ON m.id=l.server_id JOIN provider_settings p ON p.provider_id=m.service_type
		 WHERE l.enabled=1 AND l.run_state='idle' AND l.next_run_at IS NOT NULL AND julianday(l.next_run_at)<=julianday(?) AND m.service_type='plex' AND m.is_active=1 AND p.enabled=1 ORDER BY l.next_run_at LIMIT 1`, utcTimestamp(now)).
			Scan(&server, &s.UpdateLevel, &s.Strategy, &s.NightlyTime, &s.SkipLabel)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE plex_auto_languages SET run_state='running',runner_id=?,last_started_at=? WHERE server_id=?`, a.scheduler.runner, utcTimestamp(now), server)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	a.tasksChanged()
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	runErr := a.autoLanguageNightly(runCtx, server, s)
	cancel()
	code := "finished"
	if runErr != nil {
		code = "failed"
		a.logger.Warn("Auto Languages check failed", "server_id", server, "code", consoleErrorCode(runErr))
	}
	finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer finishCancel()
	err = a.store.write(finishCtx, func(tx *sql.Tx) error {
		var nightly, enabled bool
		var clock string
		if err := tx.QueryRowContext(finishCtx, "SELECT enabled,nightly,nightly_time FROM plex_auto_languages WHERE server_id=?", server).Scan(&enabled, &nightly, &clock); err != nil {
			return err
		}
		var next any
		if enabled && nightly {
			next = utcTimestamp(nextNightly(time.Now(), clock))
		}
		_, err := tx.ExecContext(finishCtx, `UPDATE plex_auto_languages SET run_state='idle',runner_id=NULL,last_finished_at=?,last_code=?,next_run_at=? WHERE server_id=? AND runner_id=?`, utcTimestamp(time.Now()), code, next, server, a.scheduler.runner)
		return err
	})
	a.tasksChanged()
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return true, err
}

// recoverAutoLanguages resets checks left running by an earlier process;
// they run again soon. Track choices are safe to set again.
func (a *App) recoverAutoLanguages(ctx context.Context) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE plex_auto_languages SET run_state='idle',runner_id=NULL,next_run_at=CASE WHEN enabled=1 THEN ? ELSE NULL END WHERE run_state='running' AND runner_id IS NOT ?", utcTimestamp(time.Now()), a.scheduler.runner)
		return err
	})
}

// handleAutoLanguageEvent processes one live event with a time limit.
func (a *App) handleAutoLanguageEvent(ctx context.Context, e autoLanguageEvent) error {
	s, ok := a.autoLanguageSettingsFor(e.Server)
	if !ok {
		return nil
	}
	eventCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if e.Added {
		return a.autoLanguageNewEpisode(eventCtx, e.Server, s, e.Item, "new_episode", true)
	}
	return a.autoLanguagePlay(eventCtx, e, s)
}

// runAutoLanguagesLoop is the scheduler's Auto Languages worker. It handles
// one thing at a time: live events as they come and due nightly checks.
func (a *App) runAutoLanguagesLoop(ctx context.Context) {
	for ctx.Err() == nil {
		if err := errors.Join(a.recoverAutoLanguages(ctx), a.loadAutoLanguages(ctx)); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	r := a.autoLanguages
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	due := true
	for ctx.Err() == nil {
		if due {
			due = false
			for range 10 {
				ran, err := a.runDueAutoLanguages(ctx)
				if err != nil && ctx.Err() == nil {
					a.logger.Warn("Auto Languages check could not be recorded", "code", consoleErrorCode(err))
				}
				if !ran || ctx.Err() != nil {
					break
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case e := <-r.events:
			if err := a.handleAutoLanguageEvent(ctx, e); err != nil && ctx.Err() == nil {
				a.logger.Debug("Auto Languages change skipped", "server_id", e.Server, "code", consoleErrorCode(err))
			}
		case <-r.reloadWake:
			if err := a.loadAutoLanguages(ctx); err != nil && ctx.Err() == nil {
				a.logger.Warn("Auto Languages settings could not be read", "code", consoleErrorCode(err))
			}
			clear(r.accounts)
		case <-r.nightly:
			due = true
		case <-ticker.C:
			due = true
		}
	}
}
