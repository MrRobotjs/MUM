package tofa

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/server/providers/provider"
)

const metricsFixture = `{"cadence_secs":2,"sampled_at":1796367506678,
 "host":{"arch":"x86_64","cores":20,"physical_cores":14,"deployment":"native","os":"Windows 11 Pro","server_version":"0.14.0","total_ram":34118172672,"uptime_secs":3600},
 "disks":[{"filesystem":"NTFS","categories":["Library"],"total":1000,"used":600,"available":400,"projection":{"bytes_per_day":12.5,"days_until_full":32.0}},
  {"filesystem":"exFAT","mount_point":"/media","categories":[],"total":10,"used":1,"available":9,"projection":{"bytes_per_day":0.0,"days_until_full":null}}],
 "hwaccel":{"active_backend":"qsv","mode":"auto","session_cap":6,"sessions_in_use":1,"detection_complete":true},
 "sessions":{"active":2,"transcodes":1},"history":[]}`

const historyFixture = `{"from":1,"to":2,"tier":"minute","resolution_secs":60,"samples":[
 {"t":1796367500000,"cpu_total":40.5,"cpu_tofa":2.5,"cpu_transcode":20,"cpu_quickview":1,"cpu_fillview":0.5,"cpu_skips":0.25,"gpu_util":12,"mem_used":30,"mem_total":34,"mem_tofa":3,"net_rx":100,"net_tx":2000,"sessions":2,"transcodes":1},
 {"t":1796367560000,"cpu_total":5,"cpu_tofa":0.2,"cpu_transcode":0,"cpu_quickview":null,"cpu_fillview":null,"cpu_skips":null,"mem_used":29,"mem_total":34,"mem_tofa":3,"net_rx":1,"net_tx":2,"sessions":0,"transcodes":0}]}`

const hwaccelFixture = `{"mode":"auto","active_backend":"qsv","devices":[{"id":"gpu0","kind":"intel","name":"Intel UHD 770"},{"id":"gpu1","kind":"nvidia","name":null}],
 "encoders_in_use":[{"output":"h264","kind":"hardware","encoder":"h264_qsv","enabled":true},{"output":"hevc","kind":"hardware","encoder":"hevc_qsv","enabled":false},{"output":"h264","kind":"hardware","encoder":"h264_qsv","enabled":true}]}`

func metricsServer(t *testing.T, history string) *Server {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			http.Error(w, "refused", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/system/metrics":
			w.Write([]byte(metricsFixture))
		case "/api/v1/system/metrics/history":
			if r.URL.Query().Get("from") == "" || r.URL.Query().Get("to") == "" {
				http.Error(w, "range", 400)
				return
			}
			w.Write([]byte(history))
		case "/api/v1/system/hwaccel":
			w.Write([]byte(hwaccelFixture))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	return New(provider.Config{URL: upstream.URL, APIKey: "fixture", Transport: provider.Transport{Client: upstream.Client()}})
}

// Tofa's metrics, history and hardware transcoding state are read into one
// picture of the host.
func TestHostMetricsReadsTofa(t *testing.T) {
	s := metricsServer(t, historyFixture)
	m, err := s.HostMetrics(t.Context(), time.Now().Add(-time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if m.Host.OS != "Windows 11 Pro" || m.Host.Cores != 20 || m.Host.PhysicalCores == nil || *m.Host.PhysicalCores != 14 || m.Host.RAM != 34118172672 || m.Host.Version != "0.14.0" {
		t.Fatalf("host %+v", m.Host)
	}
	if len(m.Disks) != 2 || m.Disks[0].Label != "Disk 1 · NTFS · Library" || m.Disks[1].Label != "/media" || m.Disks[0].DaysUntilFull == nil || *m.Disks[0].DaysUntilFull != 32 || m.Disks[1].DaysUntilFull != nil {
		t.Fatalf("disks %+v", m.Disks)
	}
	a := m.Acceleration
	if a.Backend == nil || *a.Backend != "qsv" || a.SessionCap != 6 || a.SessionsInUse != 1 || strings.Join(a.Devices, ",") != "Intel UHD 770,nvidia" || strings.Join(a.Encoders, ",") != "h264 (h264_qsv)" {
		t.Fatalf("acceleration %+v", a)
	}
	if m.Resolution != 60 || len(m.Samples) != 2 {
		t.Fatal("samples", m.Resolution, len(m.Samples))
	}
	first := m.Samples[0]
	if first.At.UnixMilli() != 1796367500000 || first.CPUTotal != 40.5 || first.CPUPreview == nil || *first.CPUPreview != 1.5 || first.GPU == nil || *first.GPU != 12 || first.NetTx != 2000 || first.Transcodes != 1 {
		t.Fatalf("first sample %+v", first)
	}
}

// Readings Tofa leaves out stay empty rather than failing the read.
func TestHostMetricsOptionalFields(t *testing.T) {
	s := metricsServer(t, historyFixture)
	m, err := s.HostMetrics(t.Context(), time.Now().Add(-time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	second := m.Samples[1]
	if second.CPUPreview != nil || second.CPUSkips != nil || second.GPU != nil {
		t.Fatalf("missing readings filled in %+v", second)
	}
}
