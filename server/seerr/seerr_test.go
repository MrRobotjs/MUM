package seerr

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// fixture answers like Seerr, in pages of what each list holds.
func fixture(t *testing.T, lists map[string][]string, whole map[string]string) (*Client, *[]string) {
	t.Helper()
	asked := &[]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.URL.RequestURI())
		path := strings.TrimPrefix(r.URL.Path, "/seerr/api/v1")
		if path == "/status" {
			if r.Header.Get("X-Api-Key") != "" {
				t.Error("the key was sent before knowing this is Seerr")
			}
			w.Write([]byte(`{"version":"3.0.1"}`))
			return
		}
		if r.Header.Get("X-Api-Key") != "right" {
			w.WriteHeader(403)
			return
		}
		if body, ok := whole[path]; ok {
			w.Write([]byte(body))
			return
		}
		list, ok := lists[path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		take, _ := strconv.Atoi(r.URL.Query().Get("take"))
		skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
		page := list[min(skip, len(list)):min(skip+take, len(list))]
		w.Write([]byte(`{"pageInfo":{"results":` + strconv.Itoa(len(list)) + `},"results":[` + strings.Join(page, ",") + `]}`))
	}))
	t.Cleanup(server.Close)
	c, err := New(server.Client(), server.URL+"/seerr/", "right")
	if err != nil {
		t.Fatal(err)
	}
	return c, asked
}

func none(int, int) {}

func TestRequestsAreReadPageByPage(t *testing.T) {
	var list []string
	for id := 230; id > 0; id-- {
		list = append(list, `{"id":`+strconv.Itoa(id)+`,"type":"movie","status":2,"media":{"tmdbId":603,"status":3},"requestedBy":{"id":7},"createdAt":"2023-03-04T10:00:00.000Z","updatedAt":"2023-03-05T10:00:00.000Z"}`)
	}
	list = append(list, list[229]) // moved down by a request made meanwhile
	c, asked := fixture(t, map[string][]string{"/request": list}, nil)
	var last [2]int
	got, other, err := c.Requests(t.Context(), func(done, total int) { last = [2]int{done, total} })
	if err != nil || len(got) != 230 || other != 0 || last != [2]int{231, 231} || len(*asked) != 3 {
		t.Fatal(len(got), other, err, last, *asked)
	}
	if r := got[0]; r.ID != 230 || r.By != 7 || r.Title != (Title{"movie", 603, 0}) || r.Status != Approved || r.Available || r.Created.Year() != 2023 {
		t.Fatal(r)
	}
}

func TestRequestsKeepSeasonsAndQualityAndLeaveOtherMediaOut(t *testing.T) {
	c, _ := fixture(t, map[string][]string{"/request": {
		`{"id":1,"type":"tv","status":2,"is4k":true,"media":{"tmdbId":1399,"tvdbId":121361,"status":3,"status4k":5},"requestedBy":{"id":7},"modifiedBy":{"id":1},"seasons":[{"seasonNumber":1},{"seasonNumber":2}],"createdAt":"2023-03-04T10:00:00Z","updatedAt":"2023-03-04T10:00:00Z"}`,
		`{"id":2,"type":"movie","status":5,"media":{"tmdbId":603,"status":7},"requestedBy":null,"createdAt":"2023-03-04T10:00:00Z"}`,
		`{"id":3,"type":"music","status":2,"media":{"mbId":"x"},"createdAt":"2023-03-04T10:00:00Z"}`,
		`{"id":4,"type":"movie","status":9,"media":{"tmdbId":603},"createdAt":"2023-03-04T10:00:00Z"}`,
		`{"id":5,"type":"movie","status":2,"media":null,"createdAt":"2023-03-04T10:00:00Z"}`,
		`{"id":6,"type":"tv","status":2,"media":{"tmdbId":1399},"seasons":[],"createdAt":"2023-03-04T10:00:00Z"}`,
		`{"id":"seven"}`,
	}}, nil)
	got, other, err := c.Requests(t.Context(), none)
	if err != nil || len(got) != 2 || other != 5 {
		t.Fatal(got, other, err)
	}
	if r := got[0]; !r.Is4K || !r.Available || len(r.Seasons) != 2 || r.Title.TVDBID != 121361 || r.DecidedBy != 1 {
		t.Fatal(r)
	}
	if r := got[1]; !r.Available || r.By != 0 {
		t.Fatal(r)
	}
}

