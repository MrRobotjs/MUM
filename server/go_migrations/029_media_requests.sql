-- Requests for movies and shows. request_titles holds one row per TMDB title
-- with a display copy of its name, year and poster. Each request belongs to the
-- account that made it; others asking for the same title or season follow it
-- instead of creating a duplicate. A show request lists its seasons.
CREATE TABLE request_titles (
 id INTEGER PRIMARY KEY,
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 tmdb_id INTEGER NOT NULL CHECK(typeof(tmdb_id)='integer' AND tmdb_id BETWEEN 1 AND 2147483648),
 tvdb_id INTEGER CHECK(tvdb_id IS NULL OR (typeof(tvdb_id)='integer' AND tvdb_id BETWEEN 1 AND 2147483648)),
 imdb_id TEXT CHECK(imdb_id IS NULL OR (imdb_id GLOB 'tt[0-9]*' AND length(imdb_id) BETWEEN 8 AND 12)),
 title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 300),
 year INTEGER CHECK(year IS NULL OR year BETWEEN 1870 AND 2200),
 poster TEXT CHECK(poster IS NULL OR length(poster) BETWEEN 1 AND 300),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 UNIQUE(media_type, tmdb_id)
);

CREATE TABLE media_requests (
 id INTEGER PRIMARY KEY,
 title_id INTEGER NOT NULL REFERENCES request_titles(id) ON DELETE CASCADE,
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 requested_by TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','declined','processing','failed','completed')),
 decided_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 decline_reason TEXT CHECK(decline_reason IS NULL OR length(decline_reason) <= 500),
 failure_code TEXT CHECK(failure_code IS NULL OR length(failure_code) <= 64),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(typeof(revision)='integer' AND revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 decided_at TEXT,
 completed_at TEXT
);
CREATE INDEX media_requests_title ON media_requests(title_id, status);
CREATE INDEX media_requests_requester ON media_requests(requested_by, id);
CREATE INDEX media_requests_status ON media_requests(status, id);
-- A movie has at most one open request; seasons are checked when a request is made.
CREATE UNIQUE INDEX media_requests_one_open_movie ON media_requests(title_id) WHERE media_type='movie' AND status IN ('pending','approved','processing');

CREATE TABLE media_request_seasons (
 request_id INTEGER NOT NULL REFERENCES media_requests(id) ON DELETE CASCADE,
 season_number INTEGER NOT NULL CHECK(typeof(season_number)='integer' AND season_number BETWEEN 0 AND 1000),
 PRIMARY KEY(request_id, season_number)
) WITHOUT ROWID;

CREATE TABLE media_request_followers (
 request_id INTEGER NOT NULL REFERENCES media_requests(id) ON DELETE CASCADE,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 created_at TEXT NOT NULL,
 PRIMARY KEY(request_id, user_uuid)
) WITHOUT ROWID;
CREATE INDEX media_request_followers_user ON media_request_followers(user_uuid);
