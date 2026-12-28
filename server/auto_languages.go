package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Auto Languages keeps each person's audio and subtitle choice across the
// episodes of a show on a Plex server. It reacts to playback and new
// episodes and runs a nightly check of the day's watches and additions.
// Track changes are made with each person's own token, so they change only
// that person's choice.

type autoLanguageSettings struct {
	Enabled       bool   `json:"enabled"`
	UpdateLevel   string `json:"update_level"`
	Strategy      string `json:"update_strategy"`
	OnPlay        bool   `json:"on_play"`
	OnNewEpisodes bool   `json:"on_new_episodes"`
	Nightly       bool   `json:"nightly"`
	NightlyTime   string `json:"nightly_time"`
	SkipLabel     string `json:"skip_label"`
}

func (s autoLanguageSettings) valid() bool {
	if !slices.Contains([]string{"show", "season"}, s.UpdateLevel) || !slices.Contains([]string{"next", "all"}, s.Strategy) {
		return false
	}
	if _, ok := nightlyClock(s.NightlyTime); !ok {
		return false
	}
	return len([]rune(s.SkipLabel)) <= 100 && s.SkipLabel == strings.TrimSpace(s.SkipLabel) && !strings.ContainsAny(s.SkipLabel, "\r\n\t")
}

// nightlyClock reads an "HH:MM" time as minutes after midnight.
func nightlyClock(value string) (int, bool) {
	t, err := time.Parse("15:04", value)
	if err != nil || len(value) != 5 {
		return 0, false
	}
	return t.Hour()*60 + t.Minute(), true
}

// nextNightly is the next time the nightly check is due after now, in the
// server's local time.
func nextNightly(now time.Time, clock string) time.Time {
	minutes, _ := nightlyClock(clock)
	local := now.In(time.Local)
	next := time.Date(local.Year(), local.Month(), local.Day(), minutes/60, minutes%60, 0, 0, time.Local)
	if !next.After(local) {
		next = time.Date(local.Year(), local.Month(), local.Day()+1, minutes/60, minutes%60, 0, 0, time.Local)
	}
	return next.UTC()
}

type autoLanguageChange struct {
	OccurredAt string `json:"occurred_at"`
	Trigger    string `json:"trigger"`
	Show       string `json:"show"`
	User       string `json:"user"`
	Audio      string `json:"audio"`
	Subtitles  string `json:"subtitles"`
	Updated    int    `json:"updated"`
}

// autoLanguageView is one Plex server's settings, nightly check status and
// recent changes. Revision 0 means the settings were never saved.
type autoLanguageView struct {
	ServerID   int64  `json:"server_id"`
	ServerName string `json:"server_name"`
	autoLanguageSettings
	Revision       int64                `json:"revision"`
	State          string               `json:"state"`
	NextRunAt      *string              `json:"next_run_at"`
	LastStartedAt  *string              `json:"last_started_at"`
	LastFinishedAt *string              `json:"last_finished_at"`
	LastCode       string               `json:"last_code"`
	Changes        []autoLanguageChange `json:"changes,omitempty"`
}

const autoLanguageColumns = `coalesce(l.enabled,0),coalesce(l.update_level,'show'),coalesce(l.update_strategy,'next'),coalesce(l.on_play,1),coalesce(l.on_new_episodes,1),coalesce(l.nightly,1),coalesce(l.nightly_time,'02:00'),coalesce(l.skip_label,'AL_IGNORE'),coalesce(l.revision,0),coalesce(l.run_state,'idle'),coalesce(l.runner_id,''),l.next_run_at,l.last_started_at,l.last_finished_at,coalesce(l.last_code,'')`

func (a *App) scanAutoLanguageView(row interface{ Scan(...any) error }) (autoLanguageView, error) {
	var v autoLanguageView
	var runner string
	err := row.Scan(&v.ServerID, &v.ServerName, &v.Enabled, &v.UpdateLevel, &v.Strategy, &v.OnPlay, &v.OnNewEpisodes, &v.Nightly, &v.NightlyTime, &v.SkipLabel, &v.Revision, &v.State, &runner, &v.NextRunAt, &v.LastStartedAt, &v.LastFinishedAt, &v.LastCode)
	if err == nil && v.State == "running" && runner != a.scheduler.runner {
		v.State = "recovering"
	}
	return v, err
}

