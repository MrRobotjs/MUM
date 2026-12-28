package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Profiles: what people let each other see. Everyone has their own profile,
// which only they see until they show it to everyone who is signed in. They
// choose which parts it has and which libraries stay off it. Administrators
// get no more of somebody's profile than anyone else.

const (
	profilesSetting = "PROFILES_ENABLED"

	profileNameMax  = 40
	profileAboutMax = 200

	profileForMe       = "me"
	profileForEveryone = "everyone"
)

var errProfileUnavailable = errors.New("this profile isn't available")

// profileSections are the parts of a profile other people can see.
type profileSections struct {
	WatchingNow     bool `json:"watching_now"`
	RecentlyWatched bool `json:"recently_watched"`
	MostWatched     bool `json:"most_watched"`
	Requests        bool `json:"requests"`
	Joined          bool `json:"joined"`
}

type profileChoices struct {
	// Revision is 0 until the person first saves something.
	Revision  int64           `json:"revision"`
	Name      string          `json:"name"`
	About     string          `json:"about"`
	VisibleTo string          `json:"visible_to"`
	Sections  profileSections `json:"sections"`
}

type profileLibrary struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Server  string `json:"server_name"`
	Type    string `json:"service_type"`
	Private bool   `json:"private"`

	server   int64
	external string
}

type profileSettings struct {
	profileChoices
	Libraries []profileLibrary `json:"libraries"`
}

// profilesEnabled reports whether this MUM has profiles. They are on until an
// administrator turns them off.
func profilesEnabled(ctx context.Context, q queryRower) (bool, error) {
	var value string
	err := q.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", profilesSetting).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return value == "true", err
}

func readProfileChoices(ctx context.Context, q queryRower, user string) (profileChoices, error) {
	c := profileChoices{VisibleTo: profileForMe, Sections: profileSections{RecentlyWatched: true, MostWatched: true, Joined: true}}
	err := q.QueryRowContext(ctx, `SELECT revision,name,about,visible_to,shows_watching_now,shows_recently_watched,shows_most_watched,shows_requests,shows_joined FROM profiles WHERE user_uuid=?`, user).
		Scan(&c.Revision, &c.Name, &c.About, &c.VisibleTo, &c.Sections.WatchingNow, &c.Sections.RecentlyWatched, &c.Sections.MostWatched, &c.Sections.Requests, &c.Sections.Joined)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	return c, err
}

// readSharedProfile is a profile as other people may see it. A private one, a
// closed account and one that doesn't exist all give errProfileUnavailable.
func readSharedProfile(ctx context.Context, q queryRower, user string) (profileChoices, error) {
	var open bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user_accounts u JOIN profiles p ON p.user_uuid=u.uuid WHERE u.uuid=? AND p.visible_to='everyone'
	 AND u.is_active=1 AND u.deleted_at IS NULL AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now')))`, user).Scan(&open)
	if err == nil && !open {
		err = errProfileUnavailable
	}
	if err != nil {
		return profileChoices{}, err
	}
	return readProfileChoices(ctx, q, user)
}

// The libraries a play may have come from. Several can match: an item in two
// libraries, or two libraries with the same name.
const (
	recordedPlayLibrariesSQL = `SELECT b.external_id FROM media_items t JOIN media_libraries b ON b.id=t.library_id WHERE t.server_id=h.server_id AND t.external_id IN (h.item_id,h.parent_item_id)
	 UNION ALL SELECT b.external_id FROM media_libraries b WHERE b.server_id=h.server_id AND b.name=h.library_name`
	importedPlayLibrariesSQL = `SELECT i.library_id WHERE i.library_id IS NOT NULL
	 UNION ALL SELECT b.external_id FROM media_items t JOIN media_libraries b ON b.id=t.library_id WHERE t.server_id=i.server_id AND t.external_id=i.item_id`
)

// playShownSQL is true for a play that isn't from one of the person's private
// libraries. It takes the person twice. A play whose library isn't known counts
// as private on a server where they keep any library private.
func playShownSQL(server, libraries string) string {
	private := `SELECT 1 FROM profile_private_libraries p WHERE p.user_uuid=? AND p.server_id=` + server
	return `(NOT EXISTS(` + private + `) OR EXISTS(` + libraries + `) AND NOT EXISTS(` + private + ` AND p.library_external_id IN (` + libraries + `)))`
}

var (
	recordedPlayShownSQL = playShownSQL("h.server_id", recordedPlayLibrariesSQL)
	importedPlayShownSQL = playShownSQL("i.server_id", importedPlayLibrariesSQL)
)

