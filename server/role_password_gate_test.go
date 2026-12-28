package main

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
)

// gateFixture has an account holding an administrator role and an account
// holding only a label role.
func gateFixture(t *testing.T) (*Store, string, string) {
	t.Helper()
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	holder, err := s.CreateAccount(t.Context(), owner.UUID, "gate-holder", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	labelled, err := s.CreateAccount(t.Context(), owner.UUID, "gate-label", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, `INSERT INTO admin_roles(id,name,position) VALUES('gate-admin','Admins',10),('gate-label','VIP',1)`)
	activityExec(t, s, `INSERT INTO admin_role_permissions(role_id,permission_id) VALUES('gate-admin','admin')`)
	activityExec(t, s, `INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,'gate-admin'),(?,'gate-label')`, holder, labelled)
	return s, holder, labelled
}

func principalIsAdmin(t *testing.T, s *Store, user string) bool {
	t.Helper()
	p, err := loadPrincipal(t.Context(), s.reader, user)
	if err != nil {
		t.Fatal(err)
	}
	return p.Admin
}

func permitted(t *testing.T, s *Store, user string) bool {
	t.Helper()
	var allowed bool
	err := s.write(t.Context(), func(tx *sql.Tx) error {
		err := requirePermission(t.Context(), tx, user, "administrator")
		allowed = err == nil
		if errors.Is(err, ErrForbidden) {
			return nil
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return allowed
}

// An administrator role works only once the account has a MUM password; a
// role without permissions grants nothing.
func TestAdministratorNeedsPassword(t *testing.T) {
	s, holder, labelled := gateFixture(t)
	if !principalIsAdmin(t, s, holder) || !permitted(t, s, holder) {
		t.Fatal("holder with a password is not an administrator")
	}
	if principalIsAdmin(t, s, labelled) || permitted(t, s, labelled) {
		t.Fatal("label role granted administrator")
	}
	activityExec(t, s, `UPDATE user_accounts SET password_hash=NULL WHERE uuid=?`, holder)
	if principalIsAdmin(t, s, holder) || permitted(t, s, holder) {
		t.Fatal("passwordless holder is an administrator")
	}
	if p, err := loadPrincipal(t.Context(), s.reader, holder); err != nil || !p.AdminWaiting {
		t.Fatal("passwordless holder not told admin access is waiting", err)
	}
	if p, err := loadPrincipal(t.Context(), s.reader, labelled); err != nil || p.AdminWaiting {
		t.Fatal("label role reported as waiting admin access", err)
	}
	var holds bool
	if err := s.reader.QueryRow(`SELECT `+holdsAdministratorSQL("?"), holder).Scan(&holds); err != nil || !holds {
		t.Fatal("passwordless holder no longer holds the role", err)
	}
}

// Media-server sign-in: without a password a holder signs in as a regular
// user; with one, only when administrators may use their media server login.
func TestAdministratorMediaSignIn(t *testing.T) {
	s, holder, _ := gateFixture(t)
	set := func(users, admins string) {
		t.Helper()
		activityExec(t, s, `INSERT INTO settings(key,value) VALUES('SERVICE_SIGN_IN',?),('SERVICE_SIGN_IN_ADMINS',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, users, admins)
	}
	set("true", "false")
	if err := serviceSignInPermittedFor(t.Context(), s.reader, holder); !errors.Is(err, errServiceAdminPassword) {
		t.Fatal("administrator with a password used a media server login", err)
	}
	set("true", "true")
	if err := serviceSignInPermittedFor(t.Context(), s.reader, holder); err != nil {
		t.Fatal(err)
	}
	set("true", "false")
	activityExec(t, s, `UPDATE user_accounts SET password_hash=NULL WHERE uuid=?`, holder)
	if err := serviceSignInPermittedFor(t.Context(), s.reader, holder); err != nil {
		t.Fatal("passwordless holder could not sign in as a regular user", err)
	}
}

// The owner's notification names the person and their administrator roles.
func TestAdminAccessStartedNotificationNamesRoles(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	holder, err := s.CreateAccount(t.Context(), owner.UUID, "new-admin", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, `UPDATE user_accounts SET password_hash=NULL WHERE uuid=?`, holder)
	activityExec(t, s, `INSERT INTO admin_roles(id,name,position) VALUES('notice-admin','Admins',10)`)
	activityExec(t, s, `INSERT INTO admin_role_permissions(role_id,permission_id) VALUES('notice-admin','admin')`)
	activityExec(t, s, `INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,'notice-admin')`, holder)
	activityExec(t, s, `UPDATE user_accounts SET password_hash='set' WHERE uuid=?`, holder)
	list := responseData(t, apiRequest(a, "GET", "/api/notifications", token, nil, nil))
	items, _ := list["notifications"].([]any)
	if len(items) == 0 {
		t.Fatal(list)
	}
	first := items[0].(map[string]any)
	if first["notification_type"] != "ADMIN_ACCESS_STARTED" || first["title"] != "Administrator access started" || !strings.Contains(first["message"].(string), `"new-admin"`) || !strings.Contains(first["message"].(string), "Admins") {
		t.Fatal(first)
	}
}

// A person holding an administrator role without a password is shown as
// waiting for it.
func TestUserReadShowsWaitingAdminAccess(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	holder, err := s.CreateAccount(t.Context(), owner.UUID, "waiting-admin", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, `INSERT INTO admin_roles(id,name,position) VALUES('waiting-role','Admins',10)`)
	activityExec(t, s, `INSERT INTO admin_role_permissions(role_id,permission_id) VALUES('waiting-role','admin')`)
	activityExec(t, s, `INSERT INTO admin_privileges(user_uuid,role_id) VALUES(?,'waiting-role')`, holder)
	read := func() any {
		return responseData(t, apiRequest(a, "GET", "/api/users/"+holder, token, nil, nil))["admin_access_waiting"]
	}
	if read() != false {
		t.Fatal("account with a password shown as waiting")
	}
	activityExec(t, s, `UPDATE user_accounts SET password_hash=NULL WHERE uuid=?`, holder)
	if read() != true {
		t.Fatal("passwordless holder not shown as waiting")
	}
}

// Without a MUM password an admin role works once administrators may sign in
// with a media server login, or with the Discord account they linked.
func TestAdminRoleWithoutPassword(t *testing.T) {
	s, holder, labelled := gateFixture(t)
	activityExec(t, s, `UPDATE user_accounts SET password_hash=NULL`)
	works := func(want bool) {
		t.Helper()
		p, err := loadPrincipal(t.Context(), s.reader, holder)
		if err != nil || p.Admin != want || p.AdminWaiting == want || permitted(t, s, holder) != want {
			t.Fatal(want, p.Admin, p.AdminWaiting, err)
		}
		if principalIsAdmin(t, s, labelled) {
			t.Fatal("label role granted administrator")
		}
	}
	set := func(value string) {
		activityExec(t, s, `INSERT INTO settings(key,value) VALUES('SERVICE_SIGN_IN_ADMINS',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, value)
	}
	works(false)
	set("true")
	works(true)
	if err := serviceSignInPermittedFor(t.Context(), s.reader, holder); err != nil {
		t.Fatal(err)
	}
	set("false")
	works(false)
	activityExec(t, s, `UPDATE discord_settings SET client_id='123456789012345678',client_secret='x',verified_at='2026-12-28T10:00:00Z',oauth_enabled=1,sign_in_enabled=1,sign_in_admins=1`)
	works(false)
	activityExec(t, s, `UPDATE user_accounts SET discord_user_id='123456789012345678' WHERE uuid=?`, holder)
	works(true)
	activityExec(t, s, `UPDATE discord_settings SET sign_in_admins=0`)
	works(false)
}
