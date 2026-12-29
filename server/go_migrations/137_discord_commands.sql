-- The commands of the Discord bot: /request, and /issue when people may report
-- problems there. offers is what MUM last gave Discord, so a change shows.
ALTER TABLE discord_bot_settings ADD COLUMN issues_enabled INTEGER NOT NULL DEFAULT 0 CHECK(issues_enabled IN (0,1));
CREATE TABLE discord_commands (
 name TEXT PRIMARY KEY,
 command_id TEXT NOT NULL,
 guild_id TEXT NOT NULL,
 offers TEXT NOT NULL
);
INSERT INTO discord_commands(name,command_id,guild_id,offers)
 SELECT 'request',command_id,command_guild_id,'' FROM discord_bot_settings WHERE command_id IS NOT NULL AND command_guild_id IS NOT NULL;
ALTER TABLE discord_bot_settings DROP COLUMN command_id;
ALTER TABLE discord_bot_settings DROP COLUMN command_guild_id;
-- Several people can hear about one request: who asked, and who follows it.
CREATE TABLE discord_request_people_next (
 request_id INTEGER NOT NULL REFERENCES media_requests(id) ON DELETE CASCADE,
 discord_user_id TEXT NOT NULL,
 told TEXT NOT NULL CHECK(told IN ('pending','approved')),
 PRIMARY KEY(request_id,discord_user_id)
);
INSERT INTO discord_request_people_next SELECT request_id,discord_user_id,told FROM discord_request_people;
DROP TABLE discord_request_people;
ALTER TABLE discord_request_people_next RENAME TO discord_request_people;
