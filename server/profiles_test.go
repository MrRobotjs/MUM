package main

import (
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// profileFixture is a member with one stream, two libraries ("open" and
// "closed") and a play from each, and somebody else who looks at them.
func profileFixture(t *testing.T) (activityViewFixture, string) {
	t.Helper()
	f, _, stranger := homeStreamFixture(t)
	addHomeLibraries(t, f)
	now := time.Now()
	seedWatch(t, f, "s1", "openNewest", "movie", "Newest", now.Add(-50*time.Hour), 90)
	seedWatch(t, f, "s2", "closedSecret", "movie", "Secret", now.Add(-26*time.Hour), 90)
	return f, stranger
}

func profileBody(revision int, change func(map[string]any)) map[string]any {
	body := map[string]any{"revision": revision, "name": "Robin", "about": "Slow films.", "visible_to": "everyone", "private_libraries": []int64{},
		"sections": map[string]bool{"watching_now": true, "recently_watched": true, "most_watched": true, "requests": true, "joined": true}}
	if change != nil {
		change(body)
	}
	return body
}

func saveProfile(t *testing.T, f activityViewFixture, revision int, change func(map[string]any)) map[string]any {
	t.Helper()
	w := apiRequest(f.app, "PUT", "/api/account/profile-settings", f.token, profileBody(revision, change), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func readProfile(t *testing.T, a *App, session, user string) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/profiles/"+user, session, nil, nil)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func profileTitlesOf(page map[string]any, part string) []string {
	titles := []string{}
	list, _ := page[part].([]any)
	for _, item := range list {
		titles = append(titles, item.(map[string]any)["title"].(string))
	}
	return titles
}

func libraryID(t *testing.T, f activityViewFixture, external string) int64 {
	t.Helper()
	var id int64
	if err := f.store.reader.QueryRow("SELECT id FROM media_libraries WHERE external_id=?", external).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProfileIsPrivateUntilShared(t *testing.T) {
	f, stranger := profileFixture(t)
	settings := responseData(t, apiRequest(f.app, "GET", "/api/account/profile-settings", f.token, nil, nil))
	if settings["visible_to"] != "me" || settings["revision"] != float64(0) || settings["name"] != "" {
		t.Fatal(settings)
	}
	own := readProfile(t, f.app, f.token, f.user)
	if own["mine"] != true || own["name"] == "" || own["sharing"].(map[string]any)["visible_to"] != "me" || len(profileTitlesOf(own, "recently_watched")) != 2 || len(profileTitlesOf(own, "watching_now")) != 1 {
		t.Fatal(own)
	}
	// Private, unknown, malformed and administrators' looks all answer alike.
	unknown := apiRequest(f.app, "GET", "/api/profiles/00000000-0000-4000-8000-000000000000", stranger, nil, nil)
	for _, w := range []*struct{ session, path string }{{stranger, f.user}, {f.ownerToken, f.user}, {f.token, f.user + "?as=others"}, {stranger, "nobody"}} {
		got := apiRequest(f.app, "GET", "/api/profiles/"+w.path, w.session, nil, nil)
		if got.Code != 404 || got.Body.String() != unknown.Body.String() {
			t.Fatal(w.path, got.Code, got.Body.String())
		}
	}
	if apiRequest(f.app, "GET", "/api/profiles/"+f.user, "", nil, nil).Code != 401 {
		t.Fatal("read without signing in")
	}
}

func TestProfileShowsOthersOnlyWhatIsShared(t *testing.T) {
	f, stranger := profileFixture(t)
	saveProfile(t, f, 0, nil)
	page := readProfile(t, f.app, stranger, f.user)
	if page["name"] != "Robin" || page["mine"] != false || page["sharing"] != nil || page["joined"] == nil {
		t.Fatal(page)
	}
	if got := profileTitlesOf(page, "recently_watched"); !slices.Equal(got, []string{"Secret", "Newest"}) {
		t.Fatal(got)
	}
	if len(profileTitlesOf(page, "watching_now")) != 1 {
		t.Fatal(page["watching_now"])
	}
	body := apiRequest(f.app, "GET", "/api/profiles/"+f.user, stranger, nil, nil).Body.String()
	for _, private := range []string{"username", "server", "email", "device", "Living room", "203.0.113", "played_at", "first_seen", "raw-secret", "hidden-profile", "/media/private"} {
		if strings.Contains(body, private) {
			t.Errorf("a profile gives away %q: %s", private, body)
		}
	}

	hidden := saveProfile(t, f, 1, func(b map[string]any) {
		b["sections"] = map[string]bool{"watching_now": false, "recently_watched": false, "most_watched": false, "requests": false, "joined": false}
	})
	if hidden["revision"] != float64(2) {
		t.Fatal(hidden)
	}
	page = readProfile(t, f.app, stranger, f.user)
	for _, part := range []string{"watching_now", "recently_watched", "most_watched", "requests", "joined"} {
		if value, listed := page[part]; !listed || value != nil {
			t.Errorf("%s is shown: %v", part, value)
		}
	}
	if len(profileTitlesOf(readProfile(t, f.app, f.token, f.user), "recently_watched")) != 2 {
		t.Fatal("the person no longer sees their own plays")
	}
}

func TestProfileLeavesPrivateLibrariesOut(t *testing.T) {
	f, stranger := profileFixture(t)
	// This play's library isn't known, so it may be a private one.
	seedWatch(t, f, "s3", "gone", "movie", "Mystery", time.Now().Add(-75*time.Hour), 90)
	saveProfile(t, f, 0, nil)
	if got := profileTitlesOf(readProfile(t, f.app, stranger, f.user), "recently_watched"); !slices.Equal(got, []string{"Secret", "Newest", "Mystery"}) {
		t.Fatal(got)
	}
	saved := saveProfile(t, f, 1, func(b map[string]any) { b["private_libraries"] = []int64{libraryID(t, f, "closed")} })
	for _, l := range saved["libraries"].([]any) {
		if l := l.(map[string]any); l["private"] != (l["name"] == "Private films") {
			t.Fatal(l)
		}
	}
	page := readProfile(t, f.app, stranger, f.user)
	if got := profileTitlesOf(page, "recently_watched"); !slices.Equal(got, []string{"Newest"}) {
		t.Fatal(got)
	}
	if got := profileTitlesOf(page, "watching_now"); len(got) != 0 {
		t.Fatal("a stream from an unknown library is shown", got)
	}
	for _, title := range profileTitlesOf(page, "most_watched") {
		if title != "Newest" {
			t.Fatal("most watched shows", title)
		}
	}
	marks := map[string]any{}
	for _, item := range readProfile(t, f.app, f.token, f.user)["recently_watched"].([]any) {
		item := item.(map[string]any)
		marks[item["title"].(string)] = item["private"]
	}
	if !maps.Equal(marks, map[string]any{"Secret": true, "Newest": false, "Mystery": true}) {
		t.Fatal(marks)
	}
	// Read again under a new row, the library is still private.
	activityExec(t, f.store, "DELETE FROM media_items WHERE external_id LIKE 'closed%'")
	activityExec(t, f.store, "DELETE FROM media_libraries WHERE external_id='closed'")
	if got := profileTitlesOf(readProfile(t, f.app, stranger, f.user), "recently_watched"); !slices.Equal(got, []string{"Newest"}) {
		t.Fatal(got)
	}
	saveProfile(t, f, 2, nil)
	var kept int
	if err := f.store.reader.QueryRow("SELECT count(*) FROM profile_private_libraries").Scan(&kept); err != nil || kept != 1 {
		t.Fatal("a library that isn't listed now stopped being private", kept, err)
	}
}

func TestProfileCountsMostWatched(t *testing.T) {
	f, stranger := profileFixture(t)
	now := time.Now()
	start := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.Local)
	at := func(i int) time.Time { return start.Add(now.Sub(start) / 100 * time.Duration(i)) }
	activityExec(t, f.store, "DELETE FROM media_activity_current")
	activityExec(t, f.store, "DELETE FROM media_activity_history")
	for i, item := range []string{"e1", "e2", "e2"} {
		seedWatch(t, f, "tv"+string(rune('a'+i)), item, "episode", item, at(50+i), 1)
	}
	activityExec(t, f.store, "UPDATE media_activity_history SET parent_title='A Show',parent_item_id='show'")
	for i := range 4 {
		seedWatch(t, f, "film"+string(rune('a'+i)), "openNew", "movie", "New", at(60+i), 1)
	}
	seedWatch(t, f, "old", "openOld", "movie", "Old", start.Add(-time.Hour), 1)
	activityExec(t, f.store, `INSERT INTO history_imports(server_id,entry_key,account_id,viewed_at,media_type,item_id,title,imported_at) SELECT server_id,'early',external_user_id,?2,'movie','openNew','New',?2 FROM service_accounts WHERE uuid=?1
	 UNION ALL SELECT server_id,'late',external_user_id,?3,'movie','openNew','New',?3 FROM service_accounts WHERE uuid=?1`, f.service, utcTimestamp(at(1)), utcTimestamp(at(61)))
	saveProfile(t, f, 0, nil)
	got := readProfile(t, f.app, stranger, f.user)["most_watched"].([]any)
	if len(got) != 2 {
		t.Fatal(got)
	}
	film, show := got[0].(map[string]any), got[1].(map[string]any)
	// The recording made before the year began means MUM has every play since.
	if film["title"] != "New" || film["count"] != float64(4) || film["counted"] != "plays" || show["title"] != "A Show" || show["count"] != float64(2) || show["counted"] != "episodes" {
		t.Fatal(got)
	}
	activityExec(t, f.store, "DELETE FROM media_activity_history WHERE external_session_id='old'")
	film = readProfile(t, f.app, stranger, f.user)["most_watched"].([]any)[0].(map[string]any)
	if film["count"] != float64(5) {
		t.Fatal("an imported play from before the first recording isn't counted once", film)
	}
}

func TestProfilePicturesFollowThePrivacySettings(t *testing.T) {
	f, stranger := profileFixture(t)
	closed := libraryID(t, f, "closed")
	saveProfile(t, f, 0, nil)
	page := readProfile(t, f.app, stranger, f.user)
	read := func(link string, session string) bool {
		u, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.Split(strings.TrimPrefix(u.Path, "/api/profiles/"), "/")
		if len(parts) != 4 || parts[0] != f.user || parts[1] != "posters" {
			t.Fatal(link)
		}
		var id int64
		for _, c := range parts[3] {
			id = id*10 + int64(c-'0')
		}
		tx, err := f.store.reader.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		p, err := authenticate(t.Context(), tx, session)
		if err != nil {
			t.Fatal(err)
		}
		return profilePosterReader(parts[0], parts[2], id)(t.Context(), tx, p.UUID) == nil
	}
	posters := map[string]string{}
	for _, part := range []string{"recently_watched", "watching_now"} {
		for _, item := range page[part].([]any) {
			item := item.(map[string]any)
			posters[item["title"].(string)] = item["poster_url"].(string)
		}
	}
	if len(posters) != 3 {
		t.Fatal(posters)
	}
	for title, link := range posters {
		if !read(link, stranger) || !read(link, f.ownerToken) {
			t.Error("can't see the poster of", title)
		}
		// A link signed for one person's profile isn't good for another's.
		other := strings.Replace(link, f.user, "00000000-0000-4000-8000-000000000000", 1)
		if w := apiRequest(f.app, "GET", other, "", nil, nil); w.Code != 403 && w.Code != 404 {
			t.Error("a changed link answered", w.Code)
		}
	}
	saveProfile(t, f, 1, func(b map[string]any) { b["private_libraries"] = []int64{closed} })
	if read(posters["Secret"], stranger) || read(posters["Secret"], f.ownerToken) || !read(posters["Newest"], stranger) {
		t.Fatal("an old link still shows a private title, or no longer a shared one")
	}
	saveProfile(t, f, 2, func(b map[string]any) {
		b["sections"] = map[string]bool{"watching_now": true, "recently_watched": false, "most_watched": false, "requests": false, "joined": false}
	})
	if read(posters["Newest"], stranger) {
		t.Fatal("an old link shows a part that is off")
	}
	saveProfile(t, f, 3, func(b map[string]any) { b["visible_to"] = "me" })
	for title, link := range posters {
		if read(link, stranger) {
			t.Error("an old link shows a private profile's", title)
		}
	}
}

func TestProfileSettingsRefuseWhatIsNotValid(t *testing.T) {
	f, stranger := profileFixture(t)
	for _, c := range []struct {
		code   string
		change func(map[string]any)
	}{
		{"PROFILE_NAME_REQUIRED", func(b map[string]any) { b["name"] = "  " }},
		{"INVALID_PROFILE_NAME", func(b map[string]any) { b["name"] = strings.Repeat("a", 41) }},
		{"INVALID_PROFILE_NAME", func(b map[string]any) { b["name"] = "Ro\u202ebin" }},
		{"INVALID_PROFILE_NAME", func(b map[string]any) { b["name"] = "\u200b" }},
		{"INVALID_PROFILE_ABOUT", func(b map[string]any) { b["about"] = strings.Repeat("é", 201) }},
		{"INVALID_PROFILE", func(b map[string]any) { b["visible_to"] = "public" }},
		{"INVALID_PROFILE", func(b map[string]any) { delete(b, "private_libraries") }},
		{"INVALID_PROFILE", func(b map[string]any) { b["sections"] = map[string]bool{"joined": true} }},
		{"UNKNOWN_LIBRARY", func(b map[string]any) { b["private_libraries"] = []int64{999} }},
	} {
		w := apiRequest(f.app, "PUT", "/api/account/profile-settings", f.token, profileBody(0, c.change), nil)
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"`+c.code+`"`) {
			t.Error(c.code, w.Code, w.Body.String())
		}
	}
	// A library is only offered to those who can open it or played from it.
	w := apiRequest(f.app, "PUT", "/api/account/profile-settings", stranger, profileBody(0, func(b map[string]any) { b["private_libraries"] = []int64{libraryID(t, f, "open")} }), nil)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "UNKNOWN_LIBRARY") {
		t.Fatal(w.Code, w.Body.String())
	}
	saved := saveProfile(t, f, 0, func(b map[string]any) { b["name"], b["about"] = " Zoë 👩‍🚀 ", strings.Repeat("é", 199)+"\n" })
	if saved["name"] != "Zoë 👩‍🚀" || saved["revision"] != float64(1) {
		t.Fatal(saved)
	}
	if w := apiRequest(f.app, "PUT", "/api/account/profile-settings", f.token, profileBody(0, nil), nil); w.Code != 409 {
		t.Fatal("an old form was saved", w.Code)
	}
}

func TestProfilesCanBeTurnedOffForEveryone(t *testing.T) {
	f, stranger := profileFixture(t)
	saveProfile(t, f, 0, nil)
	if w := apiRequest(f.app, "PUT", "/api/settings/profiles", stranger, map[string]any{"enabled": false}, nil); w.Code != 403 {
		t.Fatal("a member turned profiles off", w.Code)
	}
	if apiRequest(f.app, "GET", "/api/settings/profiles", stranger, nil, nil).Code != 403 {
		t.Fatal("a member read the setting")
	}
	if got := responseData(t, apiRequest(f.app, "GET", "/api/settings/profiles", f.ownerToken, nil, nil)); got["enabled"] != true {
		t.Fatal(got)
	}
	if w := apiRequest(f.app, "PUT", "/api/settings/profiles", f.ownerToken, map[string]any{"enabled": false}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, path := range []string{"/api/profiles/" + f.user, "/api/account/profile-settings"} {
		if w := apiRequest(f.app, "GET", path, f.token, nil, nil); w.Code != 404 || !strings.Contains(w.Body.String(), "PROFILES_OFF") {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(f.app, "PUT", "/api/account/profile-settings", f.token, profileBody(1, nil), nil); w.Code != 404 {
		t.Fatal(w.Code)
	}
	tx, err := f.store.reader.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := profilePosterReader(f.user, profilePosterRecorded, 1)(t.Context(), tx, f.user); err != ErrForbidden {
		t.Fatal("a picture is shown while profiles are off", err)
	}
	apiRequest(f.app, "PUT", "/api/settings/profiles", f.ownerToken, map[string]any{"enabled": true}, nil)
	if readProfile(t, f.app, stranger, f.user)["name"] != "Robin" {
		t.Fatal("turning profiles off forgot what people chose")
	}
}

func TestClosedAccountsHaveNoProfile(t *testing.T) {
	f, stranger := profileFixture(t)
	saveProfile(t, f, 0, func(b map[string]any) { b["private_libraries"] = []int64{libraryID(t, f, "closed")} })
	activityExec(t, f.store, "UPDATE user_accounts SET access_expires_at=? WHERE uuid=?", utcTimestamp(time.Now().Add(-time.Hour)), f.user)
	if apiRequest(f.app, "GET", "/api/profiles/"+f.user, stranger, nil, nil).Code != 404 {
		t.Fatal("an expired account's profile is shown")
	}
	activityExec(t, f.store, "UPDATE user_accounts SET access_expires_at=NULL,deleted_at=?,is_active=0 WHERE uuid=?", utcTimestamp(time.Now()), f.user)
	if apiRequest(f.app, "GET", "/api/profiles/"+f.user, stranger, nil, nil).Code != 404 {
		t.Fatal("a deleted account's profile is shown")
	}
	var left int
	if err := f.store.reader.QueryRow("SELECT (SELECT count(*) FROM profiles)+(SELECT count(*) FROM profile_private_libraries)").Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
}

func TestDaysAgoCountsCalendarDays(t *testing.T) {
	now := time.Date(2026, 3, 10, 0, 5, 0, 0, time.Local)
	for ago, want := range map[time.Duration]int{0: 0, 10 * time.Minute: 1, 24 * time.Hour: 1, 25 * time.Hour: 2, -time.Hour: 0} {
		if got, err := daysAgo(utcTimestamp(now.Add(-ago)), now); err != nil || got != want {
			t.Error(ago, got, want, err)
		}
	}
}

func seedProfileRequest(t *testing.T, f activityViewFixture) {
	t.Helper()
	at := utcTimestamp(time.Now())
	activityExec(t, f.store, "UPDATE discover_settings SET enabled=1")
	activityExec(t, f.store, "INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(1,'movie',603,'Asked for',?1,?1),(2,'movie',604,'Turned down',?1,?1)", at)
	activityExec(t, f.store, "INSERT INTO media_requests(title_id,media_type,requested_by,status,decline_reason,created_at,updated_at) VALUES(1,'movie',?1,'pending',NULL,?2,?2),(2,'movie',?1,'declined','Not this one',?2,?2)", f.user, at)
}

func TestProfileRequestsLeaveOutRefusals(t *testing.T) {
	f, stranger := profileFixture(t)
	seedProfileRequest(t, f)
	saveProfile(t, f, 0, nil)
	page := readProfile(t, f.app, stranger, f.user)
	if got := profileTitlesOf(page, "requests"); !slices.Equal(got, []string{"Asked for"}) {
		t.Fatal(got)
	}
	activityExec(t, f.store, "UPDATE discover_settings SET enabled=0")
	if got := profileTitlesOf(readProfile(t, f.app, stranger, f.user), "requests"); len(got) != 0 {
		t.Fatal("requests are shown while Discover is off", got)
	}
}
