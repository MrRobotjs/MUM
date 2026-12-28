package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A server's Users page: one page of the server's accounts with their activity
// on this server only, for the chosen records: all plays, MUM's recorded plays
// or the server's imported history. Counts and the newest play are worked out
// in SQL, so sorting by plays or last streamed covers every page. IP, platform, player and watch time come only from MUM's
// recordings; IP, platform and player are the newest ones known. MUM roles and
// the person's accounts on other servers are left out: they belong on the
// Users page and the person's profile, not on one server's list.

var serverAccountSorts = map[string]string{
	"username_asc":       "lower(coalesce(a.external_username,'')),a.uuid",
	"username_desc":      "lower(coalesce(a.external_username,'')) DESC,a.uuid DESC",
	"last_streamed_desc": "last_streamed IS NULL,last_streamed DESC,a.uuid",
	"last_streamed_asc":  "last_streamed IS NULL,last_streamed,a.uuid",
	"plays_desc":         "plays DESC,lower(coalesce(a.external_username,'')),a.uuid",
	"plays_asc":          "plays,lower(coalesce(a.external_username,'')),a.uuid",
	"watch_desc":         "watch IS NULL,watch DESC,lower(coalesce(a.external_username,'')),a.uuid",
	"watch_asc":          "watch IS NULL,watch,lower(coalesce(a.external_username,'')),a.uuid",
}

// Every other column sorts in SQL too, so the order covers every page. Each
// expression matches what the row shows: the newest play's title (MUM wins a
// tie, as below), the newest known IP, platform and player, the library count
// with all libraries highest. Rows without a value come last both ways.
func init() {
	newest := func(column string) string {
		return `CASE WHEN m.account IS NOT NULL THEN (SELECT lower(` + column + `) FROM media_activity_history x WHERE x.server_id=a.server_id AND x.service_uuid=a.uuid AND x.` + column + ` IS NOT NULL ORDER BY x.first_seen_at DESC,x.id DESC LIMIT 1) END`
	}
	columns := map[string]string{
		"email": "lower(nullif(a.external_email,''))",
		"last_played": `CASE WHEN m.last IS NOT NULL AND (h.last IS NULL OR m.last>=h.last)
  THEN (SELECT lower(x.title) FROM media_activity_history x WHERE x.server_id=a.server_id AND x.service_uuid=a.uuid ORDER BY x.first_seen_at DESC,x.id DESC LIMIT 1)
  WHEN h.last IS NOT NULL THEN (SELECT lower(coalesce(x.title,'')) FROM history_imports x WHERE x.server_id=a.server_id AND x.account_id=a.external_user_id ORDER BY x.viewed_at DESC,x.rowid DESC LIMIT 1) END`,
		"last_ip":       newest("ip_address"),
		"last_platform": newest("platform"),
		"last_player":   newest("device_name"),
		"libraries":     `CASE WHEN a.keeps_all_libraries=1 OR json_extract(coalesce(a.service_settings,'{}'),'$.all_libraries')=1 THEN 1000000 ELSE json_array_length(coalesce(a.allowed_library_ids,'[]')) END`,
		"expires":       "a.access_expires_at",
	}
	for name, expr := range columns {
		for _, dir := range []string{"asc", "desc"} {
			serverAccountSorts[name+"_"+dir] = "(" + expr + ") IS NULL,(" + expr + ") " + strings.ToUpper(dir) + ",lower(coalesce(a.external_username,'')),a.uuid"
		}
	}
}

type serverAccountPlay struct {
	Title       string  `json:"title"`
	ParentTitle *string `json:"parent_title"`
	Kind        string  `json:"media_type"`
	Source      string  `json:"source"` // "mum" or the server's type
	// The play's poster, signed as on the History tab, and its page in the
	// library catalogue when the item has been catalogued.
	PosterURL string             `json:"poster_url,omitempty"`
	Link      *serverAccountLink `json:"link"`
	at        string
	rowID     int64
	item      string
	parent    string // the show or album a MUM play belongs to
	poster    string // the item the poster was taken from
	hasPoster bool
}

