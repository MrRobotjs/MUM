-- The profile someone lets other people see. Without a row nothing is shared.
CREATE TABLE profiles (
 user_uuid TEXT PRIMARY KEY REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 name TEXT NOT NULL DEFAULT '' CHECK(length(name)<=40),
 about TEXT NOT NULL DEFAULT '' CHECK(length(about)<=200),
 visible_to TEXT NOT NULL DEFAULT 'me' CHECK(visible_to IN ('me','everyone')),
 shows_watching_now INTEGER NOT NULL DEFAULT 0 CHECK(shows_watching_now IN (0,1)),
 shows_recently_watched INTEGER NOT NULL DEFAULT 1 CHECK(shows_recently_watched IN (0,1)),
 shows_most_watched INTEGER NOT NULL DEFAULT 1 CHECK(shows_most_watched IN (0,1)),
 shows_requests INTEGER NOT NULL DEFAULT 0 CHECK(shows_requests IN (0,1)),
 shows_joined INTEGER NOT NULL DEFAULT 1 CHECK(shows_joined IN (0,1)),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(typeof(revision)='integer' AND revision>0),
 updated_at TEXT NOT NULL,
 CHECK(visible_to='me' OR name<>'')
) WITHOUT ROWID;

-- Libraries whose titles stay off someone's profile. They are kept by the
-- server's own ID, so a library that is read again stays private.
CREATE TABLE profile_private_libraries (
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
 library_external_id TEXT NOT NULL,
 PRIMARY KEY(user_uuid,server_id,library_external_id)
) WITHOUT ROWID;
CREATE INDEX profile_private_libraries_server ON profile_private_libraries(server_id);

-- A deleted account keeps no profile.
CREATE TRIGGER deleted_account_drops_profile AFTER UPDATE OF deleted_at ON user_accounts WHEN NEW.deleted_at IS NOT NULL BEGIN
 DELETE FROM profiles WHERE user_uuid=NEW.uuid;
 DELETE FROM profile_private_libraries WHERE user_uuid=NEW.uuid;
END;