// readProfileLibraries lists the libraries someone can keep off their profile:
// those they can open, those they played something from, and those that are
// private already.
func readProfileLibraries(ctx context.Context, tx *sql.Tx, user string) ([]profileLibrary, error) {
	rows, err := tx.QueryContext(ctx, `SELECT l.id,l.name,l.server_id,l.external_id,m.server_nickname,m.service_type,
	  EXISTS(SELECT 1 FROM profile_private_libraries p WHERE p.user_uuid=? AND p.server_id=l.server_id AND p.library_external_id=l.external_id) AS private
	 FROM media_libraries l JOIN media_servers m ON m.id=l.server_id
	 WHERE private OR l.is_available=1 AND (EXISTS(SELECT 1 FROM service_links k JOIN service_accounts s ON s.uuid=k.service_uuid
	   WHERE k.user_uuid=? AND k.link_kind='owner' AND s.removed_at IS NULL AND s.server_id=l.server_id AND json_extract(s.service_settings,'$.library_policy_known')=1
	   AND (json_extract(s.service_settings,'$.all_libraries')=1 OR l.external_id IN (SELECT value FROM json_each(coalesce(s.allowed_library_ids,'[]')))))
	  OR l.id IN (SELECT t.library_id FROM media_activity_history h JOIN media_items t ON t.server_id=h.server_id AND t.external_id IN (h.item_id,h.parent_item_id) WHERE `+activityOwnHistory+`)
	  OR (l.server_id,l.external_id) IN (SELECT i.server_id,i.library_id FROM history_imports i JOIN service_accounts s ON s.server_id=i.server_id AND s.external_user_id=i.account_id
	   JOIN service_links k ON k.service_uuid=s.uuid AND k.link_kind='owner' WHERE k.user_uuid=?))
	 ORDER BY m.server_nickname COLLATE NOCASE,m.id,l.name COLLATE NOCASE,l.id`, user, user, user, user, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []profileLibrary{}
	for rows.Next() {
		var l profileLibrary
		if err := rows.Scan(&l.ID, &l.Name, &l.server, &l.external, &l.Server, &l.Type, &l.Private); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func readProfileSettings(ctx context.Context, tx *sql.Tx, user string) (profileSettings, error) {
	choices, err := readProfileChoices(ctx, tx, user)
	if err != nil {
		return profileSettings{}, err
	}
	libraries, err := readProfileLibraries(ctx, tx, user)
	return profileSettings{choices, libraries}, err
}

func profileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errProfileUnavailable):
		fail(w, 404, "PROFILE_UNAVAILABLE", "This profile isn't available")
	default:
		domainError(w, err)
	}
}

// profilesAvailable answers 404 while profiles are turned off.
func (a *App) profilesAvailable(w http.ResponseWriter, r *http.Request) bool {
	enabled, err := profilesEnabled(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return false
	}
	if !enabled {
		fail(w, 404, "PROFILES_OFF", "Profiles are turned off")
	}
	return enabled
}

// ownProfileSettings serves GET /api/account/profile-settings.
func (a *App) ownProfileSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok || !a.profilesAvailable(w, r) {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	settings, err := readProfileSettings(r.Context(), tx, p.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, settings)
}

// unseenCharacter finds characters that would hide or reorder a name's text.
// The joiners that emoji and some scripts need are allowed.
func unseenCharacter(c rune) bool {
	return unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u200b' || c == '\u2060' || c == '\ufeff'
}

func validProfileName(name string) bool {
	visible := func(c rune) bool {
		return unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.IsPunct(c) || unicode.IsSymbol(c)
	}
	return utf8.ValidString(name) && utf8.RuneCountInString(name) <= profileNameMax && !strings.ContainsFunc(name, unseenCharacter) && (name == "" || strings.ContainsFunc(name, visible))
}

func validProfileAbout(about string) bool {
	return utf8.ValidString(about) && utf8.RuneCountInString(about) <= profileAboutMax && !strings.ContainsFunc(about, func(c rune) bool { return c != '\n' && unseenCharacter(c) })
}

type profileSectionsInput struct {
	WatchingNow     *bool `json:"watching_now"`
	RecentlyWatched *bool `json:"recently_watched"`
	MostWatched     *bool `json:"most_watched"`
	Requests        *bool `json:"requests"`
	Joined          *bool `json:"joined"`
}

func (in *profileSectionsInput) complete() bool {
	return in != nil && in.WatchingNow != nil && in.RecentlyWatched != nil && in.MostWatched != nil && in.Requests != nil && in.Joined != nil
}

