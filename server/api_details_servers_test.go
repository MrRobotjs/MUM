package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// apiExampleChecks compares examples with real answers and remembers which.
type apiExampleChecks struct {
	t       *testing.T
	checked map[string]bool
}

func newAPIExampleChecks(t *testing.T) *apiExampleChecks {
	return &apiExampleChecks{t: t, checked: map[string]bool{}}
}

// call sends a request, with parts replacing the names in the address and
// query added after it.
func (c *apiExampleChecks) call(a *App, route, query, token string, body any, cookie *http.Cookie, parts ...string) (map[string]any, *httptest.ResponseRecorder) {
	c.t.Helper()
	method, path, _ := strings.Cut(route, " ")
	w := apiRequest(a, method, strings.NewReplacer(parts...).Replace(path)+query, token, body, cookie)
	c.checked[route] = true
	return checkAPIExample(c.t, route, w), w
}

// all fails for every endpoint of the group that was not compared.
func (c *apiExampleChecks) all(group map[string]apiDetail) {
	c.t.Helper()
	for route := range group {
		if !c.checked[route] {
			c.t.Error("not compared with a real answer:", route)
		}
	}
}

func TestAPIServerExamplesMatchRealAnswers(t *testing.T) {
	c := newAPIExampleChecks(t)
	empty := map[string]any{}
	on := func(server int64) []string { return []string{"{server}", fmt.Sprint(server)} }

	// Servers, with an Overseerr on the one of Plex.
	overseerr := newOverseerrFixture(t)
	a, s, token, _, _ := roleReadFixture(t)
	plexServer := overseerrServer(t, a, token, overseerr)
	seedPlexAccount(t, s, plexServer, "1001", "viewer")
	if err := a.refreshOverseerrLinks(t.Context(), plexServer); err != nil {
		t.Fatal(err)
	}
	c.call(a, "POST /api/servers/{server}/overseerr/requests/{request}/{action}", "", token, nil, nil, "{server}", fmt.Sprint(plexServer), "{request}", "41", "{action}", "approve")
	c.call(a, "GET /api/servers", "?service_type=plex", token, nil, nil)
	c.call(a, "GET /api/providers/{provider}/servers", "", token, nil, nil, "{provider}", "plex")
	c.call(a, "GET /api/servers/{server}", "", token, nil, nil, on(plexServer)...)
	c.call(a, "GET /api/providers", "", token, nil, nil)
	c.call(a, "POST /api/providers/{provider}/disable", "", token, nil, nil, "{provider}", "plex")
	c.call(a, "POST /api/providers/{provider}/enable", "", token, nil, nil, "{provider}", "plex")

	// A server from adding it to removing it, with syncs in between.
	a, s = testApp(t)
	token, _ = bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	a.ProviderHTTP = &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) { return http.DefaultTransport.RoundTrip(r) })}
	fields := func(name string) map[string]any {
		return map[string]any{"server_nickname": name, "url": upstream.URL, "api_key": "fixture-secret"}
	}
	c.call(a, "POST /api/providers/{provider}/test-connection", "", token, map[string]any{"url": upstream.URL, "api_key": "fixture-secret", "overseerr_enabled": true, "overseerr_url": overseerr.server.URL, "overseerr_api_key": overseerr.key}, nil, "{provider}", "jellyfin")
	added, _ := c.call(a, "POST /api/providers/{provider}/servers", "", token, fields("First"), nil, "{provider}", "jellyfin")
	first := int64(added["id"].(float64))
	c.call(a, "DELETE /api/servers/{server}", "", token, nil, nil, on(first)...)
	second := fields("Second")
	second["service_type"] = "jellyfin"
	added, _ = c.call(a, "POST /api/servers", "", token, second, nil)
	server := int64(added["id"].(float64))
	c.call(a, "PATCH /api/servers/{server}", "", token, map[string]any{"server_nickname": "Renamed", "revision": added["revision"]}, nil, on(server)...)
	c.call(a, "POST /api/servers/{server}/test-connection", "", token, nil, nil, on(server)...)
	for _, route := range []string{"POST /api/servers/{server}/sync", "POST /api/servers/{server}/sync-users", "POST /api/servers/{server}/sync-libraries"} {
		c.call(a, route, "", token, nil, nil, on(server)...)
	}
	c.call(a, "GET /api/sync/status", "", token, nil, nil)
	settings, _ := c.call(a, "GET /api/servers/{server}/refresh-settings", "", token, nil, nil, on(server)...)
	c.call(a, "PUT /api/servers/{server}/refresh-settings", "", token, settings, nil, on(server)...)
	c.call(a, "POST /api/servers/{server}/refresh-libraries", "", token, map[string]any{"include_episodes_and_tracks": false}, nil, on(server)...)

	// Uptime, with a failed check and a lost connection.
	clearUptime(t, s)
	now := time.Now().UTC()
	for i := range 10 {
		seedCheck(t, s, server, now.Add(time.Duration(i-20)*time.Minute), i != 5, 100)
	}
	activityExec(t, s, "INSERT INTO server_socket_events(server_id,at,state) VALUES(?,?,'connected')", server, utcTimestamp(now.Add(-15*time.Minute)))
	for _, span := range apiDetails["GET /api/servers/{server}/uptime"].Query[0].Values {
		c.call(a, "GET /api/servers/{server}/uptime", "?range="+span, token, nil, nil, on(server)...)
	}
	c.call(a, "GET /api/servers/uptime-summary", "", token, nil, nil)

	// A library refresh that found something new.
	f := newCatalogueFixture(t, 1)
	if err := f.s.reader.QueryRow("SELECT server_id FROM media_libraries WHERE id=?", f.library).Scan(&server); err != nil {
		t.Fatal(err)
	}
	activityExec(t, f.s, "UPDATE server_refresh_schedules SET next_run_at=CASE WHEN scope='libraries' THEN '2000-01-01T00:00:00Z' ELSE '2099-01-01T00:00:00Z' END WHERE server_id=?", server)
	if err := f.a.runOneServerRefresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	c.call(f.a, "GET /api/servers/{server}/refresh-runs", "?scope=libraries", f.token, nil, nil, on(server)...)

	// Accounts, sorted in every documented way.
	a, s, token, server = serverAccountsFixture(t)
	activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,'lib','Shows')", server)
	var library int64
	if err := s.reader.QueryRow("SELECT id FROM media_libraries WHERE server_id=? AND external_id='lib'", server).Scan(&library); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO media_items(library_id,server_id,external_id,title,item_type) VALUES(?,?,'show1','A Show','show')", library, server)
	activityExec(t, s, "INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type) VALUES(?,?,'ep4','show1','Plex four','episode')", library, server)
	activityExec(t, s, "UPDATE history_imports SET item_id='ep4',poster_item='show1',poster_path='/library/metadata/show1/thumb' WHERE entry_key='/h/4'")
	activityExec(t, s, "UPDATE service_accounts SET external_avatar_url='https://plex.tv/users/1/avatar'")
	activityExec(t, s, "UPDATE service_accounts SET external_username='only-one' WHERE uuid=(SELECT uuid FROM service_accounts WHERE server_id=? LIMIT 1)", server)
	choices := apiDetails["GET /api/servers/{server}/accounts"].Query
	for _, records := range choices[0].Values {
		w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/accounts?records=%s", server, records), token, nil, nil)
		if w.Code != 200 {
			t.Error("records", records, w.Code)
		}
	}
	documented := map[string]bool{}
	for _, sort := range choices[2].Values {
		documented[sort] = true
		c.call(a, "GET /api/servers/{server}/accounts", "?sort="+sort, token, nil, nil, on(server)...)
	}
	for sort := range serverAccountSorts {
		if !documented[sort] {
			t.Error("sort without documentation:", sort)
		}
	}
	c.call(a, "GET /api/servers/{server}/accounts/lookup", "?username="+url.QueryEscape("only-one"), token, nil, nil, on(server)...)

	// Statistics: Plex reports two kinds and Tofa the third.
	a, _, token, server, readings := newPlexStatisticsRuntime(t)
	readings.bandwidth = `<MediaContainer><Account id="1" name="owner"/><Device id="7" name="TV"/><StatisticsBandwidth accountID="1" deviceID="7" timespan="6" at="1700000000" lan="1" bytes="120000"/></MediaContainer>`
	readings.resources = `<MediaContainer><StatisticsResources timespan="6" at="1700000000" hostCpuUtilization="12.5" processCpuUtilization="3.25" hostMemoryUtilization="41" processMemoryUtilization="2.5"/></MediaContainer>`
	c.call(a, "GET /api/servers/{server}/statistics/resources", "", token, nil, nil, on(server)...)
	for _, span := range apiDetails["GET /api/servers/{server}/statistics/bandwidth"].Query[0].Values {
		c.call(a, "GET /api/servers/{server}/statistics/bandwidth", "?timespan="+span, token, nil, nil, on(server)...)
	}
	machine := tofaMetricsFixture(t, false)
	a, _ = testApp(t)
	a.ProviderHTTP = machine.Client()
	token, _ = bootstrapOwner(t, a)
	server = createManagedServer(t, a, token, "tofa", machine.URL)
	for _, span := range apiDetails["GET /api/servers/{server}/statistics/host"].Query[0].Values {
		c.call(a, "GET /api/servers/{server}/statistics/host", "?range="+span, token, nil, nil, on(server)...)
	}

	// Proving a Plex account.
	a, s = testApp(t)
	token, _ = bootstrapOwner(t, a)
	a.ProviderHTTP = newPlexAuthFixture(t, "").client
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='plex'")
	plexShareServer(t, s, "Plex", "2")
	started, w := c.call(a, "POST /api/plex/authorizations", "", token, empty, nil)
	proof, cookie := started["id"].(string), w.Result().Cookies()[0]
	c.call(a, "POST /api/plex/authorizations/{authorization}/poll", "", token, empty, cookie, "{authorization}", proof)
	c.call(a, "POST /api/plex/authorizations/{authorization}/confirm", "", token, map[string]any{"expected_account_id": "2"}, cookie, "{authorization}", proof)

	// Auto Languages, with one choice carried over.
	a, _, token, server, languages := autoLanguageSetup(t, nil)
	languages.set(alUserToken, 101, [2]int{1012, 1013}, 0)
	if err := a.handleAutoLanguageEvent(t.Context(), autoLanguageEvent{Server: server, Session: "7", State: "playing", Item: "101"}); err != nil {
		t.Fatal(err)
	}
	c.call(a, "GET /api/settings/auto-languages", "", token, nil, nil)
	c.call(a, "GET /api/servers/{server}/auto-languages", "", token, nil, nil, on(server)...)
	c.call(a, "POST /api/servers/{server}/auto-languages/run", "", token, empty, nil, on(server)...)
	c.call(a, "PUT /api/servers/{server}/auto-languages", "", token, map[string]any{"revision": 1, "enabled": true, "update_level": "season", "update_strategy": "all", "on_play": true, "on_new_episodes": false,
		"nightly": true, "nightly_time": "03:15", "skip_label": ""}, nil, on(server)...)

	c.all(apiServerDetails)
}

