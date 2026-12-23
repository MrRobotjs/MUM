package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// saveSearch saves Keep searching settings over the current revision.
func saveSearch(t *testing.T, a *App, token string, id int64, extra map[string]any) {
	t.Helper()
	revision := int64(fetchKeepSearchingView(t, a, token, id)["revision"].(float64))
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(revision, extra), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// scheduledRun runs the app as its schedule would, not as Run now.
func scheduledRun(t *testing.T, a *App, s *Store, id int64) {
	t.Helper()
	activityExec(t, s, "UPDATE keep_searching_settings SET next_run_at=? WHERE app_id=?", utcTimestamp(time.Now().Add(-time.Minute)), id)
	if ran, err := a.runDueKeepSearching(t.Context()); !ran || err != nil {
		t.Fatal("no run", ran, err)
	}
}

func lastRun(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	return fetchKeepSearchingView(t, a, token, id)["runs"].([]any)[0].(map[string]any)
}

func searchedMovies(commands []map[string]any) []int {
	ids := []int{}
	for _, c := range commands {
		for _, id := range c["movieIds"].([]any) {
			ids = append(ids, int(id.(float64)))
		}
	}
	return ids
}

func TestKeepSearchingRejectsABadSearchWindow(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"allowed_time_window": "22:00"}), nil)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "HH:MM-HH:MM") {
		t.Fatal(w.Code, w.Body.String())
	}
	long := strings.Repeat("01:00-02:00,", 16) + "01:00-02:00"
	if w := apiRequest(a, "PUT", "/api/arr-apps/"+itoa(id)+"/keep-searching", token, searchSettings(0, map[string]any{"allowed_time_window": long}), nil); w.Code != 400 || !strings.Contains(w.Body.String(), "200 characters") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestKeepSearchingWaitsOutsideTheSearchWindow(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	radarr.missing = []map[string]any{movie(5, "Wanted", nil)}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	now := time.Now()
	later := func(h int) string { return now.Add(time.Duration(h) * time.Hour).Format("15:04") }
	saveSearch(t, a, token, id, map[string]any{"allowed_time_window": later(2) + "-" + later(3)})
	runNow(t, a, token, id)
	if run := lastRun(t, a, token, id); run["code"] != "outside_window" || !strings.Contains(run["message"].(string), "outside allowed search window") || len(radarr.sent()) != 0 {
		t.Fatal(run, radarr.sent())
	}
	// A window holding the current time lets the run go ahead.
	saveSearch(t, a, token, id, map[string]any{"allowed_time_window": later(-1) + "-" + later(1)})
	runNow(t, a, token, id)
	if len(radarr.sent()) != 1 {
		t.Fatal(lastRun(t, a, token, id))
	}
}

func TestKeepSearchingSkipsWhatIsAlreadyDownloading(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	radarr.missing = []map[string]any{movie(5, "Downloading", nil), movie(6, "Wanted", nil)}
	radarr.queued = []map[string]any{{"id": 1, "movieId": 5, "title": "Downloading.2020", "status": "downloading"}}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, map[string]any{"batch_size": 5})
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent()); !slices.Equal(got, []int{6}) {
		t.Fatal("queued movie searched", got)
	}
	// No cooldown is kept for it, so it is searched once it leaves the queue.
	var remembered int
	if err := s.reader.QueryRow("SELECT count(*) FROM keep_searching_state WHERE app_id=? AND remote_key='m5'", id).Scan(&remembered); err != nil || remembered != 0 {
		t.Fatal(remembered, err)
	}
	radarr.queued = nil
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent()); !slices.Equal(got, []int{6, 5}) {
		t.Fatal(got)
	}

	// An unreadable queue lets the run go ahead, even with a queue limit.
	radarr.missing = append(radarr.missing, movie(7, "Another", nil))
	radarr.failQueue = true
	saveSearch(t, a, token, id, map[string]any{"batch_size": 5, "queue_limit": 3})
	runNow(t, a, token, id)
	if run := lastRun(t, a, token, id); run["code"] != "searched" || !strings.Contains(run["message"].(string), "download queue check (fetch failed)") || !slices.Contains(searchedMovies(radarr.sent()), 7) {
		t.Fatal(run)
	}
}

