package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// roleMergeStore builds a database at the schema before the role merge, lets
// the test fill it, then opens it so the merge runs.
func roleMergeStore(t *testing.T, fill string) *Store {
	t.Helper()
	return storeBefore(t, "023", fill)
}

// storeBefore builds a database with every migration before version, lets the
// test fill it, then opens it so the remaining migrations run.
func storeBefore(t *testing.T, version, fill string) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	databaseBefore(t, path, version, fill)
	s, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// databaseBefore makes a database as it was before a migration.
func databaseBefore(t *testing.T, path, version, fill string) {
	t.Helper()
	db, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
		t.Fatal(err)
	}
	// A test's database doesn't have to survive a power cut.
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA synchronous=OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`CREATE TABLE schema_migrations(version TEXT PRIMARY KEY,checksum TEXT NOT NULL,applied_at TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	entries, err := migrationFiles.ReadDir("go_migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if name >= version {
			break
		}
		body, err := migrationFiles.ReadFile("go_migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(body)); err != nil {
			t.Fatal(name, err)
		}
		if _, err = db.Exec(`INSERT INTO schema_migrations VALUES(?,?,?)`, name, migrationChecksum(body), "now"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = db.Exec(fill); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
}

const roleMergeFixture = `
INSERT INTO identities(uuid,kind) VALUES('owner-1','owner'),('local-1','local'),('local-2','local'),('svc-free','service'),('svc-linked','service');
INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('owner-1','owner','owner','h','2026','2026'),('local-1','local','alice','h','2026','2026'),('local-2','local','bob',NULL,'2026','2026');
INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(1,'Plex','plex','http://fixture.invalid');
INSERT INTO service_accounts(uuid,server_id,external_user_id,created_at,updated_at) VALUES('svc-free',1,'1','2026','2026'),('svc-linked',1,'2','2026','2026');
INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES('local-2','svc-linked','owner','2026');
INSERT INTO admin_roles(id,name,position) VALUES('mod','Moderator',5),('boss','Boss',9);
INSERT INTO admin_role_permissions(role_id,permission_id) VALUES('boss','admin');
INSERT INTO admin_privileges(user_uuid,role_id) VALUES('local-1','boss');
INSERT INTO user_roles(id,name,position,color) VALUES('vip','VIP',2,'#ff0000'),('friends','Friends',1,NULL),('clash','moderator',0,NULL);
INSERT INTO identity_user_roles(user_uuid,role_id) VALUES('local-1','vip'),('svc-free','friends'),('svc-linked','vip'),('owner-1','friends');
`

// Label roles join the role list below every administrator role, in their
// old order, keeping their looks; a name already taken gets a suffix.
func TestRoleMergeKeepsOrderAndLooks(t *testing.T) {
	s := roleMergeStore(t, roleMergeFixture)
	rows, err := s.reader.Query(`SELECT name,coalesce(color,'') FROM admin_roles ORDER BY position DESC`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var name, color string
		if err := rows.Scan(&name, &color); err != nil {
			t.Fatal(err)
		}
		got = append(got, name+color)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "Boss#808080,Moderator#808080,VIP#ff0000,Friends,moderator (2)" {
		t.Fatal(got)
	}
	for _, table := range []string{"user_roles", "identity_user_roles", "user_role_state", "user_role_selector_state"} {
		var exists bool
		if err := s.reader.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name=?)`, table).Scan(&exists); err != nil || exists {
			t.Fatal(table, exists, err)
		}
	}
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// MUM accounts keep their roles; a server account with a MUM account hands its
// roles over; one without keeps them until it gets one.
func TestRoleMergeMovesMembers(t *testing.T) {
	s := roleMergeStore(t, roleMergeFixture)
	var members, waiting string
	if err := s.reader.QueryRow(`SELECT group_concat(user_uuid||':'||role_id,',') FROM (SELECT * FROM admin_privileges ORDER BY user_uuid,role_id)`).Scan(&members); err != nil {
		t.Fatal(err)
	}
	if members != "local-1:boss,local-1:vip,local-2:vip,owner-1:friends" {
		t.Fatal(members)
	}
	if err := s.reader.QueryRow(`SELECT group_concat(service_uuid||':'||role_id,',') FROM service_account_roles`).Scan(&waiting); err != nil {
		t.Fatal(err)
	}
	if waiting != "svc-free:friends" {
		t.Fatal(waiting)
	}
}

// Linking a server account to a MUM account moves its roles onto the MUM
// account.
func TestServerAccountRolesMoveOnLink(t *testing.T) {
	s := roleMergeStore(t, roleMergeFixture)
	if _, err := s.writer.Exec(`INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES('local-1','svc-free','owner','2026')`); err != nil {
		t.Fatal(err)
	}
	var moved, left bool
	if err := s.reader.QueryRow(`SELECT EXISTS(SELECT 1 FROM admin_privileges WHERE user_uuid='local-1' AND role_id='friends'),EXISTS(SELECT 1 FROM service_account_roles)`).Scan(&moved, &left); err != nil || !moved || left {
		t.Fatal(moved, left, err)
	}
}

// Getting an administrator role through a link, or a first password while
// holding one, tells the owner once.
func TestAdminAccessStartedNotifiesOwner(t *testing.T) {
	s := roleMergeStore(t, roleMergeFixture)
	count := func() int {
		t.Helper()
		var n int
		if err := s.reader.QueryRow(`SELECT count(*) FROM admin_notifications WHERE notification_type='ADMIN_ACCESS_STARTED' AND recipient_uuid='owner-1'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := s.writer.Exec(`INSERT INTO admin_privileges(user_uuid,role_id) VALUES('local-2','boss')`); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Fatal("passwordless holder announced")
	}
	if _, err := s.writer.Exec(`UPDATE user_accounts SET password_hash='new' WHERE uuid='local-2'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.writer.Exec(`UPDATE user_accounts SET password_hash='newer' WHERE uuid='local-2'`); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatal("first password not announced once", count())
	}
	// A server account waiting on an administrator role, linked to an account
	// that already has a password.
	if _, err := s.writer.Exec(`INSERT INTO identities(uuid,kind) VALUES('svc-admin','service'),('local-3','local');
	 INSERT INTO user_accounts(uuid,kind,local_username,password_hash,created_at,updated_at) VALUES('local-3','local','carol','h','2026','2026');
	 INSERT INTO service_accounts(uuid,server_id,external_user_id,created_at,updated_at) VALUES('svc-admin',1,'3','2026','2026');
	 INSERT INTO service_account_roles(service_uuid,role_id) VALUES('svc-admin','boss');
	 INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES('local-3','svc-admin','owner','2026')`); err != nil {
		t.Fatal(err)
	}
	if count() != 2 {
		t.Fatal("transfer onto an account with a password not announced", count())
	}
}
