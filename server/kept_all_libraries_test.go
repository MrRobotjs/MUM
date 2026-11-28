package main

import (
	"database/sql"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"app/server/providers/kavita"
)

// seedKeptKavita stores a Kavita server with the fixture's library "2" and one
// account (remote ID 17, "Reader") holding the given libraries.
func seedKeptKavita(t *testing.T, s *Store, url string, keeps bool, libraries string) (int64, string) {
	t.Helper()
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url) VALUES('Kavita++','kavita',?)`, url)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	uuid := newUUID()
	now := utcTimestamp(time.Now())
	err = s.write(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,'2','Books')`, server); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO identities(uuid,kind) VALUES(?,'service')`, uuid); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,allowed_library_ids,keeps_all_libraries,created_at,updated_at) VALUES(?,?,'17','Reader',?,?,?,?)`, uuid, server, libraries, keeps, now, now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return server, uuid
}

func TestKeepAllLibrariesAddsNewLibrary(t *testing.T) {
	a, s := testApp(t)
	f := newKavitaProvisionFixture(t, "")
	f.confirmed, f.name = true, "Reader"
	f.roles = []string{"Pleb", "Login", "Bookmark"}
	f.libraries = []int64{}
	f.age = kavita.AgeRestriction{AgeRating: 12}
	a.ProviderHTTP = f.server.Client()
	server, uuid := seedKeptKavita(t, s, f.server.URL, true, `[]`)

	log := &refreshLog{}
	a.keepAllLibraries(t.Context(), ManagedServer{ID: server, Type: "kavita", URL: f.server.URL, apiKey: "fixture-secret"}, "", log)

	if !slices.Equal(f.libraries, []int64{2}) || !slices.Contains(f.roles, "Bookmark") || !slices.Contains(f.roles, "Login") || f.age.AgeRating != 12 {
		t.Fatalf("Kavita account after keeping all libraries: libraries %v roles %v age %v", f.libraries, f.roles, f.age)
	}
	var stored string
	if err := s.reader.QueryRow(`SELECT allowed_library_ids FROM service_accounts WHERE uuid=?`, uuid).Scan(&stored); err != nil || stored != `["2"]` {
		t.Fatalf("stored libraries %q, %v", stored, err)
	}
	if len(log.entries) != 1 || log.entries[0].Level != refreshLogSuccess || log.warned {
		t.Fatalf("refresh log: %+v", log.entries)
	}
	if countRows(t, s, `SELECT count(*) FROM audit_events WHERE action='service.libraries.keep_all'`) != 1 {
		t.Fatal("the change was not audited")
	}

	// Once the account has every library, a later refresh changes nothing.
	updates := f.updates
	a.keepAllLibraries(t.Context(), ManagedServer{ID: server, Type: "kavita", URL: f.server.URL, apiKey: "fixture-secret"}, "", &refreshLog{})
	if f.updates != updates {
		t.Fatal("an account already on every library was written again")
	}
}

func TestKeepAllLibrariesLeavesSelectedAccounts(t *testing.T) {
	a, s := testApp(t)
	f := newKavitaProvisionFixture(t, "")
	f.confirmed, f.name = true, "Reader"
	f.roles = []string{"Pleb", "Login"}
	f.libraries = []int64{}
	a.ProviderHTTP = f.server.Client()
	server, _ := seedKeptKavita(t, s, f.server.URL, false, `[]`)
	a.keepAllLibraries(t.Context(), ManagedServer{ID: server, Type: "kavita", URL: f.server.URL, apiKey: "fixture-secret"}, "", &refreshLog{})
	if f.updates != 0 || len(f.libraries) != 0 {
		t.Fatal("an account with selected libraries was given a new one")
	}
}

func TestKeepAllLibrariesReportsChangedAccount(t *testing.T) {
	a, s := testApp(t)
	f := newKavitaProvisionFixture(t, "")
	f.confirmed, f.name = true, "Reader"
	f.roles = []string{"Pleb", "Login"}
	f.libraries = []int64{}
	a.ProviderHTTP = f.server.Client()
	server, uuid := seedKeptKavita(t, s, f.server.URL, true, `[]`)
	// The account is renamed on the server: it no longer matches the record.
	f.name = "Someone"
	log := &refreshLog{}
	a.keepAllLibraries(t.Context(), ManagedServer{ID: server, Type: "kavita", URL: f.server.URL, apiKey: "fixture-secret"}, "", log)
	if f.updates != 0 || !log.warned {
		t.Fatalf("a changed account was written or not reported: updates %d, log %+v", f.updates, log.entries)
	}
	var stored string
	if err := s.reader.QueryRow(`SELECT allowed_library_ids FROM service_accounts WHERE uuid=?`, uuid).Scan(&stored); err != nil || stored != `[]` {
		t.Fatalf("stored libraries %q, %v", stored, err)
	}
}