// saveProfileSettings serves PUT /api/account/profile-settings.
func (a *App) saveProfileSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.principal(w, r)
	if !ok || !a.profilesAvailable(w, r) {
		return
	}
	var in struct {
		Revision  *int64                `json:"revision"`
		Name      *string               `json:"name"`
		About     *string               `json:"about"`
		VisibleTo string                `json:"visible_to"`
		Sections  *profileSectionsInput `json:"sections"`
		Private   *[]int64              `json:"private_libraries"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision == nil || *in.Revision < 0 || in.Name == nil || in.About == nil || in.VisibleTo != profileForMe && in.VisibleTo != profileForEveryone || !in.Sections.complete() || in.Private == nil {
		fail(w, 400, "INVALID_PROFILE", "Something needed is missing or isn't valid")
		return
	}
	name, about := strings.TrimSpace(*in.Name), strings.TrimSpace(strings.ReplaceAll(*in.About, "\r\n", "\n"))
	if !validProfileName(name) {
		fail(w, 400, "INVALID_PROFILE_NAME", "Use a name of up to 40 characters that people can read")
		return
	}
	if !validProfileAbout(about) {
		fail(w, 400, "INVALID_PROFILE_ABOUT", "Write up to 200 characters about yourself")
		return
	}
	if in.VisibleTo == profileForEveryone && name == "" {
		fail(w, 400, "PROFILE_NAME_REQUIRED", "Choose a profile name before others can see your profile")
		return
	}
	var saved profileSettings
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := accountPreferenceAuthority(ctx, tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		current, err := readProfileSettings(ctx, tx, p.UUID)
		if err != nil {
			return err
		}
		if current.Revision != *in.Revision {
			return ErrConflict
		}
		for _, id := range *in.Private {
			if !slices.ContainsFunc(current.Libraries, func(l profileLibrary) bool { return l.ID == id }) {
				return ErrNotFound
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO profiles(user_uuid,name,about,visible_to,shows_watching_now,shows_recently_watched,shows_most_watched,shows_requests,shows_joined,revision,updated_at) VALUES(?,?,?,?,?,?,?,?,?,1,?)
		 ON CONFLICT(user_uuid) DO UPDATE SET name=excluded.name,about=excluded.about,visible_to=excluded.visible_to,shows_watching_now=excluded.shows_watching_now,shows_recently_watched=excluded.shows_recently_watched,
		 shows_most_watched=excluded.shows_most_watched,shows_requests=excluded.shows_requests,shows_joined=excluded.shows_joined,revision=revision+1,updated_at=excluded.updated_at`,
			p.UUID, name, about, in.VisibleTo, *in.Sections.WatchingNow, *in.Sections.RecentlyWatched, *in.Sections.MostWatched, *in.Sections.Requests, *in.Sections.Joined, utcTimestamp(time.Now())); err != nil {
			return err
		}
		// A private library MUM no longer lists stays private.
		for _, l := range current.Libraries {
			query := "DELETE FROM profile_private_libraries WHERE user_uuid=? AND server_id=? AND library_external_id=?"
			if slices.Contains(*in.Private, l.ID) {
				query = "INSERT OR IGNORE INTO profile_private_libraries(user_uuid,server_id,library_external_id) VALUES(?,?,?)"
			}
			if _, err := tx.ExecContext(ctx, query, p.UUID, l.server, l.external); err != nil {
				return err
			}
		}
		if err := auditAction(ctx, tx, p.UUID, "account.profile.save"); err != nil {
			return err
		}
		saved, err = readProfileSettings(ctx, tx, p.UUID)
		return err
	})
	switch {
	case errors.Is(err, ErrConflict):
		fail(w, 409, "PROFILE_CHANGED", "Your profile settings changed since you opened them; reload and try again")
	case errors.Is(err, ErrNotFound):
		fail(w, 400, "UNKNOWN_LIBRARY", "One of the libraries isn't yours to choose")
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, saved)
	}
}

// profilesSettingView serves GET /api/settings/profiles.
func (a *App) profilesSettingView(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "general_settings"); !ok {
		return
	}
	enabled, err := profilesEnabled(r.Context(), a.store.reader)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"enabled": enabled})
}

// saveProfilesSetting serves PUT /api/settings/profiles. What people chose for
// their profiles is kept while they are off.
func (a *App) saveProfilesSetting(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "general_settings")
	if !ok {
		return
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Enabled == nil {
		fail(w, 400, "INVALID_SETTING", "Say whether profiles are on")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "general_settings"); err != nil {
			return err
		}
		value := "false"
		if *in.Enabled {
			value = "true"
		}
		if err := putSetting(r.Context(), tx, profilesSetting, value); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, p.UUID, "settings.profiles.save", map[string]any{"enabled": *in.Enabled})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"enabled": *in.Enabled})
}
