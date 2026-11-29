package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// Book, comic and audiobook servers report counts the library list doesn't
// carry: a library sync reads them, and the server's Libraries page shows
// them with the server's own last scan, leaving out libraries the server no
// longer has.
func TestLibrarySyncReadsCountsAndScanTimes(t *testing.T) {
	cases := []struct {
		kind, prefix      string
		library           string
		items, children   any
		scanned           any
		listing, removing string
		reads, lastRead   any
	}{
		{"kavita", "", "Books", float64(5), nil, "2026-11-29T00:00:45.815014000Z",
			`[{"id":2,"name":"Books","type":2,"lastScanned":"2026-11-29T00:00:45.815014"},{"id":3,"name":"Old","type":0,"lastScanned":"0001-01-01T00:00:00"}]`,
			`[{"id":2,"name":"Books","type":2,"lastScanned":"2026-11-29T00:00:45.815014"}]`, float64(3), "2025-08-08"},
		{"komga", "/proxy", "Comics", float64(12), float64(599), nil,
			`[{"id":"shelf","name":"Comics"},{"id":"old","name":"Old"}]`, `[{"id":"shelf","name":"Comics"}]`, nil, nil},
		{"audiobookshelf", "/proxy", "Books", float64(9), nil, "2026-01-12T14:42:14.341000000Z",
			`{"libraries":[{"id":"shelf","name":"Books","mediaType":"book","lastScan":1768228934341},{"id":"old","name":"Old","mediaType":"book"}]}`,
			`{"libraries":[{"id":"shelf","name":"Books","mediaType":"book","lastScan":1768228934341}]}`, nil, nil},
	}
	for _, c := range cases {
		t.Run(c.kind, func(t *testing.T) {
			var removed atomic.Bool
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				path := strings.TrimPrefix(r.URL.Path, c.prefix)
				listing := c.listing
				if removed.Load() {
					listing = c.removing
				}
				switch path {
				case "/api/Library/libraries", "/api/v1/libraries", "/api/libraries":
					fmt.Fprint(w, listing)
				case "/api/Stats/reading-counts":
					// Reads per day across every user; the latest day with one is the last read.
					fmt.Fprint(w, `[{"value":"2025-08-01T00:00:00Z","count":1,"format":1},{"value":"2025-08-08T00:00:00Z","count":2,"format":1},{"value":"2025-08-09T00:00:00Z","count":0,"format":1}]`)
				case "/api/Library/jump-bar":
					fmt.Fprint(w, `[{"size":2,"key":"a","title":"A"},{"size":3,"key":"b","title":"B"}]`)
				case "/api/v1/series/list":
					fmt.Fprint(w, `{"content":[],"totalElements":12}`)
				case "/api/v1/books/list":
					fmt.Fprint(w, `{"content":[],"totalElements":599}`)
				case "/api/libraries/shelf/items", "/api/libraries/old/items":
					fmt.Fprint(w, `{"results":[],"total":9}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer upstream.Close()
			a, _ := testApp(t)
			token, _ := bootstrapOwner(t, a)
			id := createManagedServer(t, a, token, c.kind, upstream.URL+c.prefix)
			sync := func() {
				t.Helper()
				if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync-libraries", id), token, nil, nil); w.Code != 200 {
					t.Fatal(w.Code, w.Body.String())
				}
			}
			sync()
			removed.Store(true)
			sync()
			w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/library-activity?records=all", id), token, nil, nil)
			if w.Code != 200 {
				t.Fatal(w.Code, w.Body.String())
			}
			items := responseData(t, w)["items"].([]any)
			if len(items) != 1 {
				t.Fatal("a library the server no longer has is listed", items)
			}
			got := items[0].(map[string]any)
			if got["name"] != c.library || got["item_count"] != c.items || got["child_count"] != c.children || got["server_scanned_at"] != c.scanned || got["reads"] != c.reads || got["last_read_on"] != c.lastRead {
				t.Fatalf("library %+v", got)
			}
		})
	}
}