func TestKeepSearchingSkipsASeasonOnlyWhenAllOfItIsQueued(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	sonarr := newWantedFixture(t, "Sonarr")
	sonarr.missing = []map[string]any{episode(11, 1, 1, 1, nil), episode(12, 1, 1, 2, nil), episode(21, 2, 1, 1, nil)}
	sonarr.queued = []map[string]any{{"id": 1, "seriesId": 1, "episodeId": 11, "seasonNumber": 1}, {"id": 2, "seriesId": 2, "episodeId": 21, "seasonNumber": 1}}
	id := addKeepSearchingApp(t, a, token, sonarr, "sonarr")
	saveSearch(t, a, token, id, map[string]any{"batch_size": 5})
	runNow(t, a, token, id)
	sent := sonarr.sent()
	if len(sent) != 1 || sent[0]["seriesId"] != float64(1) {
		t.Fatal("show 1 still misses episode 2; show 2's season is all queued", sent)
	}
}

func TestKeepSearchingHotRetryRepeatsNewReleasesSooner(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	fresh := time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)
	radarr.missing = []map[string]any{movie(5, "Fresh", map[string]any{"digitalRelease": fresh}), movie(6, "Old", nil)}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, map[string]any{"batch_size": 5, "cooldown_days": 14, "missing_hot_retry_window_hrs": 24, "missing_hot_retry_interval_hrs": 1})
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent()); len(got) != 2 {
		t.Fatal(got)
	}
	// Within the interval a scheduled run leaves it; Run now does not.
	scheduledRun(t, a, s, id)
	if n := len(radarr.sent()); n != 2 {
		t.Fatal("interval not held", n)
	}
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent())[2:]; !slices.Equal(got, []int{5}) {
		t.Fatal("run now retries the fresh release only", got)
	}
	// Once the interval has passed a scheduled run retries it; the old
	// release keeps its 14-day cooldown.
	activityExec(t, s, "UPDATE keep_searching_state SET searched_at=? WHERE app_id=?", utcTimestamp(time.Now().Add(-90*time.Minute)), id)
	scheduledRun(t, a, s, id)
	if got := searchedMovies(radarr.sent())[3:]; !slices.Equal(got, []int{5}) {
		t.Fatal(got)
	}
	// Without a window the cooldown applies to new releases too.
	saveSearch(t, a, token, id, map[string]any{"batch_size": 5, "cooldown_days": 14, "missing_hot_retry_window_hrs": 0})
	runNow(t, a, token, id)
	if n := len(radarr.sent()); n != 4 {
		t.Fatal("cooldown", n)
	}
}

func TestKeepSearchingChronologicalOrderWorksThroughPages(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	for i := range 120 {
		radarr.missing = append(radarr.missing, movie(int64(i+1), fmt.Sprint("Movie ", i+1), nil))
	}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, map[string]any{"batch_size": 2, "search_order": "chronological"})
	runNow(t, a, token, id)
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent()); !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Fatal("oldest first", got)
	}
	if !strings.Contains(radarr.reads[0], "sortDirection=ascending") || !strings.Contains(radarr.reads[0], "sortKey=") {
		t.Fatal(radarr.reads[0])
	}
	// A page that has nothing left moves the offset on.
	activityExec(t, s, "WITH RECURSIVE n(v) AS (SELECT 5 UNION ALL SELECT v+1 FROM n WHERE v<50) INSERT INTO keep_searching_state(app_id,list,remote_key,searched_at) SELECT ?, 'missing', 'm'||v, ? FROM n", id, utcTimestamp(time.Now()))
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent())[4:]; !slices.Equal(got, []int{51, 52}) {
		t.Fatal(got)
	}
	var offset int
	if err := s.reader.QueryRow("SELECT missing_page_offset FROM keep_searching_settings WHERE app_id=?", id).Scan(&offset); err != nil || offset != 2 {
		t.Fatal(offset, err)
	}
	// Past the last page it starts again from the first.
	activityExec(t, s, "UPDATE keep_searching_settings SET missing_page_offset=9 WHERE app_id=?", id)
	activityExec(t, s, "DELETE FROM keep_searching_state WHERE app_id=?", id)
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent())[6:]; !slices.Equal(got, []int{1, 2}) {
		t.Fatal(got)
	}
	// A run that finds nothing on the pages it reads carries on after them.
	for i := 121; i <= 200; i++ {
		radarr.missing = append(radarr.missing, movie(int64(i), fmt.Sprint("Movie ", i), nil))
	}
	activityExec(t, s, "WITH RECURSIVE n(v) AS (SELECT 1 UNION ALL SELECT v+1 FROM n WHERE v<150) INSERT OR IGNORE INTO keep_searching_state(app_id,list,remote_key,searched_at) SELECT ?, 'missing', 'm'||v, ? FROM n", id, utcTimestamp(time.Now()))
	activityExec(t, s, "UPDATE keep_searching_settings SET missing_page_offset=1 WHERE app_id=?", id)
	runNow(t, a, token, id)
	if err := s.reader.QueryRow("SELECT missing_page_offset FROM keep_searching_settings WHERE app_id=?", id).Scan(&offset); err != nil || offset != 4 {
		t.Fatal("after three empty pages", offset, err)
	}
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent())[8:]; !slices.Equal(got, []int{151, 152}) {
		t.Fatal("fourth page", got)
	}
}

