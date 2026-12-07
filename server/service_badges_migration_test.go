package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// badgeUpgradeStore builds a database at the schema before badges, lets the
// test fill it, then opens it so the badge migration runs.
func badgeUpgradeStore(t *testing.T, fill string) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	db, err := sql.Open("sqlite", sqliteDSN(path, false))
	if err != nil {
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
		if name >= "022" {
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
	s, err := OpenStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

const badgeUpgradeAccounts = `
INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(1,'Plex','plex','http://fixture.invalid'),(2,'Jelly','jellyfin','http://fixture.invalid');
INSERT INTO identities(uuid,kind) VALUES('plex-a','service'),('jelly-a','service');
INSERT INTO service_accounts(uuid,server_id,external_user_id,created_at,updated_at) VALUES('plex-a',1,'7','2026','2026'),('jelly-a',2,'j7','2026','2026');
INSERT INTO user_roles(id,name) VALUES('manual-role','Friends');
INSERT INTO identity_user_roles(user_uuid,role_id) VALUES('plex-a','manual-role');
INSERT INTO identity_user_roles(user_uuid,role_id) SELECT 'plex-a',role_id FROM download_role;
INSERT INTO identity_user_roles(user_uuid,role_id) SELECT 'jelly-a',role_id FROM download_role;
INSERT INTO identity_user_roles(user_uuid,role_id) SELECT 'plex-a',role_id FROM relationship_roles WHERE kind='home_user';
INSERT INTO identity_user_roles(user_uuid,role_id) SELECT 'plex-a',role_id FROM plex_owner_role;
`

// Members move onto badges; the old automatic roles are gone and other roles
// keep their members.
func TestBadgeMigrationMovesMembers(t *testing.T) {
	s := badgeUpgradeStore(t, badgeUpgradeAccounts)
	var badges string
	if err := s.reader.QueryRow(`SELECT group_concat(service_uuid||':'||badge,',') FROM (SELECT * FROM service_account_badges ORDER BY service_uuid,badge)`).Scan(&badges); err != nil {
		t.Fatal(err)
	}
	if badges != "jelly-a:downloads,plex-a:downloads,plex-a:home_user,plex-a:server_owner" {
		t.Fatal(badges)
	}
	var roles, members, automatic int
	if err := s.reader.QueryRow(`SELECT (SELECT count(*) FROM admin_roles),(SELECT count(*) FROM service_account_roles),(SELECT count(*) FROM admin_roles WHERE is_auto_managed=1)`).Scan(&roles, &members, &automatic); err != nil {
		t.Fatal(err)
	}
	if roles != 1 || members != 1 || automatic != 0 {
		t.Fatal(roles, members, automatic)
	}
	for _, table := range []string{"download_role", "download_role_state", "download_observations", "relationship_roles", "plex_owner_role", "service_badges", "service_badge_state"} {
		var exists bool
		if err := s.reader.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name=?)`, table).Scan(&exists); err != nil || exists {
			t.Fatal(table, exists, err)
		}
	}
	// A role can still be changed once the download trigger is gone.
	if _, err := s.writer.Exec(`UPDATE admin_roles SET name='Close friends' WHERE id='manual-role'`); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckIntegrity(t.Context()); err != nil {
		t.Fatal(err)
	}
}
