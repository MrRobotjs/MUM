package main

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// tautulliRow is one recorded stretch in a made-up Tautulli database.
type tautulliRow struct {
	id, reference  int
	start, stop    time.Time
	paused         int
	user           int
	kind, item     string
	title, show    string
	decision, live string
}

// tautulliFixture writes a database with the tables Tautulli has.
func tautulliFixture(t *testing.T, machine string, rows []tautulliRow) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tautulli.db")
	db, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
		t.Fatal(err)
	}
	run := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(`CREATE TABLE session_history(id INTEGER PRIMARY KEY,reference_id INTEGER,started INTEGER,stopped INTEGER,rating_key INTEGER,user_id INTEGER,ip_address TEXT,paused_counter INTEGER,player TEXT,product TEXT,platform TEXT,
	 parent_rating_key INTEGER,grandparent_rating_key INTEGER,media_type TEXT,section_id INTEGER,live INTEGER,view_offset INTEGER)`)
	run(`CREATE TABLE session_history_metadata(id INTEGER PRIMARY KEY,title TEXT,parent_title TEXT,grandparent_title TEXT,thumb TEXT,parent_thumb TEXT,grandparent_thumb TEXT,duration INTEGER)`)
	run(`CREATE TABLE session_history_media_info(id INTEGER PRIMARY KEY,transcode_decision TEXT,video_full_resolution TEXT,stream_video_full_resolution TEXT)`)
	run(`CREATE TABLE users(id INTEGER PRIMARY KEY,user_id INTEGER,username TEXT,is_admin INTEGER)`)
	run(`CREATE TABLE library_sections(id INTEGER PRIMARY KEY,server_id TEXT,section_id INTEGER)`)
	run(`INSERT INTO users(user_id,username,is_admin) VALUES(9001,'owner',1),(42,'viewer',0),(77,'stranger',0)`)
	run(`INSERT INTO library_sections(server_id,section_id) VALUES(?,2)`, machine)
	for _, r := range rows {
		live := 0
		if r.live != "" {
			live = 1
		}
		run(`INSERT INTO session_history VALUES(?,?,?,?,?,?,'203.0.113.7',?,'Living room','Plex Web','Chrome',500,600,?,2,?,1200000)`, r.id, r.reference, r.start.Unix(), r.stop.Unix(), r.item, r.user, r.paused, r.kind, live)
		run(`INSERT INTO session_history_metadata VALUES(?,?,'Season 1',?,?,'',?,3600000)`, r.id, r.title, r.show, "/library/metadata/"+r.item+"/thumb/1", map[bool]string{true: "/library/metadata/600/thumb/1"}[r.kind == "episode"])
		run(`INSERT INTO session_history_media_info VALUES(?,?,'1080','720')`, r.id, r.decision)
	}
	run(`UPDATE session_history_media_info SET video_full_resolution='1080p',stream_video_full_resolution='4k'`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// tautulliApp is a Plex server beside a Tautulli that hands out database.
func tautulliApp(t *testing.T, plexHistory *fakePlexHistory, database *[]byte) (*App, *Store, string, int64) {
	t.Helper()
	a, s, token, server := plexHistoryFixture(t, plexHistory)
	history := a.ProviderHTTP.Transport
	a.ProviderHTTP = &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) {
		answer := func(status int, body []byte) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"http://elsewhere.test/"}}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
		}
		switch {
		case r.URL.Host == "plex.test" && r.URL.Path == "/":
			return answer(200, []byte(`<MediaContainer machineIdentifier="this-server" version="1.43.5"/>`))
		case r.URL.Host == "elsewhere.test":
			t.Error("the key followed a redirect")
		case r.URL.Host == "moved.test":
			return answer(302, nil)
		case r.URL.Host == "tautulli.test":
			if r.URL.String() != "http://tautulli.test/tautulli/api/v2?cmd=download_database" {
				t.Error("unexpected request", r.URL)
			}
			if r.Header.Get("X-Api-Key") != "right-key" {
				return answer(401, []byte(`{}`))
			}
			return answer(200, *database)
		}
		return history.RoundTrip(r)
	})}
	return a, s, token, server
}

func tautulliPath(server int64, action string) string {
	return fmt.Sprintf("/api/servers/%d/play-history/tautulli%s", server, action)
}

