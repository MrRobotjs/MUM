-- People can be added to the Discord server an invite requires when they
-- connect Discord, and connect it in a window that closes by itself.
ALTER TABLE discord_settings ADD COLUMN add_members INTEGER NOT NULL DEFAULT 0 CHECK(add_members IN (0,1));
ALTER TABLE invitation_discord_proofs ADD COLUMN add_member INTEGER NOT NULL DEFAULT 0 CHECK(add_member IN (0,1));
ALTER TABLE invitation_discord_proofs ADD COLUMN in_window INTEGER NOT NULL DEFAULT 0 CHECK(in_window IN (0,1));
