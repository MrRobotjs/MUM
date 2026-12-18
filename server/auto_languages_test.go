package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"app/server/providers/plex"
	"app/server/providers/provider"
)

// autoLanguageFixture is a Plex server with one show of three episodes, its
// owner and shared account 42. Each account has its own track choices.
type autoLanguageFixture struct {
	mu       sync.Mutex
	choice   map[string]map[int][2]int // token → episode → audio, subtitle
	views    map[string]map[int]int64  // token → episode → last viewed
	label    string
	added    int64
	writes   []string
	requests []string
	client   *http.Client
}

const (
	alOwnerToken = "fixture-secret"
	alUserToken  = "user-42-token"
)

// Episode n (101–103) has part n*10, English audio n*10+1, Japanese audio
// n*10+2, English subtitles n*10+3 and forced English subtitles n*10+4.
func newAutoLanguageFixture(t *testing.T) *autoLanguageFixture {
	f := &autoLanguageFixture{choice: map[string]map[int][2]int{alOwnerToken: {}, alUserToken: {}}, views: map[string]map[int]int64{alOwnerToken: {}, alUserToken: {}}}
	for _, token := range []string{alOwnerToken, alUserToken} {
		for n := 101; n <= 103; n++ {
			f.choice[token][n] = [2]int{n*10 + 1, 0}
		}
	}
	f.client = &http.Client{Transport: providerTransport(func(r *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		token := r.Header.Get("X-Plex-Token")
		if token != alOwnerToken && token != alUserToken {
			t.Error("request with an unknown token", r.URL.Path)
		}
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		body, status := f.answer(r, token)
		if status == 0 {
			t.Error("unexpected Plex request", r.Method, r.URL)
			return nil, errors.New("unexpected fixture request")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/xml"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	return f
}

func (f *autoLanguageFixture) episodeXML(token string, n int, streams bool) string {
	views := f.views[token][n]
	count := 0
	if views > 0 {
		count = 1
	}
	added := int64(1_600_000_000)
	if n == 103 && f.added != 0 {
		added = f.added
	}
	head := fmt.Sprintf(`<Video ratingKey="%d" type="episode" title="Episode %d" grandparentRatingKey="10" grandparentTitle="Fixture Show" parentRatingKey="20" parentIndex="1" index="%d" viewCount="%d" lastViewedAt="%d" addedAt="%d">`, n, n-100, n-100, count, views, added)
	if !streams {
		return head + `</Video>`
	}
	c := f.choice[token][n]
	sel := func(id int) string {
		if c[0] == id || c[1] == id {
			return ` selected="1"`
		}
		return ""
	}
	b := n * 10
	return head + fmt.Sprintf(`<Media><Part id="%d">`+
		`<Stream id="%d" streamType="2" languageCode="eng" codec="aac" channels="2" displayTitle="English (AAC Stereo)"%s/>`+
		`<Stream id="%d" streamType="2" languageCode="jpn" codec="aac" channels="2" displayTitle="Japanese (AAC Stereo)"%s/>`+
		`<Stream id="%d" streamType="3" languageCode="eng" codec="srt" displayTitle="English (SRT)"%s/>`+
		`<Stream id="%d" streamType="3" languageCode="eng" codec="srt" forced="1" displayTitle="English Forced (SRT)"%s/>`+
		`</Part></Media></Video>`, b, b+1, sel(b+1), b+2, sel(b+2), b+3, sel(b+3), b+4, sel(b+4))
}

func (f *autoLanguageFixture) answer(r *http.Request, token string) (string, int) {
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && r.URL.String() == "http://fixture.invalid/":
		return `<MediaContainer machineIdentifier="machine-A"/>`, 200
	case r.Method == http.MethodGet && r.URL.String() == "https://plex.tv/api/servers/machine-A/shared_servers":
		return `<MediaContainer size="1"><SharedServer id="700" userID="42" accessToken="` + alUserToken + `"/></MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/accounts":
		return `<MediaContainer><Account id="1" name="Owner"/><Account id="42" name="Reader"/></MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/status/sessions":
		return `<MediaContainer><Video sessionKey="7" ratingKey="101" type="episode"><User id="42" title="Reader"/></Video></MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/status/sessions/history/all":
		return `<MediaContainer><Video ratingKey="101" type="episode" accountID="42"/></MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/library/sections":
		return `<MediaContainer><Directory key="2" type="show" title="Shows"/></MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/library/sections/2/all":
		if f.added == 0 {
			return `<MediaContainer/>`, 200
		}
		return `<MediaContainer>` + f.episodeXML(token, 103, false) + `</MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/library/metadata/10":
		label := ""
		if f.label != "" {
			label = `<Label tag="` + f.label + `"/>`
		}
		return `<MediaContainer><Directory ratingKey="10" type="show">` + label + `</Directory></MediaContainer>`, 200
	case r.Method == http.MethodGet && path == "/library/metadata/10/allLeaves":
		return `<MediaContainer>` + f.episodeXML(token, 101, false) + f.episodeXML(token, 102, false) + f.episodeXML(token, 103, false) + `</MediaContainer>`, 200
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/library/metadata/"):
		n, err := strconv.Atoi(strings.TrimPrefix(path, "/library/metadata/"))
		if err != nil || n < 101 || n > 103 {
			return "", 0
		}
		return `<MediaContainer>` + f.episodeXML(token, n, true) + `</MediaContainer>`, 200
	case r.Method == http.MethodPut && strings.HasPrefix(path, "/library/parts/"):
		part, err := strconv.Atoi(strings.TrimPrefix(path, "/library/parts/"))
		if err != nil || r.URL.Query().Get("allParts") != "1" {
			return "", 0
		}
		n := part / 10
		c := f.choice[token][n]
		if v := r.URL.Query().Get("audioStreamID"); v != "" {
			c[0], _ = strconv.Atoi(v)
		}
		if v := r.URL.Query().Get("subtitleStreamID"); v != "" {
			c[1], _ = strconv.Atoi(v)
		}
		f.choice[token][n] = c
		f.writes = append(f.writes, fmt.Sprintf("%s:%d", map[string]string{alOwnerToken: "owner", alUserToken: "42"}[token], n))
		return ``, 200
	}
	return "", 0
}

func (f *autoLanguageFixture) chosen(token string, n int) [2]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.choice[token][n]
}

func (f *autoLanguageFixture) set(token string, n int, c [2]int, viewed int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.choice[token][n] = c
	f.views[token][n] = viewed
}

func (f *autoLanguageFixture) writeLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.writes...)
}