func TestAPILibraryExamplesMatchRealAnswers(t *testing.T) {
	c := newAPIExampleChecks(t)
	at := func(library, item, episode int64) []string {
		return []string{"{library}", fmt.Sprint(library), "{item}", fmt.Sprint(item), "{episode}", fmt.Sprint(episode)}
	}
	find := func(s *Store, query string, args ...any) (id int64) {
		t.Helper()
		if err := s.reader.QueryRow(query, args...).Scan(&id); err != nil {
			t.Fatal(query, err)
		}
		return id
	}
	const file = `{"container":"MKV","bitrate_kbps":9000,"video_codec":"HEVC","video_resolution":"1080p","video_frame_rate":"24p","audio_codec":"EAC3","audio_channels":6,"size_bytes":8000}`
	complete := func(s *Store) {
		activityExec(t, s, "UPDATE media_items SET year=2026,rating=7.5,duration=1000,summary='About',thumb_path='tag',added_at='2026-01-01T00:00:00Z',last_synced='2026-01-01T00:00:00Z',season_number=1,episode_number=id,media_info=?", file)
	}

	// Shows: read, listed, opened and cleared.
	f := newCatalogueFixture(t, 3)
	f.upstream.mu.Lock()
	f.upstream.items = append(f.upstream.items, map[string]any{"Id": "show1", "Name": "The Show", "Type": "Series"})
	f.upstream.episodes = map[string][]map[string]any{"show1": fixtureEpisodes("show1", 3, "e")}
	f.upstream.mu.Unlock()
	library := f.library
	c.call(f.a, "GET /api/libraries", "?library_type=&search=", f.token, nil, nil)
	c.call(f.a, "GET /api/libraries/{library}", "", f.token, nil, nil, at(library, 0, 0)...)
	c.call(f.a, "GET /api/libraries/{library}/sync-status", "", f.token, nil, nil, at(library, 0, 0)...)
	c.call(f.a, "POST /api/libraries/{library}/sync", "?sync_episodes=true", f.token, map[string]any{"expected_catalogue_revision": 1}, nil, at(library, 0, 0)...)
	waitFor(t, func() bool {
		f.a.catalogueMu.Lock()
		defer f.a.catalogueMu.Unlock()
		return f.a.catalogueRuns[library] == nil
	})
	show := find(f.s, "SELECT id FROM media_items WHERE external_id='show1'")
	c.call(f.a, "POST /api/libraries/{library}/media/{item}/episodes/sync", "", f.token, nil, nil, at(library, show, 0)...)
	complete(f.s)
	episode := find(f.s, "SELECT min(id) FROM media_items WHERE parent_id='show1'")
	server := find(f.s, "SELECT server_id FROM media_libraries WHERE id=?", library)
	activityExec(t, f.s, "INSERT INTO identities(uuid,kind) VALUES('svc-viewer','service')")
	now := time.Now().UTC()
	activityExec(t, f.s, "INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,created_at,updated_at) VALUES('svc-viewer',?,'viewer-id','viewer',?,?)", server, utcTimestamp(now), utcTimestamp(now))
	activityExec(t, f.s, `INSERT INTO media_activity_history(server_id,external_session_id,service_uuid,item_id,media_type,title,first_seen_at,last_seen_at,ended_at,end_reason,paused,parent_item_id,parent_title)
	 SELECT server_id,'one','svc-viewer',external_id,'Episode',title,?,?,?,'not_observed',0,'show1','The Show' FROM media_items WHERE id=?`, utcTimestamp(now.Add(-time.Hour)), utcTimestamp(now.Add(-time.Minute)), utcTimestamp(now.Add(-time.Minute)), episode)
	c.call(f.a, "GET /api/libraries/{library}/stats", "?days=7&tz=Europe/Paris", f.token, nil, nil, at(library, 0, 0)...)
	for _, route := range []string{"GET /api/libraries/{library}/activity", "GET /api/libraries/{library}/media/{item}/activity", "GET /api/libraries/{library}/media/{item}/episodes/{episode}/activity",
		"GET /api/libraries/{library}/media/{item}", "GET /api/libraries/{library}/media/{item}/episodes/{episode}"} {
		c.call(f.a, route, "", f.token, nil, nil, at(library, show, episode)...)
	}
	for _, list := range []struct {
		route, filter string
		filters       int
	}{{"GET /api/libraries/{library}/media", "sort_by", 3}, {"GET /api/libraries/{library}/media-info", "sort", 3}, {"GET /api/libraries/{library}/media/{item}/episodes", "sort_by", 3}} {
		for _, value := range apiDetails[list.route].Query[list.filters].Values {
			search := "&search="
			if strings.HasSuffix(list.route, "media-info") {
				search = "&search=The+Show" // episodes only: films have no show
			}
			c.call(f.a, list.route, "?"+list.filter+"="+value+search, f.token, nil, nil, at(library, show, 0)...)
		}
	}
	c.call(f.a, "POST /api/libraries/{library}/media/{item}/episodes/purge", "", f.token, nil, nil, at(library, show, 0)...)
	c.call(f.a, "POST /api/libraries/{library}/refresh", "", f.token, map[string]any{"include_episodes_and_tracks": false}, nil, at(library, 0, 0)...)
	c.call(f.a, "POST /api/libraries/{library}/purge", "", f.token, nil, nil, at(library, 0, 0)...)

	plex, _ := newPlexCatalogueRuntime(t, nil)
	if w := apiRequest(plex.a, "POST", plex.path("/sync"), plex.token, nil, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	c.call(plex.a, "GET /api/libraries/{library}/collections", "", plex.token, nil, nil, at(plex.library, 0, 0)...)

	// Albums and comics use the same lists as shows.
	for _, kind := range []struct{ parent, child, noun string }{{"album", "track", "tracks"}, {"series", "book", "books"}} {
		g := newCatalogueFixture(t, 0)
		of := find(g.s, "SELECT server_id FROM media_libraries WHERE id=?", g.library)
		if kind.noun == "books" {
			activityExec(t, g.s, "UPDATE media_servers SET service_type='komga' WHERE id=?", of)
			activityExec(t, g.s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='komga'")
		}
		activityExec(t, g.s, "INSERT INTO media_items(library_id,server_id,external_id,title,item_type) VALUES(?,?,'p','Parent',?)", g.library, of, kind.parent)
		activityExec(t, g.s, "INSERT INTO media_items(library_id,server_id,external_id,parent_id,title,item_type) VALUES(?,?,'c','p','Child',?)", g.library, of, kind.child)
		complete(g.s)
		parent := find(g.s, "SELECT id FROM media_items WHERE external_id='p'")
		base := "/api/libraries/{library}/media/{item}/" + kind.noun
		c.call(g.a, "GET "+base, "", g.token, nil, nil, at(g.library, parent, 0)...)
		c.call(g.a, "POST "+base+"/purge", "", g.token, nil, nil, at(g.library, parent, 0)...)
		c.checked["POST "+base+"/sync"] = true // answers from the episodes' own handler, compared above
	}
	c.all(apiLibraryDetails)
}
