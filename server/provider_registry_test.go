package main

import (
	"net/http"
	"slices"
	"testing"

	"app/server/providers/provider"
)

// Capabilities are derived from the interfaces a module implements. Each
// moved service's derived list must equal the hand-written list it had before
// it became a module, so the move changes nothing users can see.
func TestModuleCapabilitiesMatchPreviousLists(t *testing.T) {
	// Every service with library access editing also syncs library items.
	catalogued := []string{"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync", "users.libraries.update", "libraries.items.sync", "users.provision", "invitations.redeem", "labels.downloads.sync"}
	// Plex provisions by sharing and keeps its sharing features in the core.
	plexList := []string{"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync", "users.libraries.update", "users.downloads.update", "users.live_tv.update", "users.plex_home.update", "libraries.items.sync", "users.provision", "invitations.redeem", "labels.downloads.sync", "integrations.overseerr"}
	// Jellyfin and Emby also change Downloads and Live TV (the Features edit).
	mediaFeatures := []string{"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync", "users.libraries.update", "users.downloads.update", "users.live_tv.update", "libraries.items.sync", "users.provision", "invitations.redeem", "labels.downloads.sync"}
	// Kavita and Audiobookshelf change Downloads only.
	downloadsOnly := []string{"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync", "users.libraries.update", "users.downloads.update", "libraries.items.sync", "users.provision", "invitations.redeem", "labels.downloads.sync"}
	// RomM cannot edit library access: its grants cover every platform.
	romm := []string{"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync", "libraries.items.sync", "users.provision", "invitations.redeem", "labels.downloads.sync"}
	for id, want := range map[string][]string{"komga": catalogued, "audiobookshelf": downloadsOnly, "kavita": downloadsOnly, "romm": romm, "jellyfin": mediaFeatures, "emby": mediaFeatures, "plex": plexList, "tofa": {"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync", "libraries.items.sync", "users.provision", "invitations.redeem"}} {
		m, ok := findMediaModule(id)
		if !ok {
			t.Fatalf("%s module not registered", id)
		}
		if got := moduleCapabilities(m); !slices.Equal(got, want) {
			t.Fatalf("%s capabilities changed: got %v, want %v", id, got, want)
		}
	}
}

// Every registered module is listed once, keeps its definition in the
// provider list and gives the core what it relies on for that capability.
func TestRegisteredModulesAreConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range mediaModules {
		id := m.Definition.ID
		if id == "" || seen[id] {
			t.Fatalf("missing or duplicate module ID %q", id)
		}
		seen[id] = true
		listed, ok := providerDefinition(id)
		if !ok || listed != definitionFromModule(m.Definition) {
			t.Fatalf("%s: provider list does not match the module definition", id)
		}
		instance := m.New(provider.Config{})
		if instance == nil {
			t.Fatalf("%s: constructor returned nil", id)
		}
		capabilities := moduleCapabilities(m)
		if slices.Contains(capabilities, "users.provision") && !supportsProvisioning(id) {
			t.Fatalf("%s: provisioning advertised without recorded-account recovery", id)
		}
		if _, deletes := instance.(accountDeleter); deletes != serviceRemoteDeletable(id) {
			t.Fatalf("%s: remote delete support disagrees with the module", id)
		}
		if scope := serviceRemoteScope(id); moduleRecovers(instance) && scope == "" {
			t.Fatalf("%s: recovering module has no remote access scope", id)
		}
		// Only the services MUM monitors read live sessions.
		if want := id == "plex" || id == "jellyfin" || id == "emby" || id == "tofa"; activitySupported(id) != want {
			t.Fatalf("%s: session monitoring support is %v", id, !want)
		}
		// A live connection only nudges session reads, so it needs them.
		if _, live := instance.(liveConnector); live && !activitySupported(id) {
			t.Fatalf("%s: live connection without session reads", id)
		}
	}
}

// guardedRequest sends one request through a connection's guarded transport,
// the path every module request takes.
func guardedRequest(t *testing.T, p *serverConnection, method, target string, body any) ([]byte, error) {
	t.Helper()
	if body != nil {
		t.Fatal("guardedRequest sends no body")
	}
	req, err := http.NewRequestWithContext(t.Context(), method, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p.transport().Send(req)
}

// The service lists and per-service rules MUM derives from its modules must
// cover exactly the services each feature supports.
func TestModuleRulesCoverSupportedServices(t *testing.T) {
	sorted := func(kinds []string) []string { return slices.Sorted(slices.Values(kinds)) }
	for name, check := range map[string]struct{ got, want []string }{
		"live activity":   {monitoredActivity, []string{"emby", "jellyfin", "plex", "tofa"}},
		"history import":  {importableHistory, []string{"audiobookshelf", "emby", "jellyfin", "plex"}},
		"account avatars": {avatarKinds(), []string{"emby", "jellyfin", "plex", "tofa"}},
	} {
		if got := sorted(check.got); !slices.Equal(got, check.want) {
			t.Errorf("%s: got %v, want %v", name, got, check.want)
		}
	}
	for kind, want := range map[string]string{"plex": "account", "audiobookshelf": "account", "jellyfin": "server", "emby": "server", "tofa": "none", "kavita": "none", "komga": "none", "romm": "none"} {
		if got := historyImportSupport(kind); got != want {
			t.Errorf("history import for %s: got %q, want %q", kind, got, want)
		}
	}
	for _, kind := range []string{"plex", "jellyfin", "emby", "tofa", "kavita", "komga", "romm", "audiobookshelf"} {
		want := kind == "plex" || kind == "jellyfin" || kind == "emby"
		if transcodePolicySupported(kind) != want {
			t.Errorf("transcode policy for %s: want %v", kind, want)
		}
	}
	const media = "0a1b2c3d-0a1b-4c3d-8e9f-0a1b2c3d4e5f"
	for _, c := range []struct {
		kind, item, path string
		want             bool
	}{
		{"plex", "12", "/library/metadata/12/thumb/1700000000", true},
		{"plex", "12", "/library/metadata/13/thumb/1700000000", false},
		{"jellyfin", "abc123", "tag1", true},
		{"emby", "abc123", "bad/tag", false},
		{"tofa", media, "poster", true},
		{"tofa", media, "backdrop", false},
		{"audiobookshelf", "li_abc", "cover", true},
		{"kavita", "1", "cover", false},
	} {
		if got := validPosterReference(c.kind, c.item, c.path); got != c.want {
			t.Errorf("poster %s %q %q: got %v", c.kind, c.item, c.path, got)
		}
	}
	if !validActivityAvatar("jellyfin", "user1:tag1") || validActivityAvatar("jellyfin", "user1:tag1:extra") || validActivityAvatar("kavita", "x") {
		t.Error("playback avatar rules changed")
	}
	if path, ok := avatarSource("plex", "1", "https://plex.tv/users/abc123/avatar"); !ok || path != "https://plex.tv/users/abc123/avatar" {
		t.Errorf("Plex avatar source: %q %v", path, ok)
	}
	if path, ok := avatarSource("tofa", media, ""); !ok || path != media {
		t.Errorf("Tofa avatar source: %q %v", path, ok)
	}
	if _, ok := avatarSource("komga", "1", ""); ok {
		t.Error("Komga has no account pictures")
	}
}