// serverAccountLink is a catalogue page: a top-level item, or an episode of a
// show.
type serverAccountLink struct {
	Library int64  `json:"library_id"`
	Media   int64  `json:"media_id"`
	Episode *int64 `json:"episode_id"`
}

func (a *App) serverAccounts(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_media_servers")
	if !ok {
		return
	}
	server, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	records, search, sort, page, size := "all", "", "username_asc", 1, 100
	values, err := url.ParseQuery(r.URL.RawQuery)
	valid := err == nil
	for key, list := range values {
		if !valid || len(list) != 1 {
			valid = false
			break
		}
		v := list[0]
		switch key {
		case "records":
			valid = v == "all" || v == "mum" || v == "server"
			records = v
		case "search":
			valid = len([]rune(v)) <= 200
			search = strings.TrimSpace(v)
		case "sort":
			_, valid = serverAccountSorts[v]
			sort = v
		case "page":
			page, err = strconv.Atoi(v)
			valid = err == nil && page >= 1 && page <= 100000
		case "page_size":
			size, err = strconv.Atoi(v)
			valid = err == nil && size >= 1 && size <= 200
		default:
			valid = false
		}
	}
	if !valid {
		fail(w, 400, "INVALID_SERVER_ACCOUNTS_QUERY", "Use records all/mum/server, a known sort, a search of up to 200 characters, a page and a page size of 1 to 200")
		return
	}
	// The order would tell what the reader can't see.
	places, plays, people := actor.can("see_ip_addresses"), actor.can("view_history"), actor.can("view_users")
	column := strings.TrimSuffix(strings.TrimSuffix(sort, "_asc"), "_desc")
	if column == "last_ip" && !places || column == "last_played" && !plays {
		domainError(w, ErrForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	if err := requirePermission(ctx, tx, actor.UUID, "view_media_servers"); err != nil {
		domainError(w, err)
		return
	}
	var kind, name string
	if err := tx.QueryRowContext(ctx, "SELECT service_type,server_nickname FROM media_servers WHERE id=?", server).Scan(&kind, &name); errors.Is(err, sql.ErrNoRows) {
		domainError(w, ErrNotFound)
		return
	} else if err != nil {
		domainError(w, err)
		return
	}
	live := liveActivity(kind)
	withMUM, withImported := live && records != "server", records != "mum" && slices.Contains(importableHistory, kind)

	where := " WHERE a.server_id=? AND a.removed_at IS NULL"
	args := []any{server}
	if search != "" {
		matches, searched := containsText("(coalesce(a.external_username,'')||' '||coalesce(a.external_email,''))", search)
		where += " AND " + matches
		args = append(args, searched...)
	}
	from := `
 FROM service_accounts a JOIN identities i ON i.uuid=a.uuid
 LEFT JOIN service_links owner ON owner.service_uuid=a.uuid AND owner.link_kind='owner'
 LEFT JOIN user_accounts parent ON parent.uuid=owner.user_uuid
 LEFT JOIN (SELECT h.service_uuid AS account,count(*) AS plays,sum(` + mumWatchedSeconds + `) AS secs,max(h.first_seen_at) AS last
  FROM media_activity_history h WHERE h.server_id=? GROUP BY h.service_uuid) m ON m.account=a.uuid AND ?
 LEFT JOIN (SELECT s.uuid AS account,count(*) AS plays,coalesce(sum(im.watched_seconds),0) AS secs,max(im.viewed_at) AS last
  FROM history_imports im JOIN service_accounts s ON s.server_id=im.server_id AND s.external_user_id=im.account_id WHERE im.server_id=? GROUP BY s.uuid) h ON h.account=a.uuid AND ?`
	fromArgs := []any{server, withMUM, server, withImported}
	var total int
	if err := tx.QueryRowContext(ctx, "SELECT count(*)"+from+where, append(append([]any{}, fromArgs...), args...)...).Scan(&total); err != nil {
		domainError(w, err)
		return
	}
	query := `SELECT a.uuid,i.id,coalesce(a.external_username,''),coalesce(a.external_email,''),a.is_active,coalesce(a.allowed_library_ids,'[]'),` + accountSettingsSQL + `,
 a.access_expires_at,coalesce(a.external_user_id,''),coalesce(a.external_avatar_url,''),coalesce(parent.uuid,''),coalesce(parent.local_username,''),
 a.created_at,a.service_join_date,parent.last_login_at,coalesce(a.notes,''),coalesce(` + humanNameSQL("parent") + `,''),
 ` + accountBadgesSQL("a.uuid") + `,
 EXISTS(SELECT 1 FROM service_accounts dup WHERE dup.server_id=a.server_id AND dup.removed_at IS NULL AND dup.external_username=a.external_username AND dup.uuid<>a.uuid),
 coalesce(m.plays,0)+coalesce(h.plays,0) AS plays,CASE WHEN ? OR h.secs>0 THEN coalesce(m.secs,0)+coalesce(h.secs,0) END AS watch,
 CASE WHEN m.last IS NULL THEN h.last WHEN h.last IS NULL OR m.last>=h.last THEN m.last ELSE h.last END AS last_streamed` +
		from + where + " ORDER BY " + serverAccountSorts[sort] + " LIMIT ? OFFSET ?"
	queryArgs := append(append(append([]any{withMUM}, fromArgs...), args...), size, (page-1)*size)
	rows, err := tx.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		domainError(w, err)
		return
	}
	type row struct {
		item                         map[string]any
		uuid, external, avatar, kind string
		identity                     int64
		libraryIDs                   []string
		allLibraries                 bool
	}
	var listed []row
	for rows.Next() {
		var r row
		var username, email, libraries, settings, parentUUID, parentName, parentDisplay, created, notes, badgesJSON string
		var active, duplicateUsername bool
		var expires, last, joined, signedIn sql.NullString
		var plays int
		var watch sql.NullInt64
		if err := rows.Scan(&r.uuid, &r.identity, &username, &email, &active, &libraries, &settings, &expires, &r.external, &r.avatar, &parentUUID, &parentName, &created, &joined, &signedIn, &notes, &parentDisplay, &badgesJSON, &duplicateUsername, &plays, &watch, &last); err != nil {
			rows.Close()
			domainError(w, err)
			return
		}
		var policy map[string]any
		var badges []map[string]any
		if json.Unmarshal([]byte(libraries), &r.libraryIDs) != nil || json.Unmarshal([]byte(settings), &policy) != nil || json.Unmarshal([]byte(badgesJSON), &badges) != nil {
			rows.Close()
			domainError(w, errors.New("invalid stored account policy"))
			return
		}
		r.allLibraries = policy["all_libraries"] == true
		r.kind = kind
		item := map[string]any{"uuid": r.uuid, "username": username, "duplicate_username": duplicateUsername, "email": nullableText(email), "is_active": active, "access_expires_at": nullableString(expires),
			"plays": plays, "watch_seconds": nil, "last_streamed_at": nullableString(last), "last_played": nil, "last_ip": nil, "last_platform": nil, "last_player": nil,
			"linked_profile": nil, "libraries": []string{}, "has_all_libraries": r.allLibraries, "library_policy_known": policy["library_policy_known"] == true,
			"created_at": created, "service_join_date": nullableString(joined), "mum_last_login_at": nullableString(signedIn), "notes": nullableText(notes), "badges": badges}
		if watch.Valid {
			item["watch_seconds"] = watch.Int64
		}
		// Who someone is in MUM and the notes about them belong to View Users.
		if !people {
			item["notes"], item["mum_last_login_at"] = nil, nil
		} else if parentUUID != "" {
			item["linked_profile"] = map[string]any{"uuid": parentUUID, "name": parentName, "display_name": parentDisplay}
		}
		r.item = item
		listed = append(listed, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	// The page's details: the newest play, the newest known IP, platform and
	// player, library names and picture links.
	libraryNames, err := readUserLibraryNames(ctx, tx, server)
	if err != nil {
		domainError(w, err)
		return
	}
	session, sessionErr := a.requestSession(ctx, r)
	now := time.Now()
	items := []map[string]any{}
	for _, r := range listed {
		var newest *serverAccountPlay
		if withMUM {
			if play, err := readServerAccountPlay(ctx, tx, `SELECT title,parent_title,media_type,first_seen_at,id,item_id,coalesce(parent_item_id,''),coalesce(poster_item,''),poster_path IS NOT NULL FROM media_activity_history WHERE server_id=? AND service_uuid=? ORDER BY first_seen_at DESC,id DESC LIMIT 1`, server, r.uuid); err != nil {
				domainError(w, err)
				return
			} else if play != nil {
				play.Source, newest = "mum", play
			}
			for column, key := range map[string]string{"ip_address": "last_ip", "platform": "last_platform", "device_name": "last_player"} {
				if key == "last_ip" && !places {
					continue
				}
				var value string
				err := tx.QueryRowContext(ctx, `SELECT `+column+` FROM media_activity_history WHERE server_id=? AND service_uuid=? AND `+column+` IS NOT NULL ORDER BY first_seen_at DESC,id DESC LIMIT 1`, server, r.uuid).Scan(&value)
				if err == nil {
					r.item[key] = value
				} else if !errors.Is(err, sql.ErrNoRows) {
					domainError(w, err)
					return
				}
			}
		}
		if withImported {
			play, err := readServerAccountPlay(ctx, tx, `SELECT coalesce(title,''),coalesce(grandparent_title,parent_title),coalesce(media_type,''),viewed_at,rowid,coalesce(item_id,''),'',coalesce(poster_item,''),poster_path IS NOT NULL FROM history_imports WHERE server_id=? AND account_id=? ORDER BY viewed_at DESC,rowid DESC LIMIT 1`, server, r.external)
			if err != nil {
				domainError(w, err)
				return
			}
			if play != nil && (newest == nil || play.at > newest.at) {
				play.Source, newest = kind, play
			}
		}
		if newest != nil && plays {
			if err := a.finishServerPlay(ctx, tx, server, newest, session, sessionErr == nil, actor.can("view_libraries"), now); err != nil {
				domainError(w, err)
				return
			}
			r.item["last_played"] = newest
		}
		r.item["libraries"] = userLibraryDisplayNames(libraryNames, r.libraryIDs, r.allLibraries)
		if sessionErr == nil && serviceHasAvatar(kind, r.external, r.avatar) {
			r.item["avatar_url"] = a.serviceAvatarURL(session, r.identity, now)
		}
		items = append(items, r.item)
	}
	if err := addAccessStates(ctx, tx, items); err != nil {
		domainError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"server_id": server, "server_name": name, "service_type": kind, "live": live, "records": records, "items": items,
		"page": page, "page_size": size, "total_items": total, "total_pages": (total + size - 1) / size})
}

func readServerAccountPlay(ctx context.Context, tx *sql.Tx, query string, args ...any) (*serverAccountPlay, error) {
	var play serverAccountPlay
	var parent sql.NullString
	err := tx.QueryRowContext(ctx, query, args...).Scan(&play.Title, &parent, &play.Kind, &play.at, &play.rowID, &play.item, &play.parent, &play.poster, &play.hasPoster)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if parent.Valid && parent.String != "" {
		play.ParentTitle = &parent.String
	}
	return &play, nil
}

// readServerPlayLink finds the catalogue page for a play: the played item when
// it is top level, its show's episode page when it is an episode, otherwise
// the show or album it belongs to (or the item its poster came from). Nil when
// none of them has been catalogued.
func readServerPlayLink(ctx context.Context, tx *sql.Tx, server int64, play *serverAccountPlay) (*serverAccountLink, error) {
	if play.item != "" {
		var link serverAccountLink
		var top bool
		var show int64
		err := tx.QueryRowContext(ctx, `SELECT e.library_id,e.id,e.parent_id IS NULL,coalesce((SELECT s.id FROM media_items s WHERE s.library_id=e.library_id AND s.external_id=e.parent_id AND s.parent_id IS NULL AND s.item_type='show'),0)
 FROM media_items e WHERE e.server_id=? AND e.external_id=? ORDER BY e.id LIMIT 1`, server, play.item).Scan(&link.Library, &link.Media, &top, &show)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil && top {
			return &link, nil
		}
		if err == nil && show != 0 {
			episode := link.Media
			link.Media, link.Episode = show, &episode
			return &link, nil
		}
	}
	for _, item := range []string{play.parent, play.poster} {
		if item == "" {
			continue
		}
		var link serverAccountLink
		err := tx.QueryRowContext(ctx, "SELECT library_id,id FROM media_items WHERE server_id=? AND external_id=? AND parent_id IS NULL ORDER BY id LIMIT 1", server, item).Scan(&link.Library, &link.Media)
		if err == nil {
			return &link, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return nil, nil
}

// finishServerPlay adds a shown play's catalogue page, for who can see
// libraries, and, with a session, its poster link (playPosterURL).
func (a *App) finishServerPlay(ctx context.Context, tx *sql.Tx, server int64, play *serverAccountPlay, session string, signed, linked bool, now time.Time) error {
	link, err := readServerPlayLink(ctx, tx, server, play)
	if err != nil {
		return err
	}
	if linked {
		play.Link = link
	}
	if signed {
		play.PosterURL, err = a.playPosterURL(ctx, tx, session, playPoster{server: server, item: play.item, parent: play.parent, art: play.poster,
			row: play.rowID, imported: play.Source != "mum", stored: play.hasPoster}, now)
	}
	return err
}

// accountFinders can look up a server's account by its name: the people who see
// servers and their accounts, and those who see people.
var accountFinders = []string{"view_media_servers", "view_users"}

func (a *App) lookupServerAccount(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireAny(w, r, accountFinders...)
	if !ok {
		return
	}
	server, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(values["username"]) != 1 || len(values.Get("username")) == 0 || len(values.Get("username")) > 800 || len(values) > 2 || (len(values) == 2 && len(values["id"]) != 1) || (len(values["id"]) == 1 && !uuidPattern.MatchString(values.Get("id"))) {
		fail(w, 400, "INVALID_USERNAME", "A valid username and optional account ID are required")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err = accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	if err = requireAnyPermission(ctx, tx, actor.UUID, accountFinders...); err != nil {
		domainError(w, err)
		return
	}
	query := `SELECT uuid,external_username,coalesce(external_email,''),coalesce(external_user_id,'') FROM service_accounts WHERE server_id=? AND external_username=? AND removed_at IS NULL`
	args := []any{server, values.Get("username")}
	if id := values.Get("id"); id != "" {
		query += ` AND uuid=?`
		args = append(args, id)
	}
	query += ` ORDER BY uuid LIMIT 101`
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		domainError(w, err)
		return
	}
	matches := []map[string]any{}
	for rows.Next() {
		var uuid, name, email, external string
		if err = rows.Scan(&uuid, &name, &email, &external); err != nil {
			break
		}
		matches = append(matches, map[string]any{"uuid": uuid, "username": name, "email": nullableText(email), "external_id": external})
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	if err != nil {
		domainError(w, err)
		return
	}
	if len(matches) == 0 {
		domainError(w, ErrNotFound)
		return
	}
	if len(matches) > 100 {
		fail(w, 422, "TOO_MANY_MATCHES", "Too many matching accounts to display. Choose an account from the server Users list.")
		return
	}
	if len(matches) == 1 {
		respond(w, 200, matches[0])
		return
	}
	respond(w, 200, map[string]any{"matches": matches})
}
