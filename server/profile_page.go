package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// A profile page. Its own person sees everything on it, with a mark on what
// other people don't see. Everyone else gets only the shared parts, without
// usernames, servers, devices or exact times: a play says how many days ago
// it was, by MUM's own calendar.

// profileTitles is how many titles each part of a profile lists at most.
const profileTitles = 6

type profileStream struct {
	Kind             string  `json:"media_type"`
	Title            string  `json:"title"`
	ParentTitle      string  `json:"parent_title"`
	GrandparentTitle string  `json:"grandparent_title"`
	Paused           bool    `json:"paused"`
	Percent          *int    `json:"percent"`
	Private          bool    `json:"private"`
	PosterURL        *string `json:"poster_url"`
}

type profilePlay struct {
	Kind  string `json:"media_type"`
	Title string `json:"title"`
	// Subtitle is the episode or track, or null.
	Subtitle  *string `json:"subtitle"`
	DaysAgo   int     `json:"days_ago"`
	Private   bool    `json:"private"`
	PosterURL *string `json:"poster_url"`
}

type profileMostWatched struct {
	Kind      string  `json:"media_type"`
	Title     string  `json:"title"`
	Count     int     `json:"count"`
	Counted   string  `json:"counted"` // "episodes" or "plays"
	Private   bool    `json:"private"`
	PosterURL *string `json:"poster_url"`
}

type profileRequest struct {
	MediaType     string  `json:"media_type"`
	TMDBID        *int64  `json:"tmdb_id"`
	AlbumID       *string `json:"album_id"`
	Title         string  `json:"title"`
	Artist        *string `json:"artist"`
	Year          *int    `json:"year"`
	Seasons       []int   `json:"seasons"`
	Status        string  `json:"status"`
	DownloadStage *string `json:"download_stage"`
	DaysAgo       int     `json:"days_ago"`
	PosterURL     *string `json:"poster_url"`
}

// profileSharing tells someone who sees which part of their own profile.
type profileSharing struct {
	VisibleTo string          `json:"visible_to"`
	Sections  profileSections `json:"sections"`
}

type profilePage struct {
	avatarChoice
	User  string `json:"user_uuid"`
	Mine  bool   `json:"mine"`
	Name  string `json:"name"`
	About string `json:"about"`
	// Joined is a month such as "2025-03". This and the parts below are null
	// when the person doesn't share them.
	Joined          *string              `json:"joined"`
	Sharing         *profileSharing      `json:"sharing"`
	WatchingNow     []profileStream      `json:"watching_now"`
	RecentlyWatched []profilePlay        `json:"recently_watched"`
	MostWatched     []profileMostWatched `json:"most_watched"`
	Requests        []profileRequest     `json:"requests"`
}

