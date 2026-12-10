-- A request handed to Radarr or Sonarr remembers when it was sent and how
-- often Keep searching has searched for it since, so requests are searched
-- before the rest of the library with a growing pause between searches.
ALTER TABLE request_handoffs ADD COLUMN sent_at TEXT;
ALTER TABLE request_handoffs ADD COLUMN searches INTEGER NOT NULL DEFAULT 0 CHECK(searches >= 0);
ALTER TABLE request_handoffs ADD COLUMN last_searched_at TEXT;
UPDATE request_handoffs SET sent_at=updated_at WHERE stage='done';
CREATE INDEX request_handoffs_searching ON request_handoffs(server_id, stage);
