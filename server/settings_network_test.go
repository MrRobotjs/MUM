package main

import (
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func networkBody(change map[string]any) map[string]any {
	body := map[string]any{"public_address": "", "listen": "127.0.0.1:5699", "trusted_proxies": []string{}, "secure_cookies": false, "open_browser": false, "frame_sites": []string{}}
	maps.Copy(body, change)
	return body
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	return port
}

func restartNeeded(t *testing.T, data map[string]any) []string {
	t.Helper()
	list, ok := data["restart_needed"].([]any)
	if !ok {
		t.Fatal("restart_needed", data)
	}
	names := []string{}
	for _, name := range list {
		names = append(names, name.(string))
	}
	return names
}

func TestNetworkSettingsWaitForRestartUntilMUMRunsWithThem(t *testing.T) {
	a, s, owner, _, _ := roleReadFixture(t)
	path := "/api/settings/network"
	got := responseData(t, apiRequest(a, "GET", path, owner, nil, nil))
	if got["listen"] != "127.0.0.1:5699" || got["docker"] != false || len(restartNeeded(t, got)) != 0 {
		t.Fatal("defaults", got)
	}
	listen := "127.0.0.1:" + freePort(t)
	w := apiRequest(a, "PATCH", path, owner, networkBody(map[string]any{"public_address": " https://mum.example.test/ ", "listen": listen, "trusted_proxies": []string{"10.0.0.1", "172.16.0.0/12"}, "secure_cookies": true, "open_browser": true}), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	got = responseData(t, w)
	if got["public_address"] != "https://mum.example.test" || got["listen"] != listen || got["running_listen"] != "127.0.0.1:5699" || !slices.Equal(restartNeeded(t, got), []string{"listen", "trusted_proxies", "secure_cookies"}) {
		t.Fatal("saved", got)
	}
	if a.SecureCookies || len(a.TrustedProxies) != 0 {
		t.Fatal("a setting that waits for a restart was already used")
	}
	// The next start uses them, and nothing waits any more.
	next, err := loadRuntimeConfig(s.dataDir, func(string) string { return "" }, runtimeFlags{})
	if err != nil || next.Listen != listen || !next.SecureCookies || !next.OpenBrowser || len(next.TrustedProxies) != 2 {
		t.Fatal("next start", next, err)
	}
	a.startup.running = next
	if got = responseData(t, apiRequest(a, "GET", path, owner, nil, nil)); len(restartNeeded(t, got)) != 0 {
		t.Fatal("still waiting after the restart", got)
	}
	// Changing a value back to what MUM runs with clears it too.
	apiRequest(a, "PATCH", path, owner, networkBody(map[string]any{"listen": listen, "trusted_proxies": []string{"10.0.0.1", "172.16.0.0/12"}}), nil)
	got = responseData(t, apiRequest(a, "PATCH", path, owner, networkBody(map[string]any{"listen": listen, "trusted_proxies": []string{"10.0.0.1", "172.16.0.0/12"}, "secure_cookies": true}), nil))
	if len(restartNeeded(t, got)) != 0 {
		t.Fatal("changed back", got)
	}
	var audits int
	s.reader.QueryRow("SELECT count(*) FROM audit_events WHERE action='settings.network.save'").Scan(&audits)
	if audits != 3 {
		t.Fatal("saves not audited", audits)
	}
}

// The page names the address a visit came from, so an admin can add their
// reverse proxy without looking it up.
func TestNetworkSettingsShowWhereAVisitCameFrom(t *testing.T) {
	a, _, owner, _, _ := roleReadFixture(t)
	path := "/api/settings/network"
	visit := func(remote string) map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = remote
		r.Header.Set("Authorization", "Bearer "+owner)
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return responseData(t, w)
	}
	check := func(name, remote, from, trust string, https bool) {
		t.Helper()
		got := visit(remote)
		if got["connected_from"] != from || got["proxy_trust"] != trust || got["https_detected"] != https {
			t.Fatal(name, got["connected_from"], got["proxy_trust"], got["https_detected"])
		}
	}
	check("unknown proxy", "172.18.0.1:4000", "172.18.0.1", "no", false)
	check("mapped address", "[::ffff:172.18.0.1]:4000", "172.18.0.1", "no", false)
	check("zone", "[fe80::1%eth0]:4000", "fe80::1", "no", false)
	if w := apiRequest(a, "PATCH", path, owner, networkBody(map[string]any{"trusted_proxies": []string{"172.18.0.0/16"}}), nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	check("saved", "172.18.0.1:4000", "172.18.0.1", "after_restart", false)
	a.TrustedProxies = []netip.Prefix{netip.MustParsePrefix("172.18.0.0/16")}
	// The proxy's own address, not the visitor's it passes on.
	check("trusted", "172.18.0.1:4000", "172.18.0.1", "yes", true)
}

func TestNetworkSettingsRefuseWhatWouldLockPeopleOut(t *testing.T) {
	a, s, owner, member, user := roleReadFixture(t)
	path := "/api/settings/network"
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	for name, tc := range map[string]struct {
		change map[string]any
		status int
		code   string
	}{
		"no port":          {map[string]any{"listen": "0.0.0.0"}, 400, "INVALID_LISTEN"},
		"port zero":        {map[string]any{"listen": "127.0.0.1:0"}, 400, "INVALID_LISTEN"},
		"a name":           {map[string]any{"listen": "example.test:5699"}, 400, "INVALID_LISTEN"},
		"busy port":        {map[string]any{"listen": busy.Addr().String()}, 409, "ADDRESS_UNAVAILABLE"},
		"foreign address":  {map[string]any{"listen": "203.0.113.7:5699"}, 409, "ADDRESS_UNAVAILABLE"},
		"proxy name":       {map[string]any{"trusted_proxies": []string{"proxy"}}, 400, "INVALID_PROXIES"},
		"address path":     {map[string]any{"public_address": "https://example.test/mum"}, 400, "INVALID_URL"},
		"address scheme":   {map[string]any{"public_address": "mum.example.test"}, 400, "INVALID_URL"},
		"address user":     {map[string]any{"public_address": "https://user:pass@example.test"}, 400, "INVALID_URL"},
		"frame path":       {map[string]any{"frame_sites": []string{"https://example.test/page"}}, 400, "INVALID_FRAME_SITES"},
		"frame everything": {map[string]any{"frame_sites": []string{"*"}}, 400, "INVALID_FRAME_SITES"},
		"frame injection":  {map[string]any{"frame_sites": []string{"https://example.test; script-src *"}}, 400, "INVALID_FRAME_SITES"},
		"something else":   {map[string]any{"data_dir": "/tmp"}, 400, "INVALID_BODY"},
	} {
		w := apiRequest(a, "PATCH", path, owner, networkBody(tc.change), nil)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `"`+tc.code+`"`) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "PATCH", path, owner, map[string]any{"listen": "127.0.0.1:5699"}, nil); w.Code != 400 {
		t.Fatal("incomplete settings", w.Code)
	}
	if _, err := os.Stat(filepath.Join(s.dataDir, runtimeConfigFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a refused change was written", err)
	}
	activityExec(t, s, "DELETE FROM admin_privileges WHERE user_uuid=?", user)
	for method, body := range map[string]any{"GET": nil, "PATCH": networkBody(nil)} {
		if w := apiRequest(a, method, path, member, body, nil); w.Code != 403 {
			t.Fatal("ordinary account", method, w.Code)
		}
		if w := apiRequest(a, method, path, "", body, nil); w.Code != 401 {
			t.Fatal("anonymous", method, w.Code)
		}
	}
}

func TestNetworkSettingsSetWhereMUMStarts(t *testing.T) {
	a, s, owner, _, _ := roleReadFixture(t)
	path := "/api/settings/network"
	env := map[string]string{"MUM_LISTEN": "0.0.0.0:5699", "MUM_DOCKER": "true", "MUM_LOG_LEVEL": "warn"}
	a.startup.getenv = func(key string) string { return env[key] }
	running, err := loadRuntimeConfig(s.dataDir, a.startup.getenv, runtimeFlags{})
	if err != nil {
		t.Fatal(err)
	}
	a.startup.running = running
	a.startup.level.Set(slog.LevelWarn)
	got := responseData(t, apiRequest(a, "GET", path, owner, nil, nil))
	fixed, _ := got["fixed_by"].(map[string]any)
	if got["docker"] != true || got["listen"] != "0.0.0.0:5699" || fixed["listen"] != "MUM_LISTEN" || fixed["secure_cookies"] != nil {
		t.Fatal(got)
	}
	if w := apiRequest(a, "PATCH", path, owner, networkBody(map[string]any{"listen": "0.0.0.0:8080"}), nil); w.Code != 409 || !strings.Contains(w.Body.String(), "SETTING_FIXED") {
		t.Fatal("changed a fixed address", w.Code, w.Body.String())
	}
	// The other settings can still be changed, and the file keeps its own address.
	if w := apiRequest(a, "PATCH", path, owner, networkBody(map[string]any{"listen": "0.0.0.0:5699", "trusted_proxies": []string{"172.16.0.0/12"}}), nil); w.Code != 200 || !slices.Equal(restartNeeded(t, responseData(t, w)), []string{"trusted_proxies"}) {
		t.Fatal(w.Code, w.Body.String())
	}
	file, err := readRuntimeConfigFile(filepath.Join(s.dataDir, runtimeConfigFile))
	if err != nil || *file.Listen != "127.0.0.1:5699" || !slices.Equal(file.TrustedProxies, []string{"172.16.0.0/12"}) {
		t.Fatal("file", file, err)
	}
	info := responseData(t, apiRequest(a, "GET", "/api/settings/runtime-info", owner, nil, nil))
	if info["log_level"] != "warn" || info["log_level_fixed_by"] != "MUM_LOG_LEVEL" {
		t.Fatal("log level", info["log_level"], info["log_level_fixed_by"])
	}
	if w := apiRequest(a, "PUT", "/api/settings/log-level", owner, map[string]any{"log_level": "debug"}, nil); w.Code != 409 {
		t.Fatal("changed a fixed log level", w.Code)
	}
}

func TestNetworkSettingsReportAFileWithAMistake(t *testing.T) {
	a, s, owner, _, _ := roleReadFixture(t)
	file := filepath.Join(s.dataDir, runtimeConfigFile)
	mistake := []byte(`{"listen":"0.0.0.0"}`)
	if err := os.WriteFile(file, mistake, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{
		apiRequest(a, "GET", "/api/settings/network", owner, nil, nil).Code,
		apiRequest(a, "PATCH", "/api/settings/network", owner, networkBody(nil), nil).Code,
		apiRequest(a, "PUT", "/api/settings/log-level", owner, map[string]any{"log_level": "debug"}, nil).Code,
	} {
		if w != 409 {
			t.Fatal("status", w)
		}
	}
	if after, _ := os.ReadFile(file); string(after) != string(mistake) {
		t.Fatal("the file was replaced", string(after))
	}
}

func TestFrameSitesDecideWhoCanShowMUM(t *testing.T) {
	a, _, owner, _, _ := roleReadFixture(t)
	w := apiRequest(a, "PATCH", "/api/settings/network", owner, networkBody(map[string]any{"frame_sites": []string{"https://Dashboard.example.test/", "http://192.168.1.20:8080", "https://dashboard.example.test"}}), nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	header := func(a *App) http.Header { return apiRequest(a, "GET", "/api/health", "", nil, nil).Header() }
	h := header(a)
	if h.Get("Content-Security-Policy") != "frame-ancestors https://dashboard.example.test http://192.168.1.20:8080" || h.Get("X-Frame-Options") != "" {
		t.Fatal(h)
	}
	// It is read again when MUM starts.
	if sites := a.frameSites(t.Context()); len(sites) != 2 {
		t.Fatal(sites)
	}
	apiRequest(a, "PATCH", "/api/settings/network", owner, networkBody(nil), nil)
	if h := header(a); h.Get("Content-Security-Policy") != "frame-ancestors 'none'" || h.Get("X-Frame-Options") != "DENY" {
		t.Fatal("turned off", h)
	}
}

func TestLogLevelAppliesAtOnceAndStays(t *testing.T) {
	a, s, owner, _, _ := roleReadFixture(t)
	if w := apiRequest(a, "PUT", "/api/settings/log-level", owner, map[string]any{"log_level": "debug"}, nil); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if a.startup.level.Level() != slog.LevelDebug {
		t.Fatal("not applied")
	}
	next, err := loadRuntimeConfig(s.dataDir, func(string) string { return "" }, runtimeFlags{})
	if err != nil || next.LogLevel != "debug" || next.Listen != "127.0.0.1:5699" {
		t.Fatal(next, err)
	}
	for _, bad := range []string{"", "Debug", "trace"} {
		if w := apiRequest(a, "PUT", "/api/settings/log-level", owner, map[string]any{"log_level": bad}, nil); w.Code != 400 {
			t.Fatal(bad, w.Code)
		}
	}
}

func TestBrowserOpensOnlyAfterANewInstallation(t *testing.T) {
	noEnv := func(string) string { return "" }
	if config, err := loadRuntimeConfig(t.TempDir(), noEnv, runtimeFlags{}); err != nil || !config.OpenBrowser {
		t.Fatal("new installation", config, err)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, runtimeConfigFile), []byte(`{"listen":"127.0.0.1:5699"}`), 0o644)
	if config, err := loadRuntimeConfig(dir, noEnv, runtimeFlags{}); err != nil || config.OpenBrowser {
		t.Fatal("existing installation", config, err)
	}
}

func TestProxyTextKeepsWhatPeopleEnter(t *testing.T) {
	got := proxyTexts([]netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("::1/128")})
	if !slices.Equal(got, []string{"127.0.0.1", "172.16.0.0/12", "::1"}) {
		t.Fatal(got)
	}
}

func TestPortAnswersFindsAnotherProgram(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	_, port, _ := net.SplitHostPort(busy.Addr().String())
	// Every device on the network includes this computer.
	for _, host := range []string{"127.0.0.1", "0.0.0.0", "", "::"} {
		if !portAnswers(host, port) {
			t.Error("not found from", host)
		}
	}
	if portAnswers("127.0.0.1", freePort(t)) {
		t.Error("found a program on a free port")
	}
}