func waitTautulli(t *testing.T, a *App, token string, server int64) map[string]any {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if got := responseData(t, apiRequest(a, "GET", tautulliPath(server, ""), token, nil, nil)); got["state"] != "reading" {
			return got
		}
	}
	t.Fatal("the check did not finish")
	return nil
}

func checkTautulli(t *testing.T, a *App, token string, server int64, address, key string) map[string]any {
	t.Helper()
	if w := apiRequest(a, "POST", tautulliPath(server, "/connect"), token, map[string]any{"address": address, "api_key": key}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	return waitTautulli(t, a, token, server)
}

func importCheckedTautulli(t *testing.T, a *App, token string, server int64) plexHistoryStatus {
	t.Helper()
	if w := apiRequest(a, "POST", tautulliPath(server, "/import"), token, nil, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	return waitPlexHistory(t, a, token, server)
}

func tautulliCopies(t *testing.T, a *App) int {
	t.Helper()
	entries, err := os.ReadDir(a.tautulliDir())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(entries)
}

const tautulliAddress = "http://tautulli.test/tautulli/"

func TestTautulliImportAddsWhatMUMLacks(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, -6)
	at := func(minutes int) time.Time { return base.Add(time.Duration(minutes) * time.Minute) }
	plexHistory := &fakePlexHistory{failAt: -1, entries: []string{
		plexHistoryEntry("1", "42", "99", at(28)), // the play below that Plex knows too
		plexHistoryEntry("2", "42", "98", at(-9000)),
	}}
	database := tautulliFixture(t, "this-server", []tautulliRow{
		{1, 1, at(0), at(30), 300, 42, "movie", "99", "Film 1", "", "direct play", ""},
		// Paused, and resumed the next day.
		{2, 2, at(100), at(120), 0, 9001, "episode", "71", "The Pilot", "A Show", "transcode", ""},
		{3, 2, at(1500), at(1510), 60, 9001, "episode", "71", "The Pilot", "A Show", "transcode", ""},
		{4, 4, at(200), at(210), 0, 42, "movie", "1234", "Seen by MUM", "", "copy", ""},
		{5, 5, at(300), at(310), 0, 77, "movie", "55", "A Stranger's", "", "copy", ""},
		{6, 6, at(400), at(390), 0, 42, "movie", "56", "Ends before it starts", "", "copy", ""},
		{7, 7, at(500), at(510), 0, 42, "episode", "57", "The News", "", "copy", "live"},
	})
	a, s, token, server := tautulliApp(t, plexHistory, &database)
	viewer, owner := seedExternalService(t, s, server, "42"), seedExternalService(t, s, server, "1")
	activityExec(t, s, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,item_id,media_type,title,first_seen_at,last_seen_at,ended_at,end_reason,paused) VALUES(?,'s1',?,'1234','movie','Seen by MUM',?,?,?,'not_observed',0)`,
		server, viewer, utcTimestamp(at(201)), utcTimestamp(at(210)), utcTimestamp(at(210)))
	if startPlexHistory(a, token, server) != 202 {
		t.Fatal("Plex import not started")
	}
	waitPlexHistory(t, a, token, server)

	if w := apiRequest(a, "POST", tautulliPath(server, "/import"), token, nil, nil); w.Code != 409 {
		t.Fatal("imported without a check", w.Code)
	}
	got := checkTautulli(t, a, token, server, tautulliAddress, "right-key")
	summary, _ := got["summary"].(map[string]any)
	for field, want := range map[string]any{"plays": 5.0, "people": 3.0, "unknown_people": 1.0, "new_plays": 3.0, "updated_plays": 1.0, "already_recorded": 1.0, "already_stored": 0.0, "skipped": 1.0, "other_servers": false,
		"oldest_play": utcTimestamp(at(0)), "newest_play": utcTimestamp(at(500))} {
		if got["state"] != "ready" || summary[field] != want {
			t.Fatal(field, "want", want, got)
		}
	}
	if countRows(t, s, "SELECT count(*) FROM history_imports WHERE started_at IS NOT NULL") != 0 {
		t.Fatal("the check stored something")
	}
	status := importCheckedTautulli(t, a, token, server)
	if status.State != "completed" || status.Total != 5 || status.Read != 5 || status.Added != 3 || status.AlreadyRecorded != 1 || status.UnknownAccounts != 1 || status.StoredPlays != 5 {
		t.Fatalf("%+v", status)
	}
	if tautulliCopies(t, a) != 0 {
		t.Fatal("the copy was kept")
	}

	// The Plex entry gained the details and kept its place.
	var account, start, stop, until, client, method, source, stream, ip, poster string
	var watched, paused int64
	read := func(item string) {
		t.Helper()
		if err := s.reader.QueryRow(`SELECT account_id,started_at,stopped_at,playing_until,client,play_method,source_resolution,stream_resolution,ip_address,poster_item,watched_seconds,paused_seconds FROM history_imports WHERE item_id=? AND viewed_at=started_at`, item).
			Scan(&account, &start, &stop, &until, &client, &method, &source, &stream, &ip, &poster, &watched, &paused); err != nil {
			t.Fatal(item, err)
		}
	}
	read("99")
	if account != "42" || start != utcTimestamp(at(0)) || stop != utcTimestamp(at(30)) || until != stop || client != "Plex Web" || method != "direct_play" || source != "1080p" || stream != "4K" || ip != "203.0.113.7" || watched != 1500 || paused != 300 {
		t.Fatal(account, start, stop, until, client, method, source, stream, ip, watched, paused)
	}
	// Two stretches are one play of the owner, whose Plex account is 1 in MUM.
	read("71")
	if account != "1" || stop != utcTimestamp(at(1510)) || until != utcTimestamp(at(130)) || watched != 1740 || paused != 60 || poster != "600" {
		t.Fatal(account, stop, until, watched, paused, poster)
	}

	// Neither import repeats a play the other brought in.
	if startPlexHistory(a, token, server) != 202 {
		t.Fatal("Plex import not started")
	}
	if status = waitPlexHistory(t, a, token, server); status.Added != 0 || status.AlreadyStored != 2 || status.StoredPlays != 5 {
		t.Fatalf("Plex again %+v", status)
	}
	if again := checkTautulli(t, a, token, server, tautulliAddress, "right-key")["summary"].(map[string]any); again["already_stored"] != 4.0 || again["new_plays"] != 0.0 || again["updated_plays"] != 0.0 {
		t.Fatal(again)
	}
	if status = importCheckedTautulli(t, a, token, server); status.Added != 0 || status.StoredPlays != 5 {
		t.Fatalf("Tautulli again %+v", status)
	}
	runs := responseData(t, apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/play-history/imports", server), token, nil, nil))["imports"].([]any)
	if first := runs[2].(map[string]any); len(runs) != 4 || first["source"] != "tautulli" || first["added"] != 3.0 || first["updated"] != 1.0 {
		t.Fatal(runs)
	}

	// History shows the details, and its stream filter finds them.
	items := func(query string) []any {
		t.Helper()
		w := apiRequest(a, "GET", "/api/activity/timeline?server="+fmt.Sprint(server)+query, token, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return responseData(t, w)["items"].([]any)
	}
	if list := items("&records=server&methods=transcode"); len(list) != 1 || list[0].(map[string]any)["title"] != "The Pilot" || list[0].(map[string]any)["from_tautulli"] != true ||
		list[0].(map[string]any)["player"] != "Living room" || list[0].(map[string]any)["watched_seconds"] != "1740" || list[0].(map[string]any)["person_uuid"] != owner {
		t.Fatal(list)
	}
	if len(items("")) != 5 { // the stranger's play waits for the account
		t.Fatal(items(""))
	}

	// A person's totals have the time and the player.
	totals := responseData(t, apiRequest(a, "GET", "/api/activity/identities/"+owner+"/plays?scope=all&source=all", token, nil, nil))
	all := totals["periods"].([]any)[3].(map[string]any)
	if all["plays"] != "1" || all["timed_plays"] != "1" || all["seconds"] != "1740" || len(totals["players"].([]any)) != 1 {
		t.Fatal(totals)
	}

	// Graph queries count them, MUM's own play and nothing of Plex's own list.
	tx, err := s.reader.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	active := map[int64]bool{server: true}
	query := graphQuery{Days: 30, Zone: time.UTC}
	devices, err := readGraphDevices(t.Context(), tx, query, utcTimestamp(base.AddDate(0, 0, -20)), active)
	if err != nil || devices.Considered != 4 || devices.Methods[server]["transcode"] != 1 {
		t.Fatal(devices, err)
	}
	breakdowns, err := readGraphBreakdowns(t.Context(), tx, query, owner, "plays", time.Now().UTC(), active)
	if err != nil {
		t.Fatal(err)
	}
	if people := breakdowns["users_media"].([]graphBreakdownRow); len(people) != 1 || people[0].Seconds["tv"] != 1740 {
		t.Fatal(people)
	}
	// The day between the two stretches has no stream.
	streams := int64(0)
	for _, day := range breakdowns["concurrent_modes"].([]*graphBreakdownRow) {
		if day.Label > at(130).Format("2006-01-02") {
			streams += day.Plays["total"]
		}
	}
	if streams != 0 {
		t.Fatal("a stream lasted until the play was resumed", streams)
	}
	for _, path := range []string{"/api/activity/statistics?days=0&imported=1", fmt.Sprintf("/api/servers/%d/library-activity", server), fmt.Sprintf("/api/servers/%d/accounts", server)} {
		if w := apiRequest(a, "GET", path, token, nil, nil); w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	statistics := responseData(t, apiRequest(a, "GET", "/api/activity/statistics?days=0&imported=1", token, nil, nil))
	if platforms := statistics["platforms"].([]any); len(platforms) != 1 || platforms[0].(map[string]any)["plays"] != 4.0 {
		t.Fatal(platforms)
	}
}

func TestTautulliCheckRefusesWhatItCannotUse(t *testing.T) {
	database := tautulliFixture(t, "another-server", nil)
	a, s, token, server := tautulliApp(t, &fakePlexHistory{failAt: -1}, &database)
	expect := func(want string, got map[string]any) {
		t.Helper()
		if got["state"] != "failed" || got["error_code"] != want || got["summary"] != nil || tautulliCopies(t, a) != 0 {
			t.Fatal("want", want, got, tautulliCopies(t, a))
		}
	}
	expect("other_server", checkTautulli(t, a, token, server, tautulliAddress, "right-key"))
	expect("key_refused", checkTautulli(t, a, token, server, tautulliAddress, "wrong-key"))
	expect("tautulli_unreachable", checkTautulli(t, a, token, server, "http://moved.test", "right-key"))
	database = []byte(`{"response": {"result": "error"}}`)
	expect("not_tautulli", checkTautulli(t, a, token, server, tautulliAddress, "right-key"))
	database = append([]byte("SQLite format 3\x00"), bytes.Repeat([]byte("x"), 8000)...)
	expect("not_tautulli", checkTautulli(t, a, token, server, tautulliAddress, "right-key"))

	// A file is checked the same way.
	send := func(content []byte, kind string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", tautulliPath(server, "/file"), bytes.NewReader(content))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		noteUndocumentedAnswer(r, w)
		return w
	}
	if w := send(nil, "text/plain"); w.Code != 415 {
		t.Fatal(w.Code)
	}
	if w := send([]byte("not a database"), "application/octet-stream"); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	expect("not_tautulli", waitTautulli(t, a, token, server))
	if w := send(tautulliFixture(t, "this-server", nil), "application/octet-stream"); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := waitTautulli(t, a, token, server); got["state"] != "ready" || got["source"] != "file" || tautulliCopies(t, a) != 1 {
		t.Fatal(got)
	}
	if got := responseData(t, apiRequest(a, "DELETE", tautulliPath(server, ""), token, nil, nil)); got["state"] != "none" || tautulliCopies(t, a) != 0 {
		t.Fatal(got)
	}

	for _, body := range []map[string]any{{"address": "tautulli.test", "api_key": "k"}, {"address": "http://user:pass@tautulli.test", "api_key": "k"}, {"address": "http://tautulli.test", "api_key": ""}, {"address": "http://tautulli.test", "api_key": "a b"}} {
		if w := apiRequest(a, "POST", tautulliPath(server, "/connect"), token, body, nil); w.Code != 400 || strings.Contains(w.Body.String(), "pass") {
			t.Fatal(body, w.Code, w.Body.String())
		}
	}
	// Nothing of the connection is kept.
	if countRows(t, s, "SELECT count(*) FROM settings WHERE value LIKE '%right-key%'")+countRows(t, s, "SELECT count(*) FROM audit_events WHERE details LIKE '%right-key%'") != 0 {
		t.Fatal("the API key was saved")
	}
	for _, call := range [][2]string{{"GET", ""}, {"DELETE", ""}, {"POST", "/connect"}, {"POST", "/file"}, {"POST", "/import"}} {
		if w := apiRequest(a, call[0], tautulliPath(server, call[1]), "", nil, nil); w.Code != 401 {
			t.Fatal(call, w.Code)
		}
	}
	activityExec(t, s, "UPDATE media_servers SET service_type='jellyfin' WHERE id=?", server)
	if w := apiRequest(a, "POST", tautulliPath(server, "/connect"), token, map[string]any{"address": "http://tautulli.test", "api_key": "k"}, nil); w.Code != 409 {
		t.Fatal(w.Code)
	}
}

// While a check runs, its answer says which step it is on and how far it is.
func TestTautulliCheckShowsItsProgress(t *testing.T) {
	database := tautulliFixture(t, "this-server", []tautulliRow{{1, 1, time.Now().Add(-time.Hour), time.Now().Add(-time.Minute), 0, 42, "movie", "99", "Film 1", "", "copy", ""}})
	a, _, token, server := tautulliApp(t, &fakePlexHistory{failAt: -1}, &database)
	others := a.ProviderHTTP.Transport
	copying, first, rest := make(chan struct{}), make(chan struct{}), make(chan struct{})
	a.ProviderHTTP = &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "tautulli.test" {
			return others.RoundTrip(r)
		}
		<-copying
		in, out := io.Pipe()
		go func() {
			_, _ = out.Write(database[:4096])
			close(first)
			<-rest
			_, _ = out.Write(database[4096:])
			_ = out.Close()
		}()
		return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(database)), Body: in, Request: r}, nil
	})}
	progress := func() map[string]any {
		t.Helper()
		got := responseData(t, apiRequest(a, "GET", tautulliPath(server, ""), token, nil, nil))
		if got["state"] != "reading" {
			t.Fatal(got)
		}
		return got["progress"].(map[string]any)
	}
	if w := apiRequest(a, "POST", tautulliPath(server, "/connect"), token, map[string]any{"address": tautulliAddress, "api_key": "right-key"}, nil); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if got := progress(); got["step"] != "waiting" || got["total"] != nil || got["done"] != 0.0 || got["seconds"] != 0.0 {
		t.Fatal(got)
	}
	close(copying)
	<-first
	for deadline := time.Now().Add(5 * time.Second); progress()["done"] != 4096.0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(progress())
		}
	}
	if got := progress(); got["step"] != "receiving" || got["total"] != float64(len(database)) {
		t.Fatal(got)
	}
	close(rest)
	if got := waitTautulli(t, a, token, server); got["state"] != "ready" || got["progress"] != nil {
		t.Fatal(got)
	}
}

// A song on repeat has one Plex entry for every play.
func TestTautulliImportKeepsRepeatedPlaysApart(t *testing.T) {
	base := time.Now().UTC().Truncate(time.Second).AddDate(0, 0, -3)
	plexHistory := &fakePlexHistory{failAt: -1}
	var rows []tautulliRow
	for i := range 4 {
		start := base.Add(time.Duration(i) * 3 * time.Minute)
		rows = append(rows, tautulliRow{i + 1, i + 1, start, start.Add(3 * time.Minute), 0, 42, "track", "31", "Film x", "", "direct play", ""})
		plexHistory.entries = append(plexHistory.entries, plexHistoryEntry(fmt.Sprint(i), "42", "31", start.Add(170*time.Second)))
	}
	database := tautulliFixture(t, "this-server", rows)
	a, s, token, server := tautulliApp(t, plexHistory, &database)
	seedExternalService(t, s, server, "42")
	startPlexHistory(a, token, server)
	waitPlexHistory(t, a, token, server)
	checkTautulli(t, a, token, server, tautulliAddress, "right-key")
	if status := importCheckedTautulli(t, a, token, server); status.StoredPlays != 4 || status.Added != 0 || countRows(t, s, "SELECT count(*) FROM history_imports WHERE started_at IS NOT NULL") != 4 {
		t.Fatalf("%+v", status)
	}
}