func TestKeepSearchingUpgradesRadarrMoviesThatMeetTheCutoff(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	good := func(id int64, title string, extra map[string]any) map[string]any {
		base := map[string]any{"hasFile": true, "movieFile": map[string]any{"qualityCutoffNotMet": false}}
		maps.Copy(base, extra)
		return movie(id, title, base)
	}
	radarr.library = []map[string]any{
		good(1, "Upgrade A", nil),
		good(2, "Below cutoff", map[string]any{"movieFile": map[string]any{"qualityCutoffNotMet": true}}),
		good(3, "Unmonitored", map[string]any{"monitored": false}),
		good(4, "No file", map[string]any{"hasFile": false, "movieFile": nil}),
		good(5, "Upgrade tag excluded", map[string]any{"tags": []int64{7}}),
		good(6, "Upgrade B", nil),
	}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, map[string]any{"missing_enabled": false, "upgrade_enabled": true, "upgrade_batch_size": 9, "upgrade_hourly_cap": 0,
		"search_order": "chronological", "tag_filter_upgrade_exclude": []int64{7}})
	runNow(t, a, token, id)
	if got := searchedMovies(radarr.sent()); !slices.Equal(got, []int{1, 6}) {
		t.Fatal("only monitored movies with a file that meet the cutoff", got)
	}
	run := lastRun(t, a, token, id)
	if titles := run["titles"].([]any); len(titles) != 2 || titles[0] != "Upgrade A (upgrade)" || run["upgrades_searched"] != float64(2) {
		t.Fatal(run)
	}
	var sends int
	if err := s.reader.QueryRow("SELECT count(*) FROM keep_searching_sends WHERE app_id=? AND pass='upgrade'", id).Scan(&sends); err != nil || sends != 2 {
		t.Fatal(sends, err)
	}
	// The cap is held to five an hour whatever is saved.
	for i := range int64(10) {
		radarr.library = append(radarr.library, good(10+i, "More", nil))
	}
	activityExec(t, s, "DELETE FROM keep_searching_sends WHERE app_id=?", id)
	saveSearch(t, a, token, id, map[string]any{"missing_enabled": false, "upgrade_enabled": true, "upgrade_batch_size": 50, "upgrade_hourly_cap": 0})
	activityExec(t, s, "UPDATE keep_searching_settings SET upgrade_hourly_cap=5 WHERE app_id=?", id)
	runNow(t, a, token, id)
	if n := len(radarr.sent()) - 2; n != 5 {
		t.Fatal("batch held to five", n)
	}
	runNow(t, a, token, id)
	if run := lastRun(t, a, token, id); run["code"] != "cap_reached" || run["message"] != "upgrade hourly limit reached (5/hr)" {
		t.Fatal(run)
	}
}

