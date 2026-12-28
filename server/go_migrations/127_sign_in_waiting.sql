-- Media servers and the Discord application say who signs in. One that was
-- added or changed without Administrator waits: nobody signs in or links an
-- account through it until an administrator allows it.
ALTER TABLE media_servers ADD COLUMN sign_in_waiting INTEGER NOT NULL DEFAULT 0 CHECK(sign_in_waiting IN (0,1));
ALTER TABLE discord_settings ADD COLUMN sign_in_waiting INTEGER NOT NULL DEFAULT 0 CHECK(sign_in_waiting IN (0,1));
