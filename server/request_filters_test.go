package main

import (
	"net/url"
	"slices"
	"strings"
	"testing"
)

// listedTitles are the titles a list of requests answers with, in order, and
// where its next page starts.
func listedTitles(t *testing.T, a *App, token, path string, query url.Values) ([]string, any) {
	t.Helper()
	w := apiRequest(a, "GET", path+"?"+query.Encode(), token, nil, nil)
	if w.Code != 200 {
		t.Fatal(path, query.Encode(), w.Code, w.Body.String())
	}
	data := responseData(t, w)
	titles := []string{}
	for _, r := range data["requests"].([]any) {
		titles = append(titles, r.(map[string]any)["title"].(string))
	}
	return titles, data["next_before"]
}

// addRequest stores a request directly, for lists with more titles than the
// fixtures describe.
func addRequest(t *testing.T, s *Store, kind string, tmdbID int, title, by, status string) {
	t.Helper()
	activityExec(t, s, "INSERT INTO request_titles(media_type,tmdb_id,title,created_at,updated_at) VALUES(?,?,?,?,?)", kind, tmdbID, title, "2026-12-01T10:00:00Z", "2026-12-01T10:00:00Z")
	activityExec(t, s, `INSERT INTO media_requests(title_id,media_type,requested_by,status,created_at,updated_at)
	 SELECT id,media_type,?,?,?,? FROM request_titles WHERE media_type=? AND tmdb_id=?`, by, status, "2026-12-01T10:00:00Z", "2026-12-01T10:00:00Z", kind, tmdbID)
}

func TestRequestListsAreSearchedFilteredAndSorted(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	maya, mayaUUID := requestMember(t, a, s, owner, "maya", "request_movies", "request_series")
	_, theoUUID := requestMember(t, a, s, owner, "theo", "request_movies", "request_series")
	addRequest(t, s, "movie", 11, "Salt 100% Harbor", mayaUUID, "pending")
	addRequest(t, s, "tv", 12, "Élite Harbor", theoUUID, "pending")
	addRequest(t, s, "movie", 13, "Northbound", theoUUID, "failed")
	addRequest(t, s, "tv", 14, "Lanterns", mayaUUID, "completed")

	const admin, mine = "/api/admin-requests", "/api/requests"
	for _, c := range []struct {
		path, token string
		query       url.Values
		want        []string
	}{
		{admin, owner, url.Values{"status": {"all"}}, []string{"Lanterns", "Northbound", "Élite Harbor", "Salt 100% Harbor"}},
		{admin, owner, url.Values{"status": {"all"}, "sort": {"newest"}}, []string{"Lanterns", "Northbound", "Élite Harbor", "Salt 100% Harbor"}},
		{admin, owner, url.Values{"status": {"all"}, "sort": {"oldest"}}, []string{"Salt 100% Harbor", "Élite Harbor", "Northbound", "Lanterns"}},
		{admin, owner, url.Values{"status": {"all"}, "media_type": {"tv"}}, []string{"Lanterns", "Élite Harbor"}},
		{admin, owner, url.Values{"status": {"all"}, "media_type": {"album"}}, []string{}},
		{admin, owner, url.Values{"status": {"all"}, "search": {" HARBOR "}}, []string{"Élite Harbor", "Salt 100% Harbor"}},
		{admin, owner, url.Values{"status": {"all"}, "search": {"élite"}}, []string{"Élite Harbor"}},
		{admin, owner, url.Values{"status": {"all"}, "search": {"Theo"}}, []string{"Northbound", "Élite Harbor"}},
		{admin, owner, url.Values{"status": {"failed"}, "search": {"theo"}, "media_type": {"movie"}, "sort": {"oldest"}}, []string{"Northbound"}},
		// Characters with a meaning in a pattern are searched for as typed.
		{admin, owner, url.Values{"status": {"all"}, "search": {"0%"}}, []string{"Salt 100% Harbor"}},
		{admin, owner, url.Values{"status": {"all"}, "search": {"_"}}, []string{}},
		{admin, owner, url.Values{"status": {"all"}, "media_type": {"movie"}, "tmdb_id": {"13"}}, []string{"Northbound"}},
		{mine, maya, url.Values{}, []string{"Lanterns", "Salt 100% Harbor"}},
		{mine, maya, url.Values{"sort": {"oldest"}}, []string{"Salt 100% Harbor", "Lanterns"}},
		{mine, maya, url.Values{"media_type": {"movie"}}, []string{"Salt 100% Harbor"}},
		{mine, maya, url.Values{"search": {"harbor"}}, []string{"Salt 100% Harbor"}},
		// Your own list searches titles only.
		{mine, maya, url.Values{"search": {"maya"}}, []string{}},
	} {
		if got, _ := listedTitles(t, a, c.token, c.path, c.query); !slices.Equal(got, c.want) {
			t.Errorf("%s?%s listed %q, want %q", c.path, c.query.Encode(), got, c.want)
		}
	}
	for path, token := range map[string]string{admin: owner, mine: maya} {
		for _, query := range []string{"media_type=book", "sort=title", "search=" + strings.Repeat("x", 101), "before=0"} {
			if w := apiRequest(a, "GET", path+"?"+query, token, nil, nil); w.Code != 400 {
				t.Error(path, query, w.Code)
			}
		}
	}
	summary := responseData(t, apiRequest(a, "GET", "/api/admin-requests/summary", owner, nil, nil))
	if summary["pending"] != float64(2) || summary["failed"] != float64(1) {
		t.Fatal(summary)
	}
}

func TestOldestRequestsContinueOnTheNextPage(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	newTMDBFixture(t, a)
	member, uuid := requestMember(t, a, s, owner, "maya", "request_movies")
	want := []string{}
	for i := range 30 {
		title := "Title " + itoa(int64(i+1))
		addRequest(t, s, "movie", 100+i, title, uuid, "pending")
		want = append(want, title)
	}
	for path, token := range map[string]string{"/api/admin-requests": owner, "/api/requests": member} {
		for _, sort := range []string{"oldest", "newest"} {
			first, next := listedTitles(t, a, token, path, url.Values{"sort": {sort}})
			if len(first) != 25 || next == nil {
				t.Fatal(path, sort, len(first), next)
			}
			second, end := listedTitles(t, a, token, path, url.Values{"sort": {sort}, "before": {itoa(int64(next.(float64)))}})
			all := slices.Concat(first, second)
			if sort == "newest" {
				slices.Reverse(all)
			}
			if !slices.Equal(all, want) || end != nil {
				t.Fatal(path, sort, all, end)
			}
		}
	}
}
