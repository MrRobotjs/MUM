package main

import (
	"maps"
	"net/url"
	"strings"
	"testing"
)

var albumIssue = map[string]any{"subject": "Track 3 skips", "kind": "audio", "message": "It jumps after a minute", "media_type": "album", "album_id": blondeAlbum}

// albumIssueSetup has Blonde on a media server and a member with only
// @everyone's permissions.
func albumIssueSetup(t *testing.T) (*App, *Store, string, string) {
	t.Helper()
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	newMusicFixture(t, a)
	member, _ := requestMember(t, a, s, owner, "listener")
	albumInLibrary(t, s, "release-group/"+blondeAlbum)
	return a, s, owner, member
}

func TestAlbumIssues(t *testing.T) {
	a, s, _, member := albumIssueSetup(t)
	with := func(changes map[string]any) map[string]any {
		body := maps.Clone(albumIssue)
		maps.Copy(body, changes)
		return body
	}
	for name, bad := range map[string]map[string]any{
		"video":     with(map[string]any{"kind": "video"}),
		"subtitles": with(map[string]any{"kind": "subtitles"}),
		"a season":  with(map[string]any{"season": 1}),
		"a TMDB ID": with(map[string]any{"tmdb_id": 603}),
		"a TVDB ID": with(map[string]any{"tvdb_id": 5}),
		"a bad ID":  with(map[string]any{"album_id": "603"}),
		"no disc":   with(map[string]any{"track": 3}),
		"no track":  with(map[string]any{"disc": 1}),
		"disc 0":    with(map[string]any{"disc": 0, "track": 3}),
		"track 0":   with(map[string]any{"disc": 1, "track": 0}),
		"no type":   with(map[string]any{"media_type": "", "kind": "other"}),
	} {
		if code, out := reportIssue(a, member, bad); code != 400 {
			t.Fatal("reported with", name, code, out)
		}
	}
	id := newIssue(t, a, member, albumIssue)
	issue := issueOf(t, a, member, id)
	if issue["media_type"] != "album" || issue["album_id"] != blondeAlbum || issue["tmdb_id"] != nil || issue["title"] != "Blonde" || issue["artist"] != "Frank Ocean" ||
		issue["year"] != float64(2016) || issue["season"] != nil {
		t.Fatal(issue)
	}
	if n := countRows(t, s, "SELECT count(*) FROM audit_events WHERE action='issue.create' AND details LIKE '%"+blondeAlbum+"%'"); n != 1 {
		t.Fatal("the audit entry doesn't name the album", n)
	}

	// The album's page and the search box find it, by its artist too.
	for _, query := range []string{"?media_type=album&album_id=" + blondeAlbum, "?q=frank+ocean", "?q=blonde"} {
		if got := issueList(t, a, member, query); len(got) != 1 {
			t.Fatal(query, got)
		}
	}
	if got := issueList(t, a, member, "?media_type=album&album_id="+okComputer); len(got) != 0 {
		t.Fatal(got)
	}
	for _, query := range []string{"?media_type=album&album_id=x", "?media_type=album&tmdb_id=603", "?media_type=movie&album_id=" + blondeAlbum} {
		if w := apiRequest(a, "GET", "/api/issues"+query, member, nil, nil); w.Code != 400 {
			t.Fatal(query, w.Code)
		}
	}
	for _, query := range []url.Values{{"media_type": {"album"}, "album_id": {blondeAlbum}}, {"subject": {"Ocean sounds wrong"}}} {
		if got := similarIssues(t, a, member, query); strings.Join(got, "|") != "Track 3 skips" {
			t.Fatal(query, got)
		}
	}
}

func TestAlbumIssuesNeedTheAlbumOnAServer(t *testing.T) {
	a, s, _, member := albumIssueSetup(t)
	activityExec(t, s, "UPDATE media_items SET musicbrainz_ref=NULL")
	if code, out := reportIssue(a, member, albumIssue); code != 409 {
		t.Fatal(code, out)
	}
	if code, out := reportIssue(a, member, map[string]any{"subject": "x", "kind": "audio", "message": "x", "media_type": "album", "album_id": albumNumber(999)}); code != 404 {
		t.Fatal(code, out)
	}
}

