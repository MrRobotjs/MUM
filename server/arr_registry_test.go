package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"app/server/arrapps/arrapp"
	"app/server/arrapps/sonarr"
)

// Every call an app module makes must fail, without showing the API key, when
// the app answers with an error or with something unreadable.
func TestArrModuleConformance(t *testing.T) {
	const key = "conformance-secret-key"
	want := arrapp.Request{TMDBID: 1, TVDBID: 1, AlbumID: "x", MetadataProfile: 1, Seasons: []int{1}}
	calls := func(client arrClient) map[string]func(context.Context) error {
		out := map[string]func(context.Context) error{
			"Status":    func(ctx context.Context) error { _, err := client.Status(ctx); return err },
			"Inspect":   func(ctx context.Context) error { _, err := client.Inspect(ctx); return err },
			"QueueSize": func(ctx context.Context) error { _, err := client.QueueSize(ctx); return err },
			"Queue":     func(ctx context.Context) error { _, _, err := client.Queue(ctx); return err },
			"Wanted":    func(ctx context.Context) error { _, err := client.Wanted(ctx, "missing", 1, true); return err },
			"WantedAll": func(ctx context.Context) error { _, _, err := client.WantedAll(ctx, "cutoff"); return err },
		}
		if app, ok := client.(libraryUpgrades); ok {
			out["Upgrades"] = func(ctx context.Context) error { _, err := app.Upgrades(ctx); return err }
		}
		if app, ok := client.(seriesUpgrades); ok {
			out["MonitoredSeries"] = func(ctx context.Context) error { _, err := app.MonitoredSeries(ctx); return err }
			out["Episodes"] = func(ctx context.Context) error { _, err := app.Episodes(ctx, sonarr.Series{ID: 1}); return err }
		}
		if app, ok := client.(arrLookup); ok {
			out["Lookup"] = func(ctx context.Context) error { _, err := app.Lookup(ctx, "x"); return err }
		}
		if app, ok := client.(arrRequests); ok {
			out["Find"] = func(ctx context.Context) error { _, err := app.Find(ctx, want); return err }
			out["Describe"] = func(ctx context.Context) error { _, err := app.Describe(ctx, want); return err }
			out["RequesterTag"] = func(ctx context.Context) error { _, err := app.RequesterTag(ctx, "x"); return err }
			out["Add"] = func(ctx context.Context) error { _, err := app.Add(ctx, arrapp.Record{}); return err }
			out["Monitor"] = func(ctx context.Context) error { return app.Monitor(ctx, 1, want) }
			out["HasFiles"] = func(ctx context.Context) error { _, err := app.HasFiles(ctx, 1, []int{1}); return err }
			out["Missing"] = func(ctx context.Context) error { _, err := app.Missing(ctx, 1, "x", []int{1}); return err }
		}
		return out
	}
	for name, answer := range map[string]http.HandlerFunc{
		"HTTP 500": func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "failed for "+r.Header.Get("X-Api-Key"), 500)
		},
		"unreadable": func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"broken`)) },
	} {
		server := httptest.NewServer(answer)
		t.Cleanup(server.Close)
		for _, m := range arrModules {
			client, err := newArrClient(m.Definition.ID, server.URL, key, server.Client())
			if err != nil {
				t.Fatal(m.Definition.ID, err)
			}
			for call, run := range calls(client) {
				err := run(t.Context())
				if err == nil {
					t.Errorf("%s %s: %s succeeded", m.Definition.ID, name, call)
				} else if strings.Contains(err.Error()+m.Definition.Message(err), key) {
					t.Errorf("%s %s: %s shows the API key", m.Definition.ID, name, call)
				}
			}
			if name == "HTTP 500" && (client.RemoveDownload(t.Context(), 1, false) == nil || client.Search(t.Context(), arrapp.Search{}) == nil) {
				t.Errorf("%s: a refused change was reported as done", m.Definition.ID)
			}
		}
	}
}

func TestRegisteredArrModulesAreWiredEverywhere(t *testing.T) {
	a, _ := testApp(t)
	frontend, err := os.ReadFile("../frontend/src/lib/arrApps.ts")
	if err != nil {
		t.Fatal(err)
	}
	media := map[string]bool{}
	for _, m := range arrModules {
		d := m.Definition
		if d.ID == "" || d.Name == "" || d.MinimumMajor < 1 || d.APIPath == "" || d.WantedSort == "" || d.ReadWanted == nil {
			t.Errorf("%s: incomplete definition", d.ID)
		}
		client, err := newArrClient(d.ID, "http://localhost", "key", nil)
		if err != nil {
			t.Fatal(d.ID, err)
		}
		_, requests := client.(arrRequests)
		if requests != (d.MediaType != "") || media[d.MediaType] && d.MediaType != "" {
			t.Errorf("%s: its media type and its request methods don't agree, or another app has the same type", d.ID)
		}
		media[d.MediaType] = true
		_, whole := client.(libraryUpgrades)
		_, series := client.(seriesUpgrades)
		if whole == series {
			t.Errorf("%s: needs one way to find upgrades", d.ID)
		}
		var table string
		if err := a.store.reader.QueryRowContext(t.Context(), "SELECT sql FROM sqlite_master WHERE name='arr_apps'").Scan(&table); err != nil || !strings.Contains(table, "'"+d.ID+"'") {
			t.Errorf("%s: the arr_apps table doesn't accept it (%v)", d.ID, err)
		}
		if !strings.Contains(string(frontend), "'"+d.ID+"'") {
			t.Errorf("%s: missing from ARR_KINDS in arrApps.ts", d.ID)
		}
	}
	if _, err := newArrClient("other", "http://localhost", "key", nil); !errors.Is(err, arrapp.ErrInput) {
		t.Error("an unknown kind was accepted", err)
	}
}
