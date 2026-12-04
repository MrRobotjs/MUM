package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func tofaMetricsFixture(t *testing.T, refuse bool) *httptest.Server {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if refuse || r.Header.Get("Authorization") != "Bearer fixture-secret" {
			http.Error(w, "upstream secret detail", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/system/metrics":
			fmt.Fprint(w, `{"host":{"os":"Linux","arch":"x86_64","cores":8,"deployment":"docker","server_version":"0.14.0","total_ram":1000,"uptime_secs":60},
			 "disks":[{"filesystem":"ext4","categories":["Library"],"total":100,"used":40,"available":60,"projection":{"bytes_per_day":1.5,"days_until_full":40}}],
			 "hwaccel":{"active_backend":null,"mode":"off","session_cap":0,"sessions_in_use":0}}`)
		case "/api/v1/system/metrics/history":
			fmt.Fprint(w, `{"resolution_secs":2,"samples":[{"t":1796367500000,"cpu_total":12.5,"cpu_tofa":1,"cpu_transcode":0,"cpu_quickview":null,"cpu_fillview":null,"cpu_skips":null,"mem_used":500,"mem_total":1000,"mem_tofa":50,"net_rx":10,"net_tx":20,"sessions":1,"transcodes":0}]}`)
		case "/api/v1/system/hwaccel":
			fmt.Fprint(w, `{"devices":[],"encoders_in_use":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	return upstream
}

// A Tofa server's host metrics: the machine, its disks, hardware transcoding
// and samples for the range.
func TestHostMetricsReported(t *testing.T) {
	upstream := tofaMetricsFixture(t, false)
	a, _ := testApp(t)
	a.ProviderHTTP = upstream.Client()
	token, _ := bootstrapOwner(t, a)
	server := createManagedServer(t, a, token, "tofa", upstream.URL)
	w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/statistics/host?range=24h", server), token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	data := responseData(t, w)
	host := data["host"].(map[string]any)
	samples := data["samples"].([]any)
	disks := data["disks"].([]any)
	acc := data["acceleration"].(map[string]any)
	if data["range"] != "24h" || host["os"] != "Linux" || host["cores"] != float64(8) || len(samples) != 1 || len(disks) != 1 {
		t.Fatalf("metrics %v", data)
	}
	if s := samples[0].(map[string]any); s["cpu_total"] != 12.5 || s["cpu_preview"] != nil || s["gpu"] != nil || s["sessions"] != float64(1) {
		t.Fatalf("sample %v", s)
	}
	if acc["backend"] != nil || len(acc["devices"].([]any)) != 0 {
		t.Fatalf("acceleration %v", acc)
	}
	if strings.Contains(w.Body.String(), "fixture-secret") || strings.Contains(w.Body.String(), upstream.URL) {
		t.Fatal("response leaked the server's key or address")
	}
	if w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/statistics/host?range=1y", server), token, nil, nil); w.Code != 400 {
		t.Fatal("bad range", w.Code)
	}
}

// When Tofa doesn't answer, the page is told so without Tofa's own text.
func TestHostMetricsUnavailable(t *testing.T) {
	upstream := tofaMetricsFixture(t, true)
	a, _ := testApp(t)
	a.ProviderHTTP = upstream.Client()
	token, _ := bootstrapOwner(t, a)
	server := createManagedServer(t, a, token, "tofa", upstream.URL)
	w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/statistics/host", server), token, nil, nil)
	if w.Code != 502 || strings.Contains(w.Body.String(), "upstream secret detail") {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Servers without host metrics are refused before anything is read.
func TestHostMetricsUnsupported(t *testing.T) {
	a, _ := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	if w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/statistics/host", server), token, nil, nil); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// Only administrators read host metrics.
func TestHostMetricsAdminOnly(t *testing.T) {
	upstream := tofaMetricsFixture(t, false)
	a, s := testApp(t)
	a.ProviderHTTP = upstream.Client()
	token, _ := bootstrapOwner(t, a)
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	server := createManagedServer(t, a, token, "tofa", upstream.URL)
	member, err := s.CreateAccount(t.Context(), owner.UUID, "metrics-member", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	memberToken := issueOriginSession(t, s, member, sessionOrigin{Kind: "password"}).Access
	if w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/statistics/host", server), memberToken, nil, nil); w.Code != 403 {
		t.Fatal(w.Code)
	}
}