func TestReleaseKeptAllLibraries(t *testing.T) {
	_, s := testApp(t)
	server, uuid := seedKeptKavita(t, s, "http://example.invalid", true, `["2"]`)
	activityExec(t, s, `INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,'3','Comics')`, server)
	kept := func() bool {
		var keeps bool
		if err := s.reader.QueryRow(`SELECT keeps_all_libraries FROM service_accounts WHERE uuid=?`, uuid).Scan(&keeps); err != nil {
			t.Fatal(err)
		}
		return keeps
	}
	release := func(before string, observed []string) {
		t.Helper()
		err := s.write(t.Context(), func(tx *sql.Tx) error {
			return releaseKeptAllLibraries(t.Context(), tx, server, uuid, sql.NullString{String: before, Valid: true}, observed)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// A new library the account doesn't have yet, or a library deleted from
	// the server, keeps the mark.
	release(`["2"]`, []string{"2"})
	release(`["2","9"]`, []string{"2"})
	if !kept() {
		t.Fatal("mark cleared without a library being taken away")
	}
	// A library it held, still on the server, was taken away on the server.
	release(`["2","3"]`, []string{"2"})
	if kept() {
		t.Fatal("mark kept after a library was taken away on the server")
	}
}

func TestKeptAccountsReadAsAllLibraries(t *testing.T) {
	_, s := testApp(t)
	_, uuid := seedKeptKavita(t, s, "http://example.invalid", true, `["2"]`)
	var all bool
	if err := s.reader.QueryRow(`SELECT coalesce(json_extract(`+accountSettingsSQL+`,'$.all_libraries'),0) FROM service_accounts a WHERE a.uuid=?`, uuid).Scan(&all); err != nil || !all {
		t.Fatalf("kept account read as all libraries = %v, %v", all, err)
	}
}

func TestEditAllLibrariesOnKavitaKeepsAccountOnAll(t *testing.T) {
	a, s := testApp(t)
	f := newKavitaProvisionFixture(t, "")
	f.confirmed, f.name = true, "Reader"
	f.roles = []string{"Pleb", "Login"}
	f.libraries = []int64{}
	a.ProviderHTTP = f.server.Client()
	token, _ := bootstrapOwner(t, a)
	server, uuid := seedKeptKavita(t, s, f.server.URL, false, `[]`)
	activityExec(t, s, "UPDATE media_servers SET api_key='fixture-secret' WHERE id=?", server)
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='kavita'")
	edit := func(op map[string]any) {
		t.Helper()
		w := apiRequest(a, "POST", "/api/users/edit/prepare", token, map[string]any{"request_id": newUUID(), "user_uuids": []string{uuid}, "operation": op}, nil)
		var prepared struct{ Data editReceipt }
		if err := json.Unmarshal(w.Body.Bytes(), &prepared); err != nil || w.Code != 201 || prepared.Data.Summary["pending"] != 1 {
			t.Fatalf("prepare %d %s", w.Code, w.Body.String())
		}
		w = apiRequest(a, "POST", "/api/edit-operations/"+prepared.Data.ID+"/execute", token, map[string]any{"revision": prepared.Data.Revision, "acknowledge_effects": true}, nil)
		if w.Code != 202 {
			t.Fatalf("execute %d %s", w.Code, w.Body.String())
		}
		if result := waitEdit(t, a, token, prepared.Data.ID); result.Summary["updated"]+result.Summary["unchanged"] != 1 {
			t.Fatalf("edit result %+v", result)
		}
	}
	stored := func() (keeps bool, libraries string, all bool) {
		t.Helper()
		if err := s.reader.QueryRow(`SELECT keeps_all_libraries,allowed_library_ids,coalesce(json_extract(service_settings,'$.all_libraries'),0) FROM service_accounts WHERE uuid=?`, uuid).Scan(&keeps, &libraries, &all); err != nil {
			t.Fatal(err)
		}
		return
	}

	edit(map[string]any{"action": "update_libraries", "has_all_libraries": true})
	if keeps, libraries, all := stored(); !keeps || libraries != `["2"]` || all || !slices.Equal(f.libraries, []int64{2}) {
		t.Fatalf("after all libraries: keeps %v, libraries %s, all %v, on Kavita %v", keeps, libraries, all, f.libraries)
	}
	// Choosing libraries one by one ends it, even when the choice is every library.
	edit(map[string]any{"action": "update_libraries", "library_ids": []string{"2"}})
	if keeps, _, _ := stored(); keeps {
		t.Fatal("a selection kept the account on all libraries")
	}
}

// A Kavita account shows all libraries only when it was given all libraries,
// not when it holds every library one by one; the list shows what it holds,
// leaving out libraries the server no longer has.
func TestUserDetailShowsAllLibrariesOnlyWhenGiven(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	server, uuid := seedKeptKavita(t, s, "http://example.invalid", false, `["2"]`)
	activityExec(t, s, `INSERT INTO media_libraries(server_id,external_id,name,is_available) VALUES(?,'3','Removed',0)`, server)
	read := func() (all bool, libraries []string) {
		t.Helper()
		w := apiRequest(a, "GET", "/api/users/"+uuid, token, nil, nil)
		var out struct {
			Data struct {
				All       bool     `json:"has_all_libraries"`
				Libraries []string `json:"libraries"`
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
			t.Fatalf("read %d %s", w.Code, w.Body.String())
		}
		return out.Data.All, out.Data.Libraries
	}
	if all, libraries := read(); all || !slices.Equal(libraries, []string{"Books"}) {
		t.Fatalf("every library one by one: all %v, libraries %v", all, libraries)
	}
	activityExec(t, s, `UPDATE service_accounts SET keeps_all_libraries=1 WHERE uuid=?`, uuid)
	if all, libraries := read(); !all || !slices.Equal(libraries, []string{"Books"}) {
		t.Fatalf("given all libraries: all %v, libraries %v", all, libraries)
	}
}
