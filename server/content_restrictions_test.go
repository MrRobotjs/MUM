package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// What each service says about titles kept from an account inside its
// libraries. An answer that leaves it out is unknown, never "nothing hidden".
func TestUsersReportHiddenTitles(t *testing.T) {
	policy := func(more string) string {
		return `[{"Id":"a1","Name":"Reader","Policy":{"IsDisabled":false,"EnableAllFolders":true` + more + `}}]`
	}
	open := `,"BlockedTags":[],"BlockUnratedItems":[]`
	kavita := func(more string) string {
		return `[{"id":7,"username":"Reader","isPending":false,"roles":["Login"],"libraries":[]` + more + `}]`
	}
	komga := func(more string) string {
		return `[{"id":"a1","email":"reader@example.invalid","roles":["USER"],"sharedAllLibraries":true,"sharedLibrariesIds":[]` + more + `}]`
	}
	shelf := func(more string) string {
		return `{"users":[{"id":"a1","username":"Reader","isActive":true,"permissions":{"accessAllLibraries":true` + more + `}}]}`
	}
	for _, c := range []struct {
		name, kind, body              string
		known, restricted, noExplicit bool
	}{
		{"missing", "jellyfin", policy(""), false, false, false},
		{"none", "jellyfin", policy(open + `,"MaxParentalRating":null,"AllowedTags":[]`), true, false, false},
		{"rating", "jellyfin", policy(open + `,"MaxParentalRating":0`), true, true, false},
		{"allowed tags", "jellyfin", policy(open + `,"AllowedTags":["kids"]`), true, true, false},
		{"blocked tags", "jellyfin", policy(`,"BlockedTags":["adult"],"BlockUnratedItems":[]`), true, true, false},
		{"none", "emby", policy(open + `,"IsTagBlockingModeInclusive":false,"IncludeTags":[],"ExcludedSubFolders":[]`), true, false, false},
		{"unrated", "emby", policy(`,"BlockedTags":[],"BlockUnratedItems":["Movie"]`), true, true, false},
		{"only tagged", "emby", policy(open + `,"IsTagBlockingModeInclusive":true`), true, true, false},
		{"folders", "emby", policy(open + `,"ExcludedSubFolders":["5_6"]`), true, true, false},
		{"missing", "kavita", kavita(""), false, false, false},
		{"none", "kavita", kavita(`,"ageRestriction":{"ageRating":-1,"includeUnknowns":true}`), true, false, false},
		{"age", "kavita", kavita(`,"ageRestriction":{"ageRating":5,"includeUnknowns":true}`), true, true, false},
		{"missing", "komga", komga(""), false, false, false},
		{"none", "komga", komga(`,"labelsAllow":[],"labelsExclude":[],"ageRestriction":null`), true, false, false},
		{"age", "komga", komga(`,"labelsAllow":[],"labelsExclude":[],"ageRestriction":{"age":12,"restriction":"ALLOW_ONLY"}`), true, true, false},
		{"labels", "komga", komga(`,"labelsAllow":[],"labelsExclude":["x"]`), true, true, false},
		{"missing", "audiobookshelf", shelf(""), false, false, false},
		{"none", "audiobookshelf", shelf(`,"accessAllTags":true,"accessExplicitContent":true`), true, false, false},
		{"explicit", "audiobookshelf", shelf(`,"accessAllTags":true,"accessExplicitContent":false`), true, false, true},
		{"tags", "audiobookshelf", shelf(`,"accessAllTags":false,"accessExplicitContent":true`), true, true, false},
	} {
		t.Run(c.kind+" "+c.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(strings.ToLower(r.URL.Path), "/users") {
					fmt.Fprint(w, c.body)
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()
			p, err := newServerConnection(ProviderConfig{c.kind, server.URL, "fixture-secret"}, server.Client())
			if err != nil {
				t.Fatal(err)
			}
			users, err := p.Users(t.Context())
			if err != nil || len(users) != 1 {
				t.Fatal(users, err)
			}
			if a := users[0].Access; a.RestrictionsKnown != c.known || a.ContentRestricted != c.restricted || a.ExplicitHidden != c.noExplicit {
				t.Fatalf("%+v", a)
			}
		})
	}
}