// profileView serves GET /api/profiles/{user}.
func (a *App) profileView(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok || !a.profilesAvailable(w, r) {
		return
	}
	user, as := r.PathValue("user"), r.URL.Query().Get("as")
	if as != "" && as != "others" {
		fail(w, 400, "INVALID_PROFILE_VIEW", "Use as=others to see a profile as other people do")
		return
	}
	if !uuidPattern.MatchString(user) {
		profileError(w, errProfileUnavailable)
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
	page, err := a.readProfilePage(ctx, tx, p, user, session, p.UUID != user || as == "others", time.Now())
	if err != nil {
		profileError(w, err)
		return
	}
	respond(w, 200, page)
}

// readProfilePage reads a profile as other people see it (shared), or whole
// for the person themselves.
func (a *App) readProfilePage(ctx context.Context, tx *sql.Tx, viewer Principal, user, session string, shared bool, now time.Time) (profilePage, error) {
	page := profilePage{User: user, Mine: viewer.UUID == user}
	var choices profileChoices
	var err error
	shown := profileSections{WatchingNow: true, RecentlyWatched: true, MostWatched: true, Requests: true, Joined: true}
	if shared {
		choices, err = readSharedProfile(ctx, tx, user)
		shown = choices.Sections
	} else {
		choices, err = readProfileChoices(ctx, tx, user)
		page.Sharing = &profileSharing{choices.VisibleTo, choices.Sections}
	}
	if err != nil {
		return page, err
	}
	if err := tx.QueryRowContext(ctx, "SELECT avatar_character,avatar_color FROM user_accounts WHERE uuid=?", user).Scan(&page.Character, &page.Color); err != nil {
		return page, err
	}
	if page.Name, page.About = choices.Name, choices.About; page.Name == "" {
		page.Name = viewer.DisplayName
	}
	if shown.Joined {
		var created string
		if err := tx.QueryRowContext(ctx, "SELECT created_at FROM user_accounts WHERE uuid=?", user).Scan(&created); err != nil {
			return page, err
		}
		if at, err := time.Parse(time.RFC3339Nano, created); err == nil {
			month := at.Local().Format("2006-01")
			page.Joined = &month
		}
	}
	if shown.WatchingNow {
		if page.WatchingNow, err = a.readProfileStreams(ctx, tx, user, session, shared, now); err != nil {
			return page, err
		}
	}
	if shown.RecentlyWatched {
		if page.RecentlyWatched, err = a.readProfilePlays(ctx, tx, user, session, shared, now); err != nil {
			return page, err
		}
	}
	if shown.MostWatched {
		if page.MostWatched, err = a.readProfileMostWatched(ctx, tx, user, session, shared, now); err != nil {
			return page, err
		}
	}
	if shown.Requests {
		page.Requests, err = a.readProfileRequests(ctx, tx, user, session, now)
	}
	return page, err
}

// daysAgo counts calendar days, so it gives nothing away about the time.
func daysAgo(at string, now time.Time) (int, error) {
	then, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return 0, err
	}
	day := func(t time.Time) time.Time {
		t = t.Local()
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	return max(0, int(day(now).Sub(day(then))/(24*time.Hour))), nil
}

// profilePlayShown reports whether other people may see one play.
func profilePlayShown(ctx context.Context, tx *sql.Tx, user string, imported bool, row int64) (bool, error) {
	query := `SELECT ` + recordedPlayShownSQL + ` FROM media_activity_history h WHERE h.id=?`
	if imported {
		query = `SELECT ` + importedPlayShownSQL + ` FROM history_imports i WHERE i.rowid=?`
	}
	var shown bool
	err := tx.QueryRowContext(ctx, query, user, user, row).Scan(&shown)
	return shown, err
}

func (a *App) readProfileStreams(ctx context.Context, tx *sql.Tx, user, session string, shared bool, now time.Time) ([]profileStream, error) {
	q := activityReadQuery{Before: 1<<63 - 1}
	statuses, _, err := readActivityStatuses(ctx, tx, user, q, now.UTC(), a.store.activitySocketConnected)
	if err != nil {
		return nil, err
	}
	items, _, err := readActivityItems(ctx, tx, user, q)
	if err != nil {
		return nil, err
	}
	out := []profileStream{}
	for _, it := range items {
		if !slices.ContainsFunc(statuses, func(s activityReadStatus) bool { return s.Server == it.Server && s.Freshness == "fresh" }) {
			continue
		}
		row, err := strconv.ParseInt(it.ID, 10, 64)
		if err != nil {
			return nil, err
		}
		shown, err := profilePlayShown(ctx, tx, user, false, row)
		if err != nil {
			return nil, err
		}
		if shared && !shown {
			continue
		}
		var raw string
		if err := tx.QueryRowContext(ctx, `SELECT display_json FROM media_activity_current WHERE history_id=?`, row).Scan(&raw); err != nil {
			return nil, err
		}
		var d activityDisplay
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			return nil, ErrConflict
		}
		s := profileStream{Kind: it.Kind, Title: it.Title, ParentTitle: d.ParentTitle, GrandparentTitle: d.GrandparentTitle, Paused: it.Paused, Percent: playedPercent(it.Position, it.Duration), Private: !shown}
		if s.ParentTitle == "" && it.ParentTitle != nil {
			s.ParentTitle = *it.ParentTitle
		}
		if d.PosterPath != "" {
			url := a.signedImageURL("activity-poster", "/api/activity/images", session, row, now)
			if shared {
				url = a.profilePosterURL(session, user, profilePosterWatching, row, now)
			}
			s.PosterURL = &url
		}
		out = append(out, s)
	}
	return out, nil
}

func playedPercent(position, duration *string) *int {
	if position == nil || duration == nil {
		return nil
	}
	at, atErr := strconv.ParseFloat(*position, 64)
	length, lengthErr := strconv.ParseFloat(*duration, 64)
	if atErr != nil || lengthErr != nil || length <= 0 {
		return nil
	}
	percent := int(min(100, max(0, at/length*100)))
	return &percent
}

func (a *App) readProfilePlays(ctx context.Context, tx *sql.Tx, user, session string, shared bool, now time.Time) ([]profilePlay, error) {
	latest, err := a.readLatestPlays(ctx, tx, user, session, profileTitles, shared, now)
	if err != nil {
		return nil, err
	}
	out := []profilePlay{}
	for _, l := range latest {
		play := profilePlay{Kind: l.Kind, Title: l.Title, PosterURL: l.poster}
		// Audiobookshelf gives the author there, which isn't the title.
		if l.ParentTitle != nil && *l.ParentTitle != "" && l.server.Type != "audiobookshelf" {
			play.Title, play.Subtitle = *l.ParentTitle, &l.Title
		}
		if play.DaysAgo, err = daysAgo(l.PlayedAt, now); err != nil {
			return nil, err
		}
		shown, err := profilePlayShown(ctx, tx, user, l.Source != "mum", l.rowID)
		if err != nil {
			return nil, err
		}
		play.Private = !shown
		out = append(out, play)
	}
	return out, nil
}

