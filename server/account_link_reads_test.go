package main

import (
	"database/sql"
	"strings"
	"testing"
)

func TestAccountLinkSelectorSnapshotAndInactiveTarget(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	target, err := s.CreateAccount(t.Context(), owner.UUID, "selector-target", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	server := seedServer(t, s)
	linked, available, other, inactive, delegate := seedService(t, s, server), seedService(t, s, server), seedService(t, s, server), seedService(t, s, server), seedService(t, s, server)
	if err = s.LinkServiceAccounts(t.Context(), owner.UUID, target, []string{linked}); err != nil {
		t.Fatal(err)
	}
	if err = s.LinkServiceAccounts(t.Context(), owner.UUID, owner.UUID, []string{other}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.Exec("UPDATE service_accounts SET is_active=0 WHERE uuid=?", inactive); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.Exec("INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'delegate','2026-01-01T00:00:00Z')", target, delegate); err != nil {
		t.Fatal(err)
	}
	path := "/api/account-links/" + target + "/accounts"
	w := apiRequest(a, "GET", path, token, nil, nil)
	p := responseData(t, w)
	if p["actor_uuid"] != owner.UUID || p["user_uuid"] != target || p["can_link"] != true || p["can_unlink"] != true {
		t.Fatal(p)
	}
	if rows := p["linked_accounts"].([]any); len(rows) != 1 || rows[0].(map[string]any)["uuid"] != linked {
		t.Fatal(rows)
	}
	// Unowned accounts are linkable; accounts another MUM account owns are
	// listed with their owner so they can be moved. Inactive and delegated
	// accounts are not offered.
	offered := map[string]map[string]any{}
	for _, row := range p["available_accounts"].([]any) {
		offered[row.(map[string]any)["uuid"].(string)] = row.(map[string]any)
	}
	if len(offered) != 2 || offered[available] == nil || offered[available]["owner_uuid"] != nil || offered[other] == nil || offered[other]["owner_uuid"] != owner.UUID {
		t.Fatal(offered)
	}
	for _, secret := range []string{"external_user_id", "password_hash", "api_key", "user_raw_data"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("private projection", secret)
		}
	}
	pair := responseData(t, apiRequest(a, "GET", "/api/account-links/"+target+"/"+linked, token, nil, nil))
	for _, key := range []string{"role_revision", "link_revision", "profile_revision"} {
		if p[key] != pair[key] {
			t.Fatal("revision mismatch", key)
		}
	}
	if _, err = s.writer.Exec("UPDATE user_accounts SET is_active=0 WHERE uuid=?", target); err != nil {
		t.Fatal(err)
	}
	p = responseData(t, apiRequest(a, "GET", path, token, nil, nil))
	if p["can_link"] != false || len(p["available_accounts"].([]any)) != 0 || len(p["linked_accounts"].([]any)) != 1 {
		t.Fatal(p)
	}
}

func TestAccountLinkSelectorAuthorityAndBounds(t *testing.T) {
	a, s, ownerToken, token, actor := roleReadFixture(t)
	owner, _ := s.Authenticate(t.Context(), ownerToken)
	target, err := s.CreateAccount(t.Context(), owner.UUID, "bounded-selector", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	path := func(user string) string { return "/api/account-links/" + user + "/accounts" }
	responseData(t, apiRequest(a, "GET", path(target), token, nil, nil))
	for _, user := range []string{actor, owner.UUID} {
		if w := apiRequest(a, "GET", path(user), token, nil, nil); w.Code != 403 {
			t.Fatal("hierarchy", w.Code)
		}
	}
	if w := apiRequest(a, "GET", path(target), "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := apiRequest(a, "GET", path(target)+"?page=1", token, nil, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	server := seedServer(t, s)
	err = s.write(t.Context(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`WITH RECURSIVE n(x) AS (VALUES(1) UNION ALL SELECT x+1 FROM n WHERE x<1001)
   INSERT INTO identities(uuid,kind) SELECT printf('00000000-0000-0000-0000-%012d',x),'service' FROM n`); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO service_accounts(uuid,server_id,external_user_id,created_at,updated_at)
   SELECT uuid,?,uuid,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z' FROM identities WHERE kind='service'`, server)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "GET", path(target), token, nil, nil); w.Code != 409 {
		t.Fatal("truncated selector admitted", w.Code, w.Body.String())
	}
}

func TestAccountsListShowsWhoOwnsEachAccount(t *testing.T) {
	a, s, ownerToken, token, actor := roleReadFixture(t)
	owner, _ := s.Authenticate(t.Context(), ownerToken)
	from, err := s.CreateAccount(t.Context(), owner.UUID, "owns-one", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.CreateAccount(t.Context(), owner.UUID, "list-target", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	server := seedServer(t, s)
	movable, protected := seedService(t, s, server), seedService(t, s, server)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026'),(?,?,'owner','2026')", from, movable, actor, protected)
	p := responseData(t, apiRequest(a, "GET", "/api/account-links/"+target+"/accounts", token, nil, nil))
	rows := map[string]map[string]any{}
	for _, row := range p["available_accounts"].([]any) {
		rows[row.(map[string]any)["uuid"].(string)] = row.(map[string]any)
	}
	if r := rows[movable]; r == nil || r["owner_uuid"] != from || r["owner_name"] != "owns-one" || r["can_move"] != true {
		t.Fatal(rows)
	}
	// The delegated administrator's own account is listed but cannot be moved by them.
	if r := rows[protected]; r == nil || r["owner_uuid"] != actor || r["can_move"] != false {
		t.Fatal(rows)
	}
}

// An account created by media server sign-in has no MUM username; it is
// named after the server account it owns, in the list and in the leftover.
func TestAccountWithoutUsernameIsNamedAfterItsServerAccount(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	from, err := s.CreateAccount(t.Context(), owner.UUID, "signed-in", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	target, err := s.CreateAccount(t.Context(), owner.UUID, "list-target", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	server := seedServer(t, s)
	named, movable := seedService(t, s, server), seedService(t, s, server)
	activityExec(t, s, "UPDATE user_accounts SET local_username=NULL WHERE uuid=?", from)
	activityExec(t, s, "UPDATE service_accounts SET external_username='plex-name' WHERE uuid=?", named)
	activityExec(t, s, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner','2026-01-01'),(?,?,'owner','2026-01-02')", from, named, from, movable)
	p := responseData(t, apiRequest(a, "GET", "/api/account-links/"+target+"/accounts", token, nil, nil))
	found := false
	for _, row := range p["available_accounts"].([]any) {
		if r := row.(map[string]any); r["uuid"] == movable {
			found = r["owner_name"] == "plex-name"
		}
	}
	if !found {
		t.Fatal("owner without a username is not named", p["available_accounts"])
	}
	if l := responseData(t, apiRequest(a, "GET", "/api/account-links/"+from+"/leftover", token, nil, nil)); l["name"] != "plex-name" {
		t.Fatal("leftover without a username is not named", l)
	}
}

func TestLeftoverCountsRequestsAndIssues(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	left, err := s.CreateAccount(t.Context(), owner.UUID, "left-behind", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "INSERT INTO request_titles(id,media_type,tmdb_id,title,created_at,updated_at) VALUES(1,'movie',603,'Film','2026','2026'),(2,'movie',604,'Film 2','2026','2026')")
	activityExec(t, s, "INSERT INTO media_requests(title_id,media_type,requested_by,status,created_at,updated_at) VALUES(1,'movie',?,'declined','2026','2026'),(2,'movie',?,'declined','2026','2026')", left, left)
	activityExec(t, s, "INSERT INTO media_issues(subject,reported_by,kind,status,created_at,updated_at) VALUES('Buffering',?,'playback','open','2026','2026')", left)
	p := responseData(t, apiRequest(a, "GET", "/api/account-links/"+left+"/leftover", token, nil, nil))
	if p["name"] != "left-behind" || p["owned_accounts"] != float64(0) || p["requests"] != float64(2) || p["issues"] != float64(1) || p["can_delete"] != true {
		t.Fatal(p)
	}
	p = responseData(t, apiRequest(a, "GET", "/api/account-links/"+owner.UUID+"/leftover", token, nil, nil))
	if p["can_delete"] != false {
		t.Fatal("owner offered for deletion", p)
	}
}