func TestKeepSearchingUpgradesSonarrInSeriesWindows(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	sonarr := newWantedFixture(t, "Sonarr")
	sonarr.episodes = map[int64][]map[string]any{}
	for series := int64(1); series <= 4; series++ {
		sonarr.series = append(sonarr.series, map[string]any{"id": series, "title": "Show " + itoa(series), "monitored": series != 4, "tags": []int64{}})
		sonarr.episodes[series] = []map[string]any{
			{"id": series*10 + 1, "seriesId": series, "seasonNumber": 1, "episodeNumber": 1, "monitored": true, "hasFile": true, "episodeFile": map[string]any{"qualityCutoffNotMet": false}},
			{"id": series*10 + 2, "seriesId": series, "seasonNumber": 1, "episodeNumber": 2, "monitored": true, "hasFile": false},
		}
	}
	id := addKeepSearchingApp(t, a, token, sonarr, "sonarr")
	saveSearch(t, a, token, id, map[string]any{"missing_enabled": false, "upgrade_enabled": true, "upgrade_batch_size": 5, "upgrade_hourly_cap": 0, "upgrade_series_window_size": 2})
	runNow(t, a, token, id)
	reads := strings.Join(sonarr.reads, " ")
	if !strings.Contains(reads, "seriesId=1") || !strings.Contains(reads, "seriesId=2") || strings.Contains(reads, "seriesId=3") {
		t.Fatal("first window", reads)
	}
	sent := sonarr.sent()
	if len(sent) != 2 || sent[0]["name"] != "EpisodeSearch" {
		t.Fatal(sent)
	}
	var offset int
	if err := s.reader.QueryRow("SELECT upgrade_series_offset FROM keep_searching_settings WHERE app_id=?", id).Scan(&offset); err != nil || offset != 2 {
		t.Fatal(offset, err)
	}
	// The next window takes show 3 and wraps to show 1; show 4 isn't monitored.
	sonarr.reads = nil
	runNow(t, a, token, id)
	reads = strings.Join(sonarr.reads, " ")
	if !strings.Contains(reads, "seriesId=3") || !strings.Contains(reads, "seriesId=1") || strings.Contains(reads, "seriesId=4") {
		t.Fatal("second window", reads)
	}
	if sent = sonarr.sent()[2:]; len(sent) != 1 || sent[0]["episodeIds"].([]any)[0] != float64(31) {
		t.Fatal("show 1 is in its cooldown", sent)
	}
}

func TestKeepSearchingHourlyLimitWordingPerPass(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	radarr := newWantedFixture(t, "Radarr")
	radarr.missing = []map[string]any{movie(5, "A", nil), movie(6, "B", nil)}
	radarr.cutoff = []map[string]any{movie(7, "C", nil), movie(8, "D", nil)}
	id := addKeepSearchingApp(t, a, token, radarr, "radarr")
	saveSearch(t, a, token, id, map[string]any{"batch_size": 1, "hourly_cap": 1, "cutoff_enabled": true, "cutoff_hourly_cap": 1, "cooldown_days": 0, "cutoff_cooldown_days": 0})
	runNow(t, a, token, id)
	runNow(t, a, token, id)
	if run := lastRun(t, a, token, id); run["code"] != "cap_reached" || run["message"] != "hourly limit reached (1/hr); cutoff hourly limit reached (1/hr)" {
		t.Fatal(run)
	}
}

func TestKeepSearchingViewCountsTheLastHourPerPass(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	id := addKeepSearchingApp(t, a, token, newWantedFixture(t, "Radarr"), "radarr")
	now := time.Now()
	for _, send := range []struct {
		pass string
		ago  time.Duration
	}{{"missing", time.Minute}, {"missing", 30 * time.Minute}, {"missing", 2 * time.Hour}, {"cutoff", 10 * time.Minute}} {
		activityExec(t, s, "INSERT INTO keep_searching_sends(app_id,pass,sent_at) VALUES(?,?,?)", id, send.pass, utcTimestamp(now.Add(-send.ago)))
	}
	view := fetchKeepSearchingView(t, a, token, id)
	hour, ok := view["searches_1h"].(map[string]any)
	if !ok || hour["missing"] != float64(2) || hour["cutoff"] != float64(1) || hour["upgrade"] != float64(0) || view["searches_24h"] != float64(4) {
		t.Fatal(view["searches_1h"], view["searches_24h"])
	}
}
