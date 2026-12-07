-- The owner's own TMDB key for Discover. It takes the place of the key the
-- build carries and is never returned by the API.
CREATE TABLE tmdb_settings (
 id INTEGER PRIMARY KEY CHECK(id = 1),
 api_key TEXT CHECK(api_key IS NULL OR length(api_key) BETWEEN 32 AND 1024),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0 AND typeof(revision) = 'integer'),
 updated_at TEXT
);
INSERT INTO tmdb_settings(id) VALUES (1);
