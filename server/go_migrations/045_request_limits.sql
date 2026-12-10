-- Request limits: how many movies and seasons a person may request in a
-- number of days. A null limit means no limit. The default applies to
-- everyone; a person's own row replaces it. Administrators have no limit,
-- and declined requests don't count.
CREATE TABLE request_limit_defaults (
 singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
 movie_limit INTEGER CHECK(movie_limit IS NULL OR movie_limit BETWEEN 1 AND 1000),
 movie_days INTEGER NOT NULL DEFAULT 7 CHECK(movie_days BETWEEN 1 AND 365),
 season_limit INTEGER CHECK(season_limit IS NULL OR season_limit BETWEEN 1 AND 1000),
 season_days INTEGER NOT NULL DEFAULT 7 CHECK(season_days BETWEEN 1 AND 365),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 updated_at TEXT
);
INSERT INTO request_limit_defaults(singleton) VALUES(1);

CREATE TABLE user_request_limits (
 user_uuid TEXT PRIMARY KEY REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 movie_limit INTEGER CHECK(movie_limit IS NULL OR movie_limit BETWEEN 1 AND 1000),
 movie_days INTEGER NOT NULL CHECK(movie_days BETWEEN 1 AND 365),
 season_limit INTEGER CHECK(season_limit IS NULL OR season_limit BETWEEN 1 AND 1000),
 season_days INTEGER NOT NULL CHECK(season_days BETWEEN 1 AND 365),
 revision INTEGER NOT NULL CHECK(revision > 0),
 updated_at TEXT NOT NULL
);

CREATE INDEX media_requests_requester_created ON media_requests(requested_by, created_at);
