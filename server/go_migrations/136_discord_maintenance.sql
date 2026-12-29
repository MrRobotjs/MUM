-- Maintenance in Discord: the chosen servers show as under maintenance
-- instead of offline, with a reason. With an end (in seconds since 1970) it
-- is over by itself.
ALTER TABLE discord_bot_settings ADD COLUMN maintenance_enabled INTEGER NOT NULL DEFAULT 0 CHECK(maintenance_enabled IN (0,1));
ALTER TABLE discord_bot_settings ADD COLUMN maintenance_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE discord_bot_settings ADD COLUMN maintenance_ends_at INTEGER;
CREATE TABLE discord_maintenance_servers (
 server_id INTEGER PRIMARY KEY REFERENCES media_servers(id) ON DELETE CASCADE
);
