-- When each server's complete user list was last read and saved, and with
-- which connection settings. A list read with older settings does not count.
CREATE TABLE server_user_observations(
 server_id INTEGER PRIMARY KEY REFERENCES media_servers(id) ON DELETE CASCADE,
 config_revision INTEGER NOT NULL CHECK(config_revision>0 AND typeof(config_revision)='integer'),
 observed_at TEXT NOT NULL
);
