package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

type historyImportRecord struct {
	ID        int64   `json:"id"`
	Source    string  `json:"source"`
	State     string  `json:"state"`
	StartedAt string  `json:"started_at"`
	Finished  *string `json:"finished_at"`
	StartedBy *struct {
		UUID string `json:"uuid"`
		Name string `json:"name"`
	} `json:"started_by"`
	Total           int            `json:"total"`
	Read            int            `json:"read"`
	Added           int            `json:"added"`
	AlreadyStored   int            `json:"already_stored"`
	AlreadyRecorded int            `json:"already_recorded"`
	UnknownAccounts int            `json:"unknown_accounts"`
	Accounts        int            `json:"accounts"`
	Media           map[string]int `json:"media"`
	OldestPlay      *string        `json:"oldest_play"`
	NewestPlay      *string        `json:"newest_play"`
	ErrorCode       *string        `json:"error_code"`
}

func listHistoryImports(t *testing.T, a *App, token string, server int64) []historyImportRecord {
	t.Helper()
	w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/play-history/imports", server), token, nil, nil)
	if w.Code != 200 {
		t.Fatal("list", w.Code, w.Body.String())
	}
	var out struct {
		Data struct {
			Imports []historyImportRecord `json:"imports"`
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Data.Imports
}

// Every run is kept, newest first: who started it, what it read and added,
// the span of the plays it added, how many accounts they belong to and what
// kind of media they are.
func TestPlayHistoryImportsAreListedNewestFirst(t *testing.T) {
	seen := time.Date(2026, 11, 10, 20, 0, 0, 0, time.UTC)
	fake := &fakePlexHistory{failAt: -1, entries: []string{
		plexHistoryEntry("1", "42", "99", seen.AddDate(0, -3, 0)),
		plexHistoryEntry("2", "77", "55", seen.AddDate(0, -1, 0)),
		plexHistoryEntry("3", "42", "56", seen.AddDate(0, -2, 0)),
	}}
	a, s, token, server := plexHistoryFixture(t, fake)
	seedExternalService(t, s, server, "42")
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	if imports := listHistoryImports(t, a, token, server); len(imports) != 0 {
		t.Fatal("before any import", imports)
	}
	if code := startPlexHistory(a, token, server); code != 202 {
		t.Fatal("start", code)
	}
	waitPlexHistory(t, a, token, server)
	fake.mu.Lock()
	fake.entries = append(fake.entries, plexHistoryEntry("4", "42", "7", seen.Add(72*time.Hour)))
	fake.mu.Unlock()
	if code := startPlexHistory(a, token, server); code != 202 {
		t.Fatal("second start", code)
	}
	waitPlexHistory(t, a, token, server)

	imports := listHistoryImports(t, a, token, server)
	if len(imports) != 2 {
		t.Fatal("runs", imports)
	}
	latest, first := imports[0], imports[1]
	if latest.State != "completed" || latest.Source != "server" || latest.Finished == nil || latest.Total != 4 || latest.Read != 4 || latest.Added != 1 || latest.AlreadyStored != 3 ||
		latest.Accounts != 1 || latest.Media["movie"] != 1 || len(latest.Media) != 1 || latest.OldestPlay == nil || *latest.OldestPlay != utcTimestamp(seen.Add(72*time.Hour)) || *latest.NewestPlay != *latest.OldestPlay {
		t.Fatalf("latest %+v", latest)
	}
	if latest.StartedBy == nil || latest.StartedBy.UUID != owner.UUID || latest.StartedBy.Name == "" {
		t.Fatalf("started by %+v", latest.StartedBy)
	}
	if first.Added != 3 || first.UnknownAccounts != 1 || first.Accounts != 2 || first.Media["movie"] != 3 || first.ID >= latest.ID ||
		first.OldestPlay == nil || *first.OldestPlay != utcTimestamp(seen.AddDate(0, -3, 0)) || first.NewestPlay == nil || *first.NewestPlay != utcTimestamp(seen.AddDate(0, -1, 0)) {
		t.Fatalf("first %+v", first)
	}
}

// A failed run is listed with its reason and what it added before failing.
func TestPlayHistoryImportFailureIsListed(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	fake := &fakePlexHistory{failAt: 2, entries: []string{
		plexHistoryEntry("1", "42", "1", now.AddDate(0, -1, 0)),
		plexHistoryEntry("2", "42", "2", now.AddDate(0, -1, 1)),
		plexHistoryEntry("3", "42", "3", now.AddDate(0, -1, 2)),
	}}
	a, _, token, server := plexHistoryFixture(t, fake)
	if code := startPlexHistory(a, token, server); code != 202 {
		t.Fatal("start", code)
	}
	waitPlexHistory(t, a, token, server)
	imports := listHistoryImports(t, a, token, server)
	if len(imports) != 1 || imports[0].State != "failed" || imports[0].ErrorCode == nil || *imports[0].ErrorCode != "server_read_failed" || imports[0].Added != 2 {
		t.Fatalf("failed run %+v", imports)
	}
}

// Only administrators see the list; an unknown server is not found.
func TestPlayHistoryImportsListAuthority(t *testing.T) {
	a, s, token, server := plexHistoryFixture(t, &fakePlexHistory{failAt: -1})
	owner, err := s.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := hashPassword("a-strong-member-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(t.Context(), owner.UUID, "viewer", hash, false); err != nil {
		t.Fatal(err)
	}
	w := apiRequest(a, "POST", "/api/auth/login", "", map[string]any{"username": "viewer", "password": "a-strong-member-password"}, nil)
	viewer := responseData(t, w)["access_token"].(string)
	if w := apiRequest(a, "GET", fmt.Sprintf("/api/servers/%d/play-history/imports", server), viewer, nil, nil); w.Code != 403 {
		t.Fatal("a viewer read the imports", w.Code)
	}
	if w := apiRequest(a, "GET", "/api/servers/9999/play-history/imports", token, nil, nil); w.Code != 404 {
		t.Fatal("unknown server", w.Code)
	}
}

// A run going when MUM stopped is listed as stopped after the restart.
func TestPlayHistoryImportLogStoppedOnRestart(t *testing.T) {
	a, s, token, server := plexHistoryFixture(t, &fakePlexHistory{failAt: -1})
	started := utcTimestamp(time.Now())
	activityExec(t, s, "INSERT INTO history_import_runs(server_id,state,started_at) VALUES(?,'running',?)", server, started)
	activityExec(t, s, "INSERT INTO history_import_log(server_id,source,state,started_at) VALUES(?,'server','running',?)", server, started)
	if err := recoverHistoryImports(t.Context(), s); err != nil {
		t.Fatal(err)
	}
	imports := listHistoryImports(t, a, token, server)
	if len(imports) != 1 || imports[0].State != "stopped" || imports[0].Finished == nil || imports[0].ErrorCode == nil || *imports[0].ErrorCode != "interrupted" {
		t.Fatalf("recovered %+v", imports)
	}
}