// readProfileMostWatched reads the titles someone played most since the year
// began: a show by its different episodes, anything else by its plays. An
// imported play from after MUM began recording on its server is one MUM has
// already, so it isn't counted again.
func (a *App) readProfileMostWatched(ctx context.Context, tx *sql.Tx, user, session string, shared bool, now time.Time) ([]profileMostWatched, error) {
	year := utcTimestamp(time.Date(now.Local().Year(), 1, 1, 0, 0, 0, 0, time.Local))
	having := ""
	if shared {
		having = " WHERE shown"
	}
	// The name and poster come from the latest play: SQLite takes the other
	// columns from the row that has the one max().
	rows, err := tx.QueryContext(ctx, `WITH begun AS MATERIALIZED (
	  SELECT m.id AS server_id,coalesce((SELECT min(f.first_seen_at) FROM media_activity_history f WHERE f.server_id=m.id),'9999') AS at FROM media_servers m WHERE m.service_type IN (`+sqlList(monitoredActivity)+`)),
	 plays AS (
	  SELECT 0 AS imported,h.id AS row,h.server_id,h.item_id AS item,coalesce(h.parent_item_id,'') AS parent,coalesce(h.poster_item,'') AS art,h.poster_path IS NOT NULL AS stored,
	   h.media_type AS kind,`+historyCategory("h.media_type")+` AS category,CASE WHEN m.service_type='audiobookshelf' THEN h.title ELSE coalesce(nullif(h.parent_title,''),h.title) END AS name,h.first_seen_at AS at,`+recordedPlayShownSQL+` AS shown
	  FROM media_activity_history h JOIN media_servers m ON m.id=h.server_id
	  WHERE `+activityOwnHistory+` AND h.first_seen_at>=? AND NOT EXISTS(SELECT 1 FROM media_activity_current c WHERE c.history_id=h.id)
	  UNION ALL
	  SELECT 1,i.rowid,i.server_id,coalesce(i.item_id,''),'',coalesce(i.poster_item,''),i.poster_path IS NOT NULL,
	   coalesce(i.media_type,''),`+historyCategory("i.media_type")+`,CASE WHEN m.service_type='audiobookshelf' THEN coalesce(i.title,'') ELSE coalesce(nullif(coalesce(i.grandparent_title,i.parent_title),''),i.title,'') END,i.viewed_at,`+importedPlayShownSQL+`
	  FROM service_links k JOIN service_accounts s ON s.uuid=k.service_uuid JOIN history_imports i ON i.server_id=s.server_id AND i.account_id=s.external_user_id JOIN media_servers m ON m.id=i.server_id
	  LEFT JOIN begun b ON b.server_id=i.server_id
	  WHERE k.user_uuid=? AND k.link_kind='owner' AND i.viewed_at>=? AND i.viewed_at<coalesce(b.at,'9999'))
	 SELECT imported,row,server_id,item,parent,art,stored,kind,name,category,CASE category WHEN 'tv' THEN count(DISTINCT server_id||':'||item) ELSE count(*) END AS amount,sum(shown)=0,max(at) AS latest
	 FROM plays`+having+` GROUP BY category,lower(name) HAVING name<>'' ORDER BY amount DESC,latest DESC LIMIT ?`,
		user, user, user, user, year, user, user, user, year, profileTitles)
	if err != nil {
		return nil, err
	}
	out := []profileMostWatched{}
	var posters []playPoster
	for rows.Next() {
		var t profileMostWatched
		var p playPoster
		var category, latest string
		if err = rows.Scan(&p.imported, &p.row, &p.server, &p.item, &p.parent, &p.art, &p.stored, &t.Kind, &t.Title, &category, &t.Count, &t.Private, &latest); err != nil {
			break
		}
		if t.Counted = "plays"; category == "tv" {
			t.Counted = "episodes"
		}
		if p.player = user; shared {
			p.player, p.profile = "", user
		}
		out, posters = append(out, t), append(posters, p)
	}
	if err = errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i, p := range posters {
		poster, err := a.playPosterURL(ctx, tx, session, p, now)
		if err != nil {
			return nil, err
		}
		if poster != "" {
			out[i].PosterURL = &poster
		}
	}
	return out, nil
}

// readProfileRequests reads what someone asked for last. Declined and failed
// requests stay between them and the people who review requests.
func (a *App) readProfileRequests(ctx context.Context, tx *sql.Tx, user, session string, now time.Time) ([]profileRequest, error) {
	out := []profileRequest{}
	discover, err := readDiscoverSettings(ctx, tx)
	if err != nil || !discover.Enabled {
		return out, err
	}
	filter := requestFilters{where: "1=1"}
	filter.and("r.requested_by=? AND r.status NOT IN ('declined','failed')", user)
	requests, err := a.readRequests(ctx, tx, user, session, profileTitles, filter)
	if err != nil {
		return nil, err
	}
	for _, r := range requests {
		days, err := daysAgo(r.CreatedAt, now)
		if err != nil {
			return nil, err
		}
		out = append(out, profileRequest{r.MediaType, r.TMDBID, r.AlbumID, r.Title, r.Artist, r.Year, r.Seasons, r.Status, r.DownloadStage, days, r.PosterURL})
	}
	return out, nil
}
