package kavita

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"app/server/providers/provider"
)

// A library's counts come from its jump bar and its reads per day; a reply
// that can't be trusted fails the count instead of reading as zero.
func TestCountLibraries(t *testing.T) {
	counts := `[{"value":"2025-08-01T00:00:00Z","count":1,"format":1},{"value":"2025-08-08T00:00:00Z","count":4,"format":1},{"value":"2025-09-01T00:00:00Z","count":0,"format":1}]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/Library/jump-bar":
			fmt.Fprint(w, `[{"size":2,"key":"a","title":"A"},{"size":5,"key":"b","title":"B"}]`)
		case "/api/Stats/reading-counts":
			if r.URL.Query().Get("Libraries") != "2" || r.URL.Query().Has("userId") {
				t.Error("reads not asked for this library across every user", r.URL.RawQuery)
			}
			fmt.Fprint(w, counts)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	s := New(provider.Config{URL: server.URL, APIKey: "key", Transport: provider.Transport{Client: server.Client()}})

	libraries := []provider.Library{{ID: "2", Name: "Books"}}
	if err := s.CountLibraries(t.Context(), libraries); err != nil {
		t.Fatal(err)
	}
	got := libraries[0]
	if got.ItemCount == nil || *got.ItemCount != 7 || got.Reads == nil || *got.Reads != 5 || got.LastReadOn != "2025-08-08" {
		t.Fatalf("counts %+v", got)
	}

	for _, bad := range []string{`null`, `[{"value":"2025-08-01T00:00:00Z","count":-1}]`, `[{"value":"soon","count":1}]`, `[{"value":"2025-08-01T00:00:00Z"}]`} {
		counts = bad
		if err := s.CountLibraries(t.Context(), []provider.Library{{ID: "2", Name: "Books"}}); err == nil {
			t.Errorf("accepted reading counts %s", bad)
		}
	}
}