// autoLanguageSetup is an owner and a Plex server at the fixture with Auto
// Languages saved by the API.
func autoLanguageSetup(t *testing.T, settings map[string]any) (*App, *Store, string, int64, *autoLanguageFixture) {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	f := newAutoLanguageFixture(t)
	a.ProviderHTTP = f.client
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Plex','plex','http://fixture.invalid','fixture-secret')`)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='plex'")
	body := map[string]any{"revision": 0, "enabled": true, "update_level": "show", "update_strategy": "next", "on_play": true, "on_new_episodes": true, "nightly": true, "nightly_time": "02:00", "skip_label": "AL_IGNORE"}
	maps.Copy(body, settings)
	if w := apiRequest(a, "PUT", fmt.Sprintf("/api/servers/%d/auto-languages", server), token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := a.loadAutoLanguages(context.Background()); err != nil {
		t.Fatal(err)
	}
	return a, s, token, server, f
}

func alStream(id string, kind int, lang, codec string, forced, selected bool) plex.Stream {
	return plex.Stream{ID: id, Kind: kind, Language: lang, Codec: codec, Forced: forced, Selected: selected, Channels: 2}
}

func TestChooseTracksFollowsTheReferenceChoice(t *testing.T) {
	reference := plex.Part{ID: "1", Streams: []plex.Stream{
		alStream("11", plex.StreamAudio, "jpn", "aac", false, true),
		alStream("12", plex.StreamSubtitle, "eng", "srt", false, true),
	}}
	target := plex.Part{ID: "2", Streams: []plex.Stream{
		alStream("21", plex.StreamAudio, "eng", "aac", false, true),
		alStream("22", plex.StreamAudio, "jpn", "ac3", false, false),
		alStream("23", plex.StreamAudio, "jpn", "aac", false, false),
		alStream("24", plex.StreamSubtitle, "eng", "srt", true, false),
		alStream("25", plex.StreamSubtitle, "eng", "srt", false, false),
	}}
	change, ok := chooseTracks(reference, target)
	if !ok || change.Part != "2" || change.Audio == nil || *change.Audio != "23" || change.Subtitle == nil || *change.Subtitle != "25" {
		t.Fatalf("same language with the same codec, unforced subtitles: %+v", change)
	}
	// A part that already matches is left alone.
	target.Streams[0].Selected, target.Streams[2].Selected, target.Streams[4].Selected = false, true, true
	if change, ok := chooseTracks(reference, target); ok {
		t.Fatalf("a matching part changed: %+v", change)
	}
	// With no subtitle chosen, only forced subtitles in the audio's language
	// are picked, and other subtitles are turned off.
	reference.Streams = reference.Streams[:1]
	reference.Streams[0].Language = "eng"
	change, _ = chooseTracks(reference, target)
	if change.Audio == nil || *change.Audio != "21" || change.Subtitle == nil || *change.Subtitle != "24" {
		t.Fatalf("forced subtitles for the audio's language: %+v", change)
	}
	target.Streams = slicesWithout(target.Streams, "24")
	change, _ = chooseTracks(reference, target)
	if change.Subtitle == nil || *change.Subtitle != "" {
		t.Fatalf("subtitles were not turned off: %+v", change)
	}
	// A reference with no audio choice changes nothing.
	if _, ok := chooseTracks(plex.Part{ID: "1"}, target); ok {
		t.Fatal("no reference audio still changed tracks")
	}
}

func slicesWithout(streams []plex.Stream, id string) []plex.Stream {
	kept := []plex.Stream{}
	for _, s := range streams {
		if s.ID != id {
			kept = append(kept, s)
		}
	}
	return kept
}

func TestNextNightlyIsTheNextLocalTime(t *testing.T) {
	now := time.Date(2026, 3, 4, 1, 0, 0, 0, time.Local)
	if got := nextNightly(now, "02:00").In(time.Local); got.Day() != 4 || got.Hour() != 2 {
		t.Fatal("later today", got)
	}
	if got := nextNightly(now, "00:30").In(time.Local); got.Day() != 5 || got.Hour() != 0 || got.Minute() != 30 {
		t.Fatal("tomorrow", got)
	}
}

func TestAutoLanguagesSettings(t *testing.T) {
	a, s, token, server, _ := autoLanguageSetup(t, map[string]any{"enabled": false})
	path := fmt.Sprintf("/api/servers/%d/auto-languages", server)
	w := apiRequest(a, "GET", path, token, nil, nil)
	data := responseData(t, w)
	if w.Code != 200 || data["revision"] != float64(1) || data["enabled"] != false || data["update_level"] != "show" || data["next_run_at"] != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	body := map[string]any{"revision": 1, "enabled": true, "update_level": "season", "update_strategy": "all", "on_play": true, "on_new_episodes": false, "nightly": true, "nightly_time": "25:00", "skip_label": "Skip"}
	if w := apiRequest(a, "PUT", path, token, body, nil); w.Code != 400 {
		t.Fatal("an invalid time was saved", w.Code)
	}
	body["nightly_time"] = "03:15"
	body["update_level"] = "episode"
	if w := apiRequest(a, "PUT", path, token, body, nil); w.Code != 400 {
		t.Fatal("an invalid level was saved", w.Code)
	}
	body["update_level"] = "season"
	if w := apiRequest(a, "PUT", path, token, body, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "PUT", path, token, body, nil); w.Code != 409 {
		t.Fatal("a stale revision was saved", w.Code)
	}
	data = responseData(t, apiRequest(a, "GET", path, token, nil, nil))
	if data["update_level"] != "season" || data["update_strategy"] != "all" || data["on_new_episodes"] != false || data["nightly_time"] != "03:15" || data["next_run_at"] == nil {
		t.Fatal(data)
	}
	list := responseData(t, apiRequest(a, "GET", "/api/settings/auto-languages", token, nil, nil))
	if servers, _ := list["servers"].([]any); len(servers) != 1 {
		t.Fatal(list)
	}
	if w := apiRequest(a, "POST", path+"/run", token, map[string]any{}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if countRows(t, s, "SELECT count(*) FROM plex_auto_languages WHERE server_id=? AND julianday(next_run_at)<=julianday('now','+1 second')", server) != 1 {
		t.Fatal("Run now did not make the check due")
	}
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url,api_key) VALUES('Jelly','jellyfin','http://jelly.invalid','k')`)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := r.LastInsertId()
	body["revision"] = 0
	if w := apiRequest(a, "PUT", fmt.Sprintf("/api/servers/%d/auto-languages", other), token, body, nil); w.Code != 404 {
		t.Fatal("Auto Languages was saved for a server that is not Plex", w.Code)
	}
	if w := apiRequest(a, "GET", path, "", nil, nil); w.Code != 401 {
		t.Fatal("read without signing in", w.Code)
	}
}

// Playing an episode with a new choice copies it to the next episodes for
// that account only, with that account's token, and records the change.
func TestAutoLanguagesPlayFollowsTheViewersChoice(t *testing.T) {
	a, s, _, server, f := autoLanguageSetup(t, nil)
	f.set(alUserToken, 101, [2]int{1012, 1013}, 0)
	event := autoLanguageEvent{Server: server, Session: "7", State: "playing", Item: "101"}
	if err := a.handleAutoLanguageEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if f.chosen(alUserToken, 102) != [2]int{1022, 1023} || f.chosen(alUserToken, 103) != [2]int{1032, 1033} {
		t.Fatal("the viewer's next episodes did not follow", f.chosen(alUserToken, 102), f.chosen(alUserToken, 103))
	}
	if f.chosen(alOwnerToken, 102) != [2]int{1021, 0} {
		t.Fatal("another account's choice changed")
	}
	if got := f.writeLog(); len(got) != 2 || got[0] != "42:102" || got[1] != "42:103" {
		t.Fatal(got)
	}
	if countRows(t, s, "SELECT count(*) FROM plex_auto_language_changes WHERE server_id=? AND trigger='play' AND user_name='Reader' AND show_title='Fixture Show' AND audio='Japanese (AAC Stereo)' AND subtitles='English (SRT)' AND updated=2", server) != 1 {
		t.Fatal("the change was not recorded")
	}
	// The same state again, and a pause with the same choice, change nothing.
	for _, state := range []string{"playing", "paused"} {
		event.State = state
		if err := a.handleAutoLanguageEvent(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.writeLog()) != 2 || countRows(t, s, "SELECT count(*) FROM plex_auto_language_changes") != 1 {
		t.Fatal("an unchanged choice was applied again")
	}
	if countRows(t, s, "SELECT count(*) FROM plex_auto_language_changes WHERE show_title||user_name||audio||subtitles LIKE '%user-42-token%'")+
		countRows(t, s, "SELECT count(*) FROM audit_events WHERE details LIKE '%user-42-token%'") != 0 {
		t.Fatal("a token was stored")
	}
}

// A show with the skip label is left alone.
func TestAutoLanguagesSkipsLabelledShows(t *testing.T) {
	a, _, _, server, f := autoLanguageSetup(t, nil)
	f.mu.Lock()
	f.label = "al_ignore"
	f.mu.Unlock()
	f.set(alUserToken, 101, [2]int{1012, 0}, 0)
	if err := a.handleAutoLanguageEvent(context.Background(), autoLanguageEvent{Server: server, Session: "7", State: "playing", Item: "101"}); err != nil {
		t.Fatal(err)
	}
	if got := f.writeLog(); len(got) != 0 {
		t.Fatal("a labelled show changed", got)
	}
}

// A new episode gets each account's choice from the episode they watched
// last; an episode added long ago is not treated as new.
func TestAutoLanguagesNewEpisodeFollowsTheLastWatched(t *testing.T) {
	a, s, _, server, f := autoLanguageSetup(t, nil)
	f.set(alOwnerToken, 102, [2]int{1022, 1024}, time.Now().Unix())
	f.set(alOwnerToken, 101, [2]int{1011, 0}, time.Now().Add(-time.Hour).Unix())
	event := autoLanguageEvent{Server: server, Added: true, Item: "103"}
	if err := a.handleAutoLanguageEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if got := f.writeLog(); len(got) != 0 {
		t.Fatal("an old episode was treated as new", got)
	}
	f.mu.Lock()
	f.added = time.Now().Unix()
	f.mu.Unlock()
	a.autoLanguages.added = map[string]time.Time{}
	if err := a.handleAutoLanguageEvent(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if f.chosen(alOwnerToken, 103) != [2]int{1032, 1034} {
		t.Fatal("the owner's new episode did not follow", f.chosen(alOwnerToken, 103))
	}
	// An account that watched nothing follows the first episode: English
	// audio, so forced English subtitles.
	if f.chosen(alUserToken, 103) != [2]int{1031, 1034} {
		t.Fatal("an account without watches did not follow the first episode", f.chosen(alUserToken, 103))
	}
	if countRows(t, s, "SELECT count(*) FROM plex_auto_language_changes WHERE trigger='new_episode' AND user_name='Owner' AND updated=1") != 1 {
		t.Fatal("the change was not recorded")
	}
	if err := a.handleAutoLanguageEvent(context.Background(), event); err != nil || len(f.writeLog()) != 2 {
		t.Fatal("a new episode was handled twice", err, f.writeLog())
	}
}

// The nightly check follows the day's watches, then schedules the next night.
func TestAutoLanguagesNightlyCheck(t *testing.T) {
	a, s, _, server, f := autoLanguageSetup(t, map[string]any{"on_play": false})
	// Live events are queued only for the triggers that are on.
	a.noteAutoLanguagePlayback(server, []provider.PlaybackEvent{{Session: "7", Item: "101", State: "playing"}})
	a.noteAutoLanguageEpisodes(server, []provider.LibraryChange{{Item: "103", Kind: "episode"}, {Item: "102", Kind: "episode", Removed: true}, {Item: "10", Kind: "show"}})
	if len(a.autoLanguages.events) != 1 {
		t.Fatal("queued", len(a.autoLanguages.events))
	}
	if e := <-a.autoLanguages.events; !e.Added || e.Item != "103" {
		t.Fatal(e)
	}
	f.set(alUserToken, 101, [2]int{1012, 0}, time.Now().Unix())
	if ran, err := a.runDueAutoLanguages(context.Background()); ran || err != nil {
		t.Fatal("ran before it was due", ran, err)
	}
	activityExec(t, s, "UPDATE plex_auto_languages SET next_run_at='2000-01-01T00:00:00.000Z' WHERE server_id=?", server)
	if ran, err := a.runDueAutoLanguages(context.Background()); !ran || err != nil {
		t.Fatal(ran, err)
	}
	if f.chosen(alUserToken, 102) != [2]int{1022, 0} || f.chosen(alUserToken, 103) != [2]int{1032, 0} {
		t.Fatal("the day's watch was not followed")
	}
	if countRows(t, s, "SELECT count(*) FROM plex_auto_languages WHERE server_id=? AND run_state='idle' AND last_code='finished' AND julianday(next_run_at)>julianday('now')", server) != 1 ||
		countRows(t, s, "SELECT count(*) FROM plex_auto_language_changes WHERE trigger='nightly' AND user_name='Reader' AND updated=2") != 1 {
		t.Fatal("the check was not finished and recorded")
	}
}

// A check left running by an earlier process runs again.
func TestAutoLanguagesRecoversAnInterruptedCheck(t *testing.T) {
	a, s, _, server, _ := autoLanguageSetup(t, nil)
	activityExec(t, s, "UPDATE plex_auto_languages SET run_state='running',runner_id='old-process',next_run_at=NULL WHERE server_id=?", server)
	if err := a.recoverAutoLanguages(context.Background()); err != nil {
		t.Fatal(err)
	}
	if countRows(t, s, "SELECT count(*) FROM plex_auto_languages WHERE run_state='idle' AND runner_id IS NULL AND next_run_at IS NOT NULL") != 1 {
		t.Fatal("not recovered")
	}
}