func TestIssuesCanMoveToAnAlbum(t *testing.T) {
	a, s, _, member := albumIssueSetup(t)
	catalogueTitle(t, s, "movie", 603, nil)
	id := newIssue(t, a, member, audioIssue)
	edit := func(kind string, revision int, attachment map[string]any) int {
		body := map[string]any{"subject": "Skips", "kind": kind, "revision": revision}
		if attachment != nil {
			body["attachment"] = attachment
		}
		return apiRequest(a, "PATCH", issuePath(id), member, body, nil).Code
	}
	album := map[string]any{"media_type": "album", "album_id": blondeAlbum}
	if code := edit("video", 1, album); code != 400 {
		t.Fatal("an album got a video issue", code)
	}
	if code := edit("audio", 1, map[string]any{"album_id": blondeAlbum}); code != 400 {
		t.Fatal(code)
	}
	if code := edit("audio", 1, album); code != 200 {
		t.Fatal(code)
	}
	if code := edit("subtitles", 2, nil); code != 400 {
		t.Fatal("an album's issue became about subtitles", code)
	}
	if issue := issueOf(t, a, member, id); issue["album_id"] != blondeAlbum || issue["artist"] != "Frank Ocean" || issue["tmdb_id"] != nil {
		t.Fatal(issue)
	}
	change := responseData(t, apiRequest(a, "GET", issuePath(id)+"/edits", member, nil, nil))["edits"].([]any)[0].(map[string]any)
	before, after := change["before"].(map[string]any), change["after"].(map[string]any)
	if before["title"] != "The Matrix" || before["album_id"] != nil || after["title"] != "Blonde" || after["artist"] != "Frank Ocean" || after["album_id"] != blondeAlbum || after["tmdb_id"] != nil {
		t.Fatal(change)
	}
}

func TestAlbumIssueNotices(t *testing.T) {
	a, s, owner, member := albumIssueSetup(t)
	newWebhookFixture(t, a)
	destination := createDestination(t, a, owner, map[string]any{"triggers": []map[string]any{{"trigger": noticeIssueOpened}}})
	newIssue(t, a, member, albumIssue)
	var body string
	if err := s.reader.QueryRow("SELECT body FROM notification_deliveries WHERE destination_id=?", destination).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "Frank Ocean – Blonde (2016)") || !strings.Contains(body, "musicbrainz.org/release-group/"+blondeAlbum) {
		t.Fatal(body)
	}
	if got := notices(t, a, owner, noticeIssueOpened)[0]["message"]; got != `listener reported a problem with "Blonde" by Frank Ocean (2016): Audio.` {
		t.Fatal(got)
	}
}

func TestAlbumIssuesNameTheTrack(t *testing.T) {
	a, s, owner, member := albumIssueSetup(t)
	catalogueTitle(t, s, "movie", 603, nil)
	newWebhookFixture(t, a)
	destination := createDestination(t, a, owner, map[string]any{"triggers": []map[string]any{{"trigger": noticeIssueOpened}}})
	body := maps.Clone(albumIssue)
	body["disc"], body["track"] = 2, 1
	id := newIssue(t, a, member, body)
	if issue := issueOf(t, a, member, id); issue["disc"] != float64(2) || issue["track"] != float64(1) || issue["season"] != nil {
		t.Fatal(issue)
	}
	var sent string
	if err := s.reader.QueryRow("SELECT body FROM notification_deliveries WHERE destination_id=?", destination).Scan(&sent); err != nil || !strings.Contains(sent, "Disc 2 · Track 1") {
		t.Fatal(sent, err)
	}
	// Another subject keeps the track; another title drops it.
	if w := apiRequest(a, "PATCH", issuePath(id), member, map[string]any{"subject": "Skips", "kind": "audio", "revision": 1}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if issue := issueOf(t, a, member, id); issue["track"] != float64(1) {
		t.Fatal(issue)
	}
	if w := apiRequest(a, "PATCH", issuePath(id), member, map[string]any{"subject": "Skips", "kind": "audio", "revision": 2, "attachment": map[string]any{"media_type": "movie", "tmdb_id": 603}}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if issue := issueOf(t, a, member, id); issue["track"] != nil || issue["disc"] != nil {
		t.Fatal(issue)
	}
	change := responseData(t, apiRequest(a, "GET", issuePath(id)+"/edits", member, nil, nil))["edits"].([]any)[0].(map[string]any)
	if change["before"].(map[string]any)["track"] != float64(1) || change["after"].(map[string]any)["track"] != nil {
		t.Fatal(change)
	}
	for name, bad := range map[string]map[string]any{"a movie": {"media_type": "movie", "tmdb_id": 603}, "nothing": {"media_type": "", "kind": "other"}} {
		report := map[string]any{"subject": "x", "kind": "audio", "message": "x", "disc": 1, "track": 1}
		maps.Copy(report, bad)
		if code, out := reportIssue(a, member, report); code != 400 {
			t.Fatal("a track of", name, code, out)
		}
	}
}
