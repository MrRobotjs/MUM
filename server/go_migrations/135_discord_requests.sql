-- Requests through the Discord bot: the /request command in one Discord
-- server, and a channel where helpers approve. Without a request channel the
-- command answers in every channel of that server.
ALTER TABLE discord_bot_settings ADD COLUMN requests_guild_id TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN requests_guild_name TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN requests_enabled INTEGER NOT NULL DEFAULT 0 CHECK(requests_enabled IN (0,1) AND (requests_enabled=0 OR requests_guild_id IS NOT NULL));
ALTER TABLE discord_bot_settings ADD COLUMN requests_channel_id TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN requests_channel_name TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN review_channel_id TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN review_channel_name TEXT;
-- Only requests after this one are posted for approval.
ALTER TABLE discord_bot_settings ADD COLUMN review_after INTEGER NOT NULL DEFAULT 0 CHECK(review_after>=0);
-- The command MUM made, so it can take it away again.
ALTER TABLE discord_bot_settings ADD COLUMN command_id TEXT;
ALTER TABLE discord_bot_settings ADD COLUMN command_guild_id TEXT;
-- The messages that wait for a decision. A request can go before its message
-- is taken down, so there is no reference to it.
CREATE TABLE discord_review_messages (
 request_id INTEGER PRIMARY KEY,
 channel_id TEXT NOT NULL,
 message_id TEXT NOT NULL,
 revision INTEGER NOT NULL
);
-- Who asked through Discord and what the bot has told them so far.
CREATE TABLE discord_request_people (
 request_id INTEGER PRIMARY KEY REFERENCES media_requests(id) ON DELETE CASCADE,
 discord_user_id TEXT NOT NULL,
 told TEXT NOT NULL CHECK(told IN ('pending','approved'))
);
