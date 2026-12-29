-- The live message can carry a Statistics button. It counts what was played on
-- the chosen servers, so it is chosen like everything else the bot shows.
ALTER TABLE discord_bot_settings ADD COLUMN show_statistics INTEGER NOT NULL DEFAULT 0 CHECK(show_statistics IN (0,1));
