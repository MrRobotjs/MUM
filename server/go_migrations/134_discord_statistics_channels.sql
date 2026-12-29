-- Statistics channels: locked channels in Discord's sidebar with a number in
-- their name. What they show is chosen apart from the live message.
ALTER TABLE discord_bot_settings ADD COLUMN channels_guild_id TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN channels_guild_name TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN channels_enabled INTEGER NOT NULL DEFAULT 0 CHECK(channels_enabled IN (0,1) AND (channels_enabled=0 OR channels_guild_id IS NOT NULL));
ALTER TABLE discord_bot_settings ADD COLUMN channels_layout TEXT NOT NULL DEFAULT 'one_category' CHECK(channels_layout IN ('one_category','per_server'));
ALTER TABLE discord_bot_settings ADD COLUMN channels_status INTEGER NOT NULL DEFAULT 0 CHECK(channels_status IN (0,1));
ALTER TABLE discord_bot_settings ADD COLUMN channels_streams INTEGER NOT NULL DEFAULT 0 CHECK(channels_streams IN (0,1));
ALTER TABLE discord_bot_settings ADD COLUMN channels_transcoding INTEGER NOT NULL DEFAULT 0 CHECK(channels_transcoding IN (0,1));
ALTER TABLE discord_bot_settings ADD COLUMN channels_bandwidth INTEGER NOT NULL DEFAULT 0 CHECK(channels_bandwidth IN (0,1));
ALTER TABLE discord_bot_settings ADD COLUMN channels_library_totals INTEGER NOT NULL DEFAULT 0 CHECK(channels_library_totals IN (0,1));
CREATE TABLE discord_channel_servers (
 server_id INTEGER PRIMARY KEY REFERENCES media_servers(id) ON DELETE CASCADE
);
CREATE TABLE discord_channel_libraries (
 library_id INTEGER PRIMARY KEY REFERENCES media_libraries(id) ON DELETE CASCADE
);
-- The channels and categories MUM made, so it only ever changes or removes
-- its own.
CREATE TABLE discord_statistics_channels (
 place TEXT PRIMARY KEY,
 guild_id TEXT NOT NULL,
 channel_id TEXT NOT NULL UNIQUE,
 is_category INTEGER NOT NULL CHECK(is_category IN (0,1)),
 name TEXT NOT NULL,
 renamed_at TEXT NOT NULL
);
