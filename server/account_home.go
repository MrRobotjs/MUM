package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The Home page: a person's own servers, streams and titles. Apart from the
// message to everyone (home_message.go), everything here belongs to the
// signed-in account, administrators included. The streams
// are copied field by field, so an address, a file path or the data a server
// sent can't end up in an answer to a member.

// How many titles Home shows as recently watched and recently added.
const (
	homeRecentPlays   = 6
	homeRecentlyAdded = 6
)

// plexWebApp opens Plex for a server without a public address.
const plexWebApp = "https://app.plex.tv"

// How someone's access on one of their servers stands.
const (
	homeServerReady     = "ready"
	homeServerInvited   = "invited"
	homeServerTurnedOff = "turned_off"
)

type homeServer struct {
	ServerID int64  `json:"server_id"`
	Name     string `json:"server_name"`
	Type     string `json:"service_type"`
	Color    string `json:"server_color"`
	Username string `json:"username"`
	State    string `json:"state"`
	// URL opens the server, or is null while there is nothing to open.
	URL *string `json:"url"`
	// AccessEndsAt is when the account there ends, or null for never.
	AccessEndsAt *string `json:"access_ends_at"`
}

type homePlay struct {
	ID          string  `json:"id"`
	ServerID    int64   `json:"server_id"`
	Server      string  `json:"server_name"`
	Type        string  `json:"service_type"`
	Kind        string  `json:"media_type"`
	Title       string  `json:"title"`
	ParentTitle *string `json:"parent_title"`
	PlayedAt    string  `json:"played_at"`
	PosterURL   *string `json:"poster_url"`
}

// homeTitle is a title that was added to a library the person can open.
type homeTitle struct {
	ID        int64   `json:"id"`
	ServerID  int64   `json:"server_id"`
	Server    string  `json:"server_name"`
	Type      string  `json:"service_type"`
	Library   string  `json:"library_name"`
	Kind      string  `json:"item_type"`
	Title     string  `json:"title"`
	Year      *int64  `json:"year"`
	AddedAt   string  `json:"added_at"`
	PosterURL *string `json:"poster_url"`
}

type accountHome struct {
	// Message is what administrators tell everyone, or null.
	Message      *homeMessage `json:"message"`
	AccessEndsAt *string      `json:"access_ends_at"`
	Servers      []homeServer `json:"servers"`
	Recent       []homePlay   `json:"recent_plays"`
	Added        []homeTitle  `json:"recently_added"`
}

type homeStream struct {
	ID               string  `json:"id"`
	ServerID         int64   `json:"server_id"`
	Server           string  `json:"server_name"`
	Type             string  `json:"service_type"`
	Color            string  `json:"server_color"`
	Kind             string  `json:"media_type"`
	Title            string  `json:"title"`
	ParentTitle      string  `json:"parent_title"`
	GrandparentTitle string  `json:"grandparent_title"`
	Year             string  `json:"year"`
	Paused           bool    `json:"paused"`
	Position         *string `json:"position_ticks"`
	Duration         *string `json:"duration_ticks"`
	ObservedAt       string  `json:"last_observed_at"`
	Quality          string  `json:"quality"`
	Transcoding      bool    `json:"transcoding"`
	Device           string  `json:"device"`
	PosterURL        *string `json:"poster_url"`
}

// requestSessionID is the ID of the session an access token belongs to, after
// checking that the token still signs the account in.
func requestSessionID(ctx context.Context, tx *sql.Tx, actor, access string) (string, error) {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return "", err
	}
	var session string
	err := tx.QueryRowContext(ctx, "SELECT session_id FROM session_access_tokens WHERE token_hash=?", tokenHash(access)).Scan(&session)
	return session, err
}