func (a *App) readAutoLanguages(ctx context.Context, tx *sql.Tx, server int64) (autoLanguageView, error) {
	v, err := a.scanAutoLanguageView(tx.QueryRowContext(ctx, `SELECT s.id,s.server_nickname,`+autoLanguageColumns+` FROM media_servers s LEFT JOIN plex_auto_languages l ON l.server_id=s.id WHERE s.id=? AND s.service_type='plex'`, server))
	if err != nil {
		return v, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT occurred_at,trigger,show_title,user_name,audio,subtitles,updated FROM plex_auto_language_changes WHERE server_id=? ORDER BY id DESC LIMIT ?`, server, autoLanguageHistory)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	v.Changes = []autoLanguageChange{}
	for rows.Next() {
		var c autoLanguageChange
		if err := rows.Scan(&c.OccurredAt, &c.Trigger, &c.Show, &c.User, &c.Audio, &c.Subtitles, &c.Updated); err != nil {
			return v, err
		}
		v.Changes = append(v.Changes, c)
	}
	return v, rows.Err()
}

// autoLanguageHistory is how many recent changes each server keeps.
const autoLanguageHistory = 50

func (a *App) getAutoLanguages(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "auto_languages")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "auto_languages")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	view, err := a.readAutoLanguages(r.Context(), tx, id)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}

// listAutoLanguages lists every Plex server's nightly check for the Jobs page.
func (a *App) listAutoLanguages(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "auto_languages")
	if !ok {
		return
	}
	if len(r.URL.Query()) != 0 {
		fail(w, 400, "INVALID_AUTO_LANGUAGES", "Unexpected query")
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "auto_languages")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(r.Context(), `SELECT s.id,s.server_nickname,`+autoLanguageColumns+` FROM media_servers s LEFT JOIN plex_auto_languages l ON l.server_id=s.id WHERE s.service_type='plex' ORDER BY s.id LIMIT 1001`)
	if err != nil {
		domainError(w, err)
		return
	}
	views := []autoLanguageView{}
	for rows.Next() {
		var v autoLanguageView
		if v, err = a.scanAutoLanguageView(rows); err != nil {
			break
		}
		views = append(views, v)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err == nil && len(views) > 1000 {
		err = ErrConflict
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"servers": views})
}

func (a *App) saveAutoLanguages(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "auto_languages")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"revision"`
		autoLanguageSettings
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision == nil || *input.Revision < 0 || !input.valid() {
		fail(w, 400, "INVALID_AUTO_LANGUAGES", "Use the settings revision and valid choices")
		return
	}
	s := input.autoLanguageSettings
	now := time.Now()
	var next any
	if s.Enabled && s.Nightly {
		next = utcTimestamp(nextNightly(now, s.NightlyTime))
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "auto_languages"); err != nil {
			return err
		}
		var kind string
		if err := tx.QueryRowContext(r.Context(), "SELECT service_type FROM media_servers WHERE id=?", id).Scan(&kind); err != nil {
			return err
		}
		if kind != "plex" {
			return ErrNotFound
		}
		var result sql.Result
		var err error
		if *input.Revision == 0 {
			result, err = tx.ExecContext(r.Context(), `INSERT INTO plex_auto_languages(server_id,enabled,update_level,update_strategy,on_play,on_new_episodes,nightly,nightly_time,skip_label,next_run_at,updated_at)
			 VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(server_id) DO NOTHING`,
				id, s.Enabled, s.UpdateLevel, s.Strategy, s.OnPlay, s.OnNewEpisodes, s.Nightly, s.NightlyTime, s.SkipLabel, next, utcTimestamp(now))
		} else {
			// A running check finishes and then follows the new schedule.
			result, err = tx.ExecContext(r.Context(), `UPDATE plex_auto_languages SET enabled=?,update_level=?,update_strategy=?,on_play=?,on_new_episodes=?,nightly=?,nightly_time=?,skip_label=?,
			 next_run_at=CASE WHEN run_state='running' THEN next_run_at ELSE ? END,revision=revision+1,updated_at=? WHERE server_id=? AND revision=?`,
				s.Enabled, s.UpdateLevel, s.Strategy, s.OnPlay, s.OnNewEpisodes, s.Nightly, s.NightlyTime, s.SkipLabel, next, utcTimestamp(now), id, *input.Revision)
		}
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "server.auto_languages.update", map[string]any{"server_id": id, "enabled": s.Enabled, "update_level": s.UpdateLevel, "update_strategy": s.Strategy, "on_play": s.OnPlay, "on_new_episodes": s.OnNewEpisodes, "nightly": s.Nightly})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.autoLanguages.reload()
	a.tasksChanged()
	respond(w, 200, map[string]any{"revision": *input.Revision + 1})
}

// runAutoLanguagesNow moves the nightly check of an enabled, idle server to now.
func (a *App) runAutoLanguagesNow(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "auto_languages")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	var input struct{}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "auto_languages"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), `UPDATE plex_auto_languages SET next_run_at=? WHERE server_id=? AND enabled=1 AND run_state='idle' AND server_id IN (SELECT id FROM media_servers WHERE service_type='plex' AND is_active=1)`, utcTimestamp(time.Now()), id)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "server.auto_languages.run", map[string]any{"server_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.autoLanguages.wakeNightly()
	a.tasksChanged()
	respond(w, 200, map[string]any{"queued": true})
}

// recordAutoLanguageChange keeps one entry in a server's recent changes and
// drops the oldest beyond the limit.
func (a *App) recordAutoLanguageChange(ctx context.Context, server int64, c autoLanguageChange) error {
	clip := func(value string, limit int) string {
		if runes := []rune(value); len(runes) > limit {
			return string(runes[:limit])
		}
		return value
	}
	return a.store.write(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO plex_auto_language_changes(server_id,occurred_at,trigger,show_title,user_name,audio,subtitles,updated) SELECT ?,?,?,?,?,?,?,? WHERE EXISTS(SELECT 1 FROM media_servers WHERE id=?)`,
			server, utcTimestamp(time.Now()), c.Trigger, clip(c.Show, 300), clip(c.User, 200), clip(c.Audio, 200), clip(c.Subtitles, 200), c.Updated, server); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM plex_auto_language_changes WHERE server_id=? AND id NOT IN (SELECT id FROM plex_auto_language_changes WHERE server_id=? ORDER BY id DESC LIMIT ?)`, server, server, autoLanguageHistory)
		return err
	})
}
