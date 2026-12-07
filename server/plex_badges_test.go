package main

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Badge looks are fixed in code: no table keeps them, and every badge kind
// sync gives has a definition.
func TestBadgeDefinitionsAreFixed(t *testing.T) {
	_, s := testApp(t)
	var stored bool
	if err := s.reader.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name IN ('service_badges','service_badge_state'))`).Scan(&stored); err != nil || stored {
		t.Fatal("badge looks still stored", err)
	}
	var defined []string
	for _, d := range serviceBadgeDefinitions {
		defined = append(defined, d.Badge)
	}
	for _, kind := range serviceBadgeKinds {
		if !slices.Contains(defined, kind) {
			t.Fatal("no definition for", kind)
		}
	}
	if !serviceReportsBadge("plex", "home_user") || serviceReportsBadge("jellyfin", "home_user") || !serviceReportsBadge("jellyfin", "downloads") {
		t.Fatal("badges reported by the wrong services")
	}
	var roles int
	if err := s.reader.QueryRow(`SELECT count(*) FROM admin_roles`).Scan(&roles); err != nil || roles != 0 {
		t.Fatal("automatic roles left behind", roles, err)
	}
}

// The Plex user sync gives each account the badges Plex reports and keeps
// them when Plex does not report them.
func TestPlexSyncKeepsAutomaticRolesInStep(t *testing.T) {
	upstream, client, _ := extendedProviderFixture(t, "plex")
	base := client.Transport
	// The friend's attributes and server entries for the next sync.
	friend := `home="1" allowSync="1"`
	servers := `<Server machineIdentifier="fixture-machine" pending="0" owned="1"/><Server machineIdentifier="friend-machine" owned="0"/>`
	client.Transport = providerTransport(func(r *http.Request) (*http.Response, error) {
		response, err := base.RoundTrip(r)
		if err != nil || r.URL.Path != "/api/users/" {
			return response, err
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			return nil, err
		}
		value := strings.Replace(string(body), `<User id="2" username="Reader" email="reader@example.invalid"><Server machineIdentifier="fixture-machine" pending="0"/>`,
			`<User id="2" username="Reader" email="reader@example.invalid" `+friend+`>`+servers, 1)
		response.Body = io.NopCloser(strings.NewReader(value))
		response.ContentLength = int64(len(value))
		return response, nil
	})
	a, s := testApp(t)
	a.ProviderHTTP = client
	token, _ := bootstrapOwner(t, a)
	id := createManagedServer(t, a, token, "plex", upstream.URL+"/proxy")
	labels := func(external string) string {
		t.Helper()
		var names string
		if err := s.reader.QueryRow(`SELECT coalesce(group_concat(badge,','),'') FROM (SELECT b.badge FROM service_accounts a JOIN service_account_badges b ON b.service_uuid=a.uuid WHERE a.server_id=? AND a.external_user_id=? ORDER BY b.badge)`, id, external).Scan(&names); err != nil {
			t.Fatal(err)
		}
		return names
	}
	sync := func() {
		t.Helper()
		if w := apiRequest(a, "POST", fmt.Sprintf("/api/servers/%d/sync", id), token, nil, nil); w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}

	sync()
	if got := labels("2"); got != "downloads,home_user,shares_back" {
		t.Fatalf("friend labels %q", got)
	}
	// The owner can always download; Home status is unknown in this fixture.
	if got := labels("1"); got != "downloads,server_owner" {
		t.Fatalf("owner labels %q", got)
	}

	friend = `home="0" allowSync="0"`
	servers = `<Server machineIdentifier="fixture-machine" pending="0" owned="1"/>`
	sync()
	if got := labels("2"); got != "" {
		t.Fatalf("labels kept after plex.tv stopped reporting them: %q", got)
	}

	friend = `home="1" allowSync="1"`
	servers = `<Server machineIdentifier="fixture-machine" pending="0" owned="1"/><Server machineIdentifier="friend-machine" owned="0"/>`
	sync()
	// Without an explicit home flag the relationship is unknown: Home User and
	// Shares Back stay as they were, while Downloads still follows allowSync.
	friend = `allowSync="0"`
	sync()
	if got := labels("2"); got != "home_user,shares_back" {
		t.Fatalf("unknown relationship changed labels: %q", got)
	}
	var audits int
	if err := s.reader.QueryRow("SELECT count(*) FROM audit_events WHERE action='provider.badges.reconcile'").Scan(&audits); err != nil || audits != 4 {
		t.Fatal("badge changes not audited once per changing sync", audits, err)
	}
}
