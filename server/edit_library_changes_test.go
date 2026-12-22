package main

import (
	"database/sql"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// seedLibraryAccounts stores a Kavita server with libraries "1" and "2" and
// one account per entry, holding the given libraries; keeps marks an account
// MUM keeps on every library.
func seedLibraryAccounts(t *testing.T, s *Store, accounts []struct {
	libraries string
	keeps     bool
}) (int64, []string) {
	t.Helper()
	r, err := s.writer.Exec(`INSERT INTO media_servers(server_nickname,service_type,url) VALUES('Kavita++','kavita','http://kavita.invalid')`)
	if err != nil {
		t.Fatal(err)
	}
	server, _ := r.LastInsertId()
	uuids := []string{}
	now := utcTimestamp(time.Now())
	err = s.write(t.Context(), func(tx *sql.Tx) error {
		for _, id := range []string{"1", "2"} {
			if _, err := tx.Exec(`INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,?,?)`, server, id, "Library "+id); err != nil {
				return err
			}
		}
		for i, account := range accounts {
			uuid := newUUID()
			if _, err := tx.Exec(`INSERT INTO identities(uuid,kind) VALUES(?,'service')`, uuid); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,allowed_library_ids,keeps_all_libraries,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)`, uuid, server, 100+i, "Reader", account.libraries, account.keeps, now, now); err != nil {
				return err
			}
			uuids = append(uuids, uuid)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return server, uuids
}

// An add/remove edit changes only the named libraries and keeps the rest of
// each account's own grant, so a library only some of the accounts hold is
// not taken from them.
func TestLibraryChangesKeepEachAccountsOtherLibraries(t *testing.T) {
	_, s := testApp(t)
	server, uuids := seedLibraryAccounts(t, s, []struct {
		libraries string
		keeps     bool
	}{{`["1","2"]`, false}, {`["2"]`, false}, {`[]`, true}})
	grant := func(op editOperationInput, uuid string) (bool, []string) {
		t.Helper()
		tx, err := s.reader.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		all, ids, err := editLibraryGrant(t.Context(), tx, op, editTarget{UUID: uuid, ServerID: server})
		if err != nil {
			t.Fatal(err)
		}
		return all, ids
	}
	remove := editOperationInput{Action: "update_libraries", RemoveLibraryIDs: []string{"2"}}
	for i, want := range [][]string{{"1"}, {}, {"1"}} {
		if all, ids := grant(remove, uuids[i]); all || !slices.Equal(ids, want) {
			t.Fatalf("removing library 2 from account %d gave all=%v %v, want %v", i, all, ids, want)
		}
	}
	add := editOperationInput{Action: "update_libraries", AddLibraryIDs: []string{"1"}}
	for i, want := range [][]string{{"1", "2"}, {"1", "2"}} {
		if all, ids := grant(add, uuids[i]); all || !slices.Equal(ids, want) {
			t.Fatalf("adding library 1 to account %d gave all=%v %v, want %v", i, all, ids, want)
		}
	}
	// An account on every library loses nothing by an addition, so it stays on
	// all of them, including libraries added later.
	if all, ids := grant(add, uuids[2]); !all || len(ids) != 0 {
		t.Fatalf("adding to an all-libraries account gave all=%v %v", all, ids)
	}
	// A list edit still gives every account the same libraries.
	if all, ids := grant(editOperationInput{Action: "update_libraries", LibraryIDs: []string{"2"}}, uuids[0]); all || !slices.Equal(ids, []string{"2"}) {
		t.Fatalf("list edit gave all=%v %v", all, ids)
	}
}

func TestLibraryChangesAreValidatedApart(t *testing.T) {
	for _, op := range []editOperationInput{
		{Action: "update_libraries", AddLibraryIDs: []string{"1"}, RemoveLibraryIDs: []string{"1"}},
		{Action: "update_libraries", AddLibraryIDs: []string{"1"}, LibraryIDs: []string{"2"}},
		{Action: "update_libraries", RemoveLibraryIDs: []string{"1"}, HasAllLibraries: true},
		{Action: "update_libraries", AddLibraryIDs: []string{"1", "1"}},
		{Action: "set_expiration", AddLibraryIDs: []string{"1"}},
	} {
		if validEditInput(op) {
			t.Fatalf("accepted %+v", op)
		}
	}
	if !validEditInput(editOperationInput{Action: "update_libraries", AddLibraryIDs: []string{"1"}, RemoveLibraryIDs: []string{"2"}}) {
		t.Fatal("refused an add and a remove together")
	}
}

// Through the API: removing one library from a Kavita account that holds two
// leaves it the other one, on Kavita and in MUM.
func TestLibraryRemovalKeepsTheOtherLibraryOnKavita(t *testing.T) {
	a, s := testApp(t)
	f := newKavitaProvisionFixture(t, "")
	f.confirmed, f.name = true, "Reader"
	f.roles = []string{"Pleb", "Login"}
	f.libraries = []int64{1, 2}
	f.catalogue = `[{"id":1,"name":"Comics","type":2},{"id":2,"name":"Books","type":2}]`
	a.ProviderHTTP = f.server.Client()
	token, _ := bootstrapOwner(t, a)
	server, uuid := seedKeptKavita(t, s, f.server.URL, false, `["1","2"]`)
	activityExec(t, s, "INSERT INTO media_libraries(server_id,external_id,name) VALUES(?,'1','Comics')", server)
	activityExec(t, s, "UPDATE media_servers SET api_key='fixture-secret' WHERE id=?", server)
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='kavita'")
	w := apiRequest(a, "POST", "/api/users/edit/prepare", token, map[string]any{"request_id": newUUID(), "user_uuids": []string{uuid}, "operation": map[string]any{"action": "update_libraries", "remove_library_ids": []string{"2"}}}, nil)
	var prepared struct{ Data editReceipt }
	if err := json.Unmarshal(w.Body.Bytes(), &prepared); err != nil || w.Code != 201 || prepared.Data.Summary["pending"] != 1 {
		t.Fatalf("prepare %d %s", w.Code, w.Body.String())
	}
	w = apiRequest(a, "POST", "/api/edit-operations/"+prepared.Data.ID+"/execute", token, map[string]any{"revision": prepared.Data.Revision, "acknowledge_effects": true}, nil)
	if w.Code != 202 {
		t.Fatalf("execute %d %s", w.Code, w.Body.String())
	}
	if result := waitEdit(t, a, token, prepared.Data.ID); result.Summary["updated"] != 1 {
		t.Fatalf("edit result %+v", result)
	}
	var libraries string
	if err := s.reader.QueryRow(`SELECT allowed_library_ids FROM service_accounts WHERE uuid=?`, uuid).Scan(&libraries); err != nil {
		t.Fatal(err)
	}
	if libraries != `["1"]` || !slices.Equal(f.libraries, []int64{1}) {
		t.Fatalf("after removing library 2: MUM %s, Kavita %v", libraries, f.libraries)
	}
}