func TestIssuesReadWhoWroteTheReplies(t *testing.T) {
	media := `"media":{"tmdbId":1399,"mediaType":"tv"},"createdBy":{"id":7},"createdAt":"2023-03-04T10:00:00Z","updatedAt":"2023-03-04T10:00:00Z"`
	c, asked := fixture(t, map[string][]string{"/issue": {
		`{"id":1,"issueType":2,"status":1,"problemSeason":2,"problemEpisode":3,` + media + `,"comments":[{"id":1,"message":"No sound"}]}`,
		`{"id":2,"issueType":1,"status":2,"problemSeason":0,"problemEpisode":0,"modifiedBy":{"id":1},` + media + `,"comments":[{"id":2,"message":"Bad picture"},{"id":3,"message":"Fixed"}]}`,
		`{"id":3,"issueType":1,"status":1,"media":{"mediaType":"music"},"createdAt":"2023-03-04T10:00:00Z"}`,
	}}, map[string]string{"/issue/2": `{"id":2,"comments":[{"id":2,"user":{"id":7},"message":"Bad picture"},{"id":3,"user":{"id":1},"message":"Fixed"}]}`})
	got, other, err := c.Issues(t.Context(), none)
	if err != nil || len(got) != 2 || other != 1 || len(*asked) != 2 {
		t.Fatal(got, other, err, *asked)
	}
	if i := got[0]; !i.Open || i.Season != 2 || i.Episode != 3 || i.Comments[0].By != 7 || i.Kind != 2 {
		t.Fatal(i)
	}
	if i := got[1]; i.Open || i.Season != 0 || i.ClosedBy != 1 || i.Comments[1].By != 1 {
		t.Fatal(i)
	}
}

func TestBlockedTitlesAreThoseBlockedByHand(t *testing.T) {
	list := []string{`{"tmdbId":603,"mediaType":"movie","user":{"id":1},"createdAt":"2023-03-04T10:00:00Z","blocklistedTags":null}`, `{"tmdbId":604,"mediaType":"movie","blocklistedTags":",12,"}`}
	for _, path := range []string{"/blocklist", "/blacklist"} {
		c, _ := fixture(t, map[string][]string{path: list}, nil)
		if got, err := c.Blocked(t.Context(), none); err != nil || len(got) != 1 || got[0].Title.TMDBID != 603 || got[0].By != 1 {
			t.Fatal(path, got, err)
		}
	}
	c, _ := fixture(t, nil, nil) // Overseerr
	if got, err := c.Blocked(t.Context(), none); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestPeopleHaveTheirServiceAccounts(t *testing.T) {
	c, _ := fixture(t, map[string][]string{"/user": {
		`{"id":1,"displayName":"owner","userType":1,"plexId":12345,"jellyfinUserId":null}`,
		`{"id":2,"displayName":"sam","userType":3,"plexId":null,"jellyfinUserId":"abc"}`,
	}}, nil)
	got, err := c.Users(t.Context())
	if err != nil || got[1].PlexID != 12345 || got[2].JellyfinID != "abc" || got[2].Type != JellyfinUser {
		t.Fatal(got, err)
	}
}

func TestAnswersThatAreNotSeerrAreTold(t *testing.T) {
	for _, bad := range [][2]string{{"seerr.test", "k"}, {"ftp://seerr.test", "k"}, {"http://u:p@seerr.test", "k"}, {"http://seerr.test?x=1", "k"}, {"http://seerr.test", ""}, {"http://seerr.test", "a b"}} {
		if _, err := New(http.DefaultClient, bad[0], bad[1]); !errors.Is(err, ErrAddress) {
			t.Fatal(bad, err)
		}
	}
	status, body := 200, "<html>"
	followed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed = true
			return
		}
		if status == 302 {
			w.Header().Set("Location", "/elsewhere")
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()
	c, _ := New(server.Client(), server.URL, "right")
	for _, want := range []struct {
		status int
		body   string
		err    error
	}{{200, "<html>", ErrNotSeerr}, {200, "{}", ErrNotSeerr}, {404, "", ErrNotSeerr}, {403, "", ErrNotSeerr}, {302, "", ErrNotSeerr}, {502, "", ErrUnreachable}} {
		status, body = want.status, want.body
		if err := c.Check(t.Context()); !errors.Is(err, want.err) {
			t.Fatal(want, err)
		}
	}
	status = 403
	if _, err := c.Users(t.Context()); !errors.Is(err, ErrKeyRefused) {
		t.Fatal(err)
	}
	status, body = 200, `{"results":[]}`
	if _, err := c.Users(t.Context()); !errors.Is(err, ErrNotSeerr) {
		t.Fatal(err)
	}
	server.Close()
	if err := c.Check(t.Context()); !errors.Is(err, ErrUnreachable) || followed {
		t.Fatal(err, followed)
	}
	if raw, _ := json.Marshal(c); strings.Contains(string(raw), "right") {
		t.Fatal("the key can be written out")
	}
}
