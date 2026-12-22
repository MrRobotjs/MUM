-- An invitation grant can give Live TV on servers that have it.
ALTER TABLE invitation_grants ADD COLUMN allow_live_tv INTEGER NOT NULL DEFAULT 0 CHECK(allow_live_tv IN (0,1));
