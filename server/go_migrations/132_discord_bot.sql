-- MUM's own Discord bot and its live message: one message in a channel that
-- MUM keeps up to date. The token is sealed with discord.key, which is kept
-- outside the database. Nothing is shown until it is chosen.
CREATE TABLE discord_bot_settings (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0),
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 token BLOB,
 application_id TEXT,
 bot_name TEXT,
 live_enabled INTEGER NOT NULL DEFAULT 0 CHECK(live_enabled IN (0,1)),
 channel_id TEXT,
 channel_name TEXT,
 guild_id TEXT,
 guild_name TEXT,
 message_id TEXT,
 show_people INTEGER NOT NULL DEFAULT 0 CHECK(show_people IN (0,1)),
 show_status INTEGER NOT NULL DEFAULT 0 CHECK(show_status IN (0,1)),
 show_streams INTEGER NOT NULL DEFAULT 0 CHECK(show_streams IN (0,1)),
 show_transcoding INTEGER NOT NULL DEFAULT 0 CHECK(show_transcoding IN (0,1)),
 show_bandwidth INTEGER NOT NULL DEFAULT 0 CHECK(show_bandwidth IN (0,1)),
 show_library_totals INTEGER NOT NULL DEFAULT 0 CHECK(show_library_totals IN (0,1)),
 show_downloads INTEGER NOT NULL DEFAULT 0 CHECK(show_downloads IN (0,1)),
 updated_at TEXT NOT NULL,
 CHECK((token IS NULL)=(application_id IS NULL)),
 CHECK(enabled=0 OR token IS NOT NULL),
 CHECK((channel_id IS NULL)=(guild_id IS NULL)),
 CHECK(live_enabled=0 OR channel_id IS NOT NULL),
 CHECK(message_id IS NULL OR channel_id IS NOT NULL)
);
INSERT INTO discord_bot_settings(singleton,updated_at) VALUES(1,strftime('%Y-%m-%dT%H:%M:%fZ','now'));
-- The servers and libraries the live message includes.
CREATE TABLE discord_live_servers (
 server_id INTEGER PRIMARY KEY REFERENCES media_servers(id) ON DELETE CASCADE
);
CREATE TABLE discord_live_libraries (
 library_id INTEGER PRIMARY KEY REFERENCES media_libraries(id) ON DELETE CASCADE
);
INSERT INTO admin_permissions(id,name,description) VALUES
 ('discord_bot','discord_bot','Can set up the Discord bot and choose which servers, libraries and activity it shows in Discord, and whether it names who is watching.');