// accountHomePage serves GET /api/account/home.
func (a *App) accountHomePage(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	session, err := requestSessionID(ctx, tx, p.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	out := accountHome{}
	err = tx.QueryRowContext(ctx, "SELECT access_expires_at FROM user_accounts WHERE uuid=?", p.UUID).Scan(&out.AccessEndsAt)
	if err == nil {
		out.Message, err = readHomeMessage(ctx, tx)
	}
	if err == nil {
		out.Servers, err = readHomeServers(ctx, tx, p.UUID)
	}
	if err == nil {
		out.Recent, err = a.readHomePlays(ctx, tx, p.UUID, session, time.Now())
	}
	if err == nil {
		out.Added, err = a.readHomeAdded(ctx, tx, p.UUID, session, time.Now())
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

// readHomeServers lists the servers someone has an account on, then those
// where they still have to accept an invitation.
func readHomeServers(ctx context.Context, tx *sql.Tx, user string) ([]homeServer, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.server_nickname,m.service_type,m.color,coalesce(sa.external_username,''),coalesce(m.public_url,''),sa.access_expires_at,
	 sa.is_active=1 AND (sa.access_expires_at IS NULL OR julianday(sa.access_expires_at)>julianday('now'))
	 FROM service_links l JOIN service_accounts sa ON sa.uuid=l.service_uuid JOIN media_servers m ON m.id=sa.server_id JOIN provider_settings p ON p.provider_id=m.service_type
	 WHERE l.user_uuid=? AND l.link_kind='owner' AND sa.removed_at IS NULL AND m.is_active=1 AND p.enabled=1
	 ORDER BY m.server_nickname COLLATE NOCASE,m.id,sa.uuid`, user)
	if err != nil {
		return nil, err
	}
	out := []homeServer{}
	for rows.Next() {
		var s homeServer
		var public string
		var active bool
		if err = rows.Scan(&s.ServerID, &s.Name, &s.Type, &s.Color, &s.Username, &public, &s.AccessEndsAt, &active); err != nil {
			break
		}
		if s.State = homeServerTurnedOff; active {
			s.State, s.URL = homeServerReady, homeServerURL(s.Type, public)
		}
		out = append(out, s)
	}
	if err = errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	invited, err := readHomeInvitations(ctx, tx, user)
	if err != nil {
		return nil, err
	}
	for _, s := range invited {
		at := slices.IndexFunc(out, func(have homeServer) bool { return have.ServerID == s.ServerID })
		if at < 0 {
			out = append(out, s)
		} else if out[at].State != homeServerReady {
			out[at].State = homeServerInvited
		}
	}
	return out, nil
}

// readHomeInvitations lists the servers whose emailed invitation someone
// hasn't accepted: those of their plan, and those they joined with an invite.
func readHomeInvitations(ctx context.Context, tx *sql.Tx, user string) ([]homeServer, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.server_nickname,m.service_type,m.color FROM media_servers m JOIN provider_settings p ON p.provider_id=m.service_type
	 WHERE m.is_active=1 AND p.enabled=1 AND (EXISTS(SELECT 1 FROM tofa_invitation_receipts r WHERE r.server_id=m.id) OR EXISTS(SELECT 1 FROM plan_members WHERE user_uuid=?))
	 ORDER BY m.server_nickname COLLATE NOCASE,m.id`, user)
	if err != nil {
		return nil, err
	}
	var servers []homeServer
	for rows.Next() {
		s := homeServer{State: homeServerInvited}
		if err = rows.Scan(&s.ServerID, &s.Name, &s.Type, &s.Color); err != nil {
			break
		}
		servers = append(servers, s)
	}
	if err = errors.Join(err, rows.Err(), rows.Close()); err != nil || len(servers) == 0 {
		return nil, err
	}
	members, err := readPlanMembers(ctx, tx, user, 0)
	if err != nil {
		return nil, err
	}
	var out []homeServer
	for _, s := range servers {
		open, err := openInvitation(ctx, tx, user, s.ServerID)
		if err != nil {
			return nil, err
		}
		for _, m := range members {
			open = open || m.Status != "ended" && slices.ContainsFunc(m.Servers, func(access memberServerAccess) bool {
				return access.ServerID == s.ServerID && access.Code != nil && *access.Code == planInvited
			})
		}
		if open {
			out = append(out, s)
		}
	}
	return out, nil
}

func homeServerURL(kind, public string) *string {
	public = strings.TrimSpace(public)
	switch {
	case kind == "plex" && public == "":
		public = plexWebApp
	case kind == "plex":
		public = strings.TrimRight(public, "/") + "/web"
	case public == "":
		return nil
	}
	return &public
}

// readHomePlays reads the titles someone watched last, each once: a show
// counts as one title. What is still playing is left out.
func (a *App) readHomePlays(ctx context.Context, tx *sql.Tx, user, session string, now time.Time) ([]homePlay, error) {
	latest, err := a.readLatestPlays(ctx, tx, user, session, homeRecentPlays, false, now)
	if err != nil {
		return nil, err
	}
	out := []homePlay{}
	for _, p := range latest {
		out = append(out, homePlay{ID: p.ID, ServerID: p.serverID, Server: p.server.Name, Type: p.server.Type, Kind: p.Kind, Title: p.Title, ParentTitle: p.ParentTitle, PlayedAt: p.PlayedAt, PosterURL: p.poster})
	}
	return out, nil
}

// latestPlay is the last time someone played a title.
type latestPlay struct {
	timelineItem
	server timelineServer
	poster *string
}

// readLatestPlays reads the titles someone played last, for themselves or, with
// shared, for the people who see their profile.
func (a *App) readLatestPlays(ctx context.Context, tx *sql.Tx, user, session string, limit int, shared bool, now time.Time) ([]latestPlay, error) {
	servers, err := readTimelineServers(ctx, tx, user, activityReadQuery{History: true, Target: user})
	if err != nil {
		return nil, err
	}
	q := activityReadQuery{History: true}
	newest := timelineCursor{At: "9999", Source: "p", ID: 1 << 62}
	byID := map[string]timelineServer{}
	var plays []timelineItem
	for _, s := range servers {
		byID[s.ID] = s
		filter := timelineFilter{Server: s.id, Records: "all"}
		if shared {
			filter.SharedBy = user
		}
		if s.newest == "" {
			continue
		}
		if filter.includesMUM(s) {
			mum, err := readTimelineMUM(ctx, tx, user, q, newest, filter)
			if err != nil {
				return nil, err
			}
			plays = append(plays, mum...)
		}
		if filter.includesImported(s) {
			imported, err := readTimelineImported(ctx, tx, user, q, newest, filter)
			if err != nil {
				return nil, err
			}
			plays = append(plays, imported...)
		}
	}
	slices.SortFunc(plays, func(x, y timelineItem) int { return strings.Compare(y.sortKey, x.sortKey) })
	out := []latestPlay{}
	seen := map[string]bool{}
	for _, it := range plays {
		name := it.Title
		// Audiobookshelf gives the author there, who can have many books.
		if it.ParentTitle != nil && *it.ParentTitle != "" && byID[it.Server].Type != "audiobookshelf" {
			name = *it.ParentTitle
		}
		key := it.Server + "|" + strings.ToLower(name)
		if name == "" || seen[key] || it.InProgress {
			continue
		}
		seen[key] = true
		wanted := playPoster{server: it.serverID, item: it.item, parent: it.parent, art: it.art, row: it.rowID, imported: it.Source != "mum", stored: it.hasPoster, player: user}
		if shared {
			wanted.player, wanted.profile = "", user
		}
		poster, err := a.playPosterURL(ctx, tx, session, wanted, now)
		if err != nil {
			return nil, err
		}
		play := latestPlay{timelineItem: it, server: byID[it.Server]}
		if poster != "" {
			play.poster = &poster
		}
		if out = append(out, play); len(out) == limit {
			break
		}
	}
	return out, nil
}

// readHomeAdded reads the newest titles in the libraries someone can open. A
// title that several of their servers have is listed once, where it is newest.
func (a *App) readHomeAdded(ctx context.Context, tx *sql.Tx, user, session string, now time.Time) ([]homeTitle, error) {
	rows, err := tx.QueryContext(ctx, `SELECT i.id,m.id,m.server_nickname,m.service_type,b.name,coalesce(b.library_type,''),b.external_id,i.item_type,i.title,i.year,i.added_at,coalesce(i.thumb_path,'')<>''
	 FROM (`+openLibrariesSQL+`) o JOIN media_libraries b ON b.id=o.library_id JOIN media_servers m ON m.id=b.server_id
	 JOIN media_items i ON i.id IN (SELECT n.id FROM media_items n WHERE n.library_id=o.library_id AND n.parent_id IS NULL AND n.added_at<=? AND (o.explicit_shown=1 OR n.explicit=0) ORDER BY n.added_at DESC LIMIT ?)
	 ORDER BY i.added_at DESC,i.id DESC`, user, utcTimestamp(now), 2*homeRecentlyAdded)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []homeTitle{}
	seen := map[string]bool{}
	for rows.Next() && len(out) < homeRecentlyAdded {
		var t homeTitle
		var kind, external string
		var poster bool
		if err := rows.Scan(&t.ID, &t.ServerID, &t.Server, &t.Type, &t.Library, &kind, &external, &t.Kind, &t.Title, &t.Year, &t.AddedAt, &poster); err != nil {
			return nil, err
		}
		key := t.Kind + "|" + strings.ToLower(t.Title)
		if t.Year != nil {
			key += "|" + strconv.FormatInt(*t.Year, 10)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		if poster && catalogueLibrarySupported(t.Type, kind, external) {
			url := a.catalogueImageURL(session, t.ID, now)
			t.PosterURL = &url
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// accountWatching serves GET /api/account/watching: the streams on the
// person's own accounts, while their servers' news about them is fresh.
func (a *App) accountWatching(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	q := activityReadQuery{Before: 1<<63 - 1}
	tx, err := a.store.beginActivityView(ctx, p.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	now := time.Now().UTC()
	streams, fences, err := a.readHomeStreams(ctx, tx, p.UUID, bearer(r), q, now)
	if err == nil {
		err = tx.Commit()
	}
	if err == nil {
		// Who owns what is checked again right before delivery.
		err = a.store.checkActivityDelivery(ctx, p.UUID, bearer(r), q, fences)
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"read_at": utcTimestamp(now), "streams": streams})
}

func (a *App) readHomeStreams(ctx context.Context, tx *sql.Tx, user, access string, q activityReadQuery, now time.Time) ([]homeStream, map[int64]activityReadFence, error) {
	session, err := requestSessionID(ctx, tx, user, access)
	if err != nil {
		return nil, nil, err
	}
	statuses, fences, err := readActivityStatuses(ctx, tx, user, q, now, a.store.activitySocketConnected)
	if err != nil {
		return nil, nil, err
	}
	items, _, err := readActivityItems(ctx, tx, user, q)
	if err != nil {
		return nil, nil, err
	}
	fresh := map[string]bool{}
	for _, s := range statuses {
		fresh[s.Server] = s.Freshness == "fresh"
	}
	out := []homeStream{}
	for _, it := range items {
		if !fresh[it.Server] {
			continue
		}
		s := homeStream{ID: it.ID, ServerID: it.serverID, Kind: it.Kind, Title: it.Title, Paused: it.Paused, Position: it.Position, Duration: it.Duration, ObservedAt: it.Last}
		var raw string
		var row int64
		if err := tx.QueryRowContext(ctx, `SELECT h.id,c.display_json,m.server_nickname,m.service_type,m.color FROM media_activity_current c JOIN media_activity_history h ON h.id=c.history_id JOIN media_servers m ON m.id=h.server_id
		 WHERE h.id=? AND `+activityOwnHistory, it.ID, user, user).Scan(&row, &raw, &s.Server, &s.Type, &s.Color); err != nil {
			return nil, nil, err
		}
		var d activityDisplay
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			return nil, nil, ErrConflict
		}
		s.ParentTitle, s.GrandparentTitle, s.Year = d.ParentTitle, d.GrandparentTitle, d.Year
		if s.ParentTitle == "" && it.ParentTitle != nil {
			s.ParentTitle = *it.ParentTitle
		}
		s.Quality, s.Transcoding = d.Quality, d.IsTranscode != nil && *d.IsTranscode
		for _, name := range []string{d.PlayerTitle, d.Product, d.PlayerPlatform} {
			if s.Device == "" {
				s.Device = name
			}
		}
		if d.PosterPath != "" {
			url := a.signedImageURL("activity-poster", "/api/activity/images", session, row, now)
			s.PosterURL = &url
		}
		out = append(out, s)
	}
	return out, fences, nil
}

// posterReader checks whether an account may see one picture right now.
type posterReader func(ctx context.Context, tx *sql.Tx, actor string) error

// posterReaders are the permissions that show plays or titles of everyone, and
// so their posters.
var posterReaders = []string{"view_streams", "view_history", "view_libraries", "view_media_servers"}

// checkPosterReader lets their holders see every play's poster, and anyone
// else only those of plays on their own accounts. owned is the ownership
// check, true for the person given as its arguments.
func checkPosterReader(ctx context.Context, tx *sql.Tx, actor, owned string, args ...any) error {
	if err := requireAnyPermission(ctx, tx, actor, posterReaders...); !errors.Is(err, ErrForbidden) {
		return err
	}
	if _, err := loadPrincipal(ctx, tx, actor); err != nil {
		return ErrForbidden
	}
	var mine bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(`+owned+`)`, args...).Scan(&mine); err != nil {
		return err
	}
	if !mine {
		return ErrForbidden
	}
	return nil
}

const (
	ownPlaySQL     = `SELECT 1 FROM media_activity_history h WHERE h.id=? AND ` + activityOwnHistory
	ownLivePlaySQL = ownPlaySQL + ` AND EXISTS(SELECT 1 FROM service_accounts u WHERE u.uuid=h.service_uuid AND u.is_active=1 AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now')))`
	// An imported play belongs to whoever owns the account it was imported for.
	ownImportedPlaysSQL = `SELECT 1 FROM history_imports i JOIN service_accounts s ON s.server_id=i.server_id AND s.external_user_id=i.account_id
	 JOIN service_links l ON l.service_uuid=s.uuid AND l.link_kind='owner' WHERE l.user_uuid=?`
	// A title in a library is theirs to see once they played it, or an episode of it.
	ownPlayedTitleSQL = `SELECT 1 FROM media_items m WHERE m.id=? AND (EXISTS(SELECT 1 FROM media_activity_history h WHERE h.server_id=m.server_id AND m.external_id IN (h.item_id,h.parent_item_id,h.poster_item) AND ` + activityOwnHistory + `)
	 OR EXISTS(` + ownImportedPlaysSQL + ` AND i.server_id=m.server_id AND m.external_id IN (i.item_id,i.poster_item)))`
	// The libraries someone can open right now, on their own accounts. An
	// account whose libraries or content limits MUM doesn't know opens none,
	// and neither does one that is kept from some titles: which ones those
	// are is only known to the server. Explicit titles are the exception, as
	// each title says whether it is one.
	openLibrariesSQL = `SELECT b.id AS library_id,max(coalesce(json_extract(s.service_settings,'$.explicit_hidden'),1)=0) AS explicit_shown
	 FROM service_links l JOIN service_accounts s ON s.uuid=l.service_uuid JOIN media_servers m ON m.id=s.server_id JOIN provider_settings p ON p.provider_id=m.service_type JOIN media_libraries b ON b.server_id=m.id
	 WHERE l.user_uuid=? AND l.link_kind='owner' AND s.removed_at IS NULL AND s.is_active=1 AND (s.access_expires_at IS NULL OR julianday(s.access_expires_at)>julianday('now'))
	 AND m.is_active=1 AND p.enabled=1 AND b.is_available=1
	 AND json_extract(s.service_settings,'$.library_policy_known')=1 AND json_extract(s.service_settings,'$.content_restrictions_present')=0
	 AND (json_extract(s.service_settings,'$.all_libraries')=1 OR b.external_id IN (SELECT value FROM json_each(coalesce(s.allowed_library_ids,'[]'))))
	 GROUP BY b.id`
	// A title is theirs to see when they played it, or can open it.
	ownTitleSQL = ownPlayedTitleSQL + ` UNION ALL SELECT 1 FROM media_items i WHERE i.id=? AND EXISTS(SELECT 1 FROM (` + openLibrariesSQL + `) o WHERE o.library_id=i.library_id AND (o.explicit_shown=1 OR i.explicit=0))`
)
