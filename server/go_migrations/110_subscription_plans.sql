-- Subscriptions start off. A plan says what its members get: servers with
-- their libraries, and what they may request. A plan with a price renews every
-- month or year; one without lasts for life or a number of days.
CREATE TABLE subscription_settings (
  singleton INTEGER PRIMARY KEY CHECK(singleton=1),
  enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
  revision INTEGER NOT NULL DEFAULT 1,
  updated_at TEXT NOT NULL
);
INSERT INTO subscription_settings(singleton,updated_at) VALUES(1,strftime('%Y-%m-%dT%H:%M:%fZ','now'));

CREATE TABLE plans (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 40),
  description TEXT NOT NULL DEFAULT '' CHECK(length(description)<=300),
  shown INTEGER NOT NULL CHECK(shown IN (0,1)),
  -- The price is in the currency's smallest unit, such as cents.
  price_amount INTEGER CHECK(price_amount IS NULL OR price_amount BETWEEN 1 AND 99999999),
  price_currency TEXT,
  price_every TEXT CHECK(price_every IS NULL OR price_every IN ('month','year')),
  length_days INTEGER CHECK(length_days IS NULL OR length_days BETWEEN 1 AND 3650),
  trial_days INTEGER CHECK(trial_days IS NULL OR trial_days BETWEEN 1 AND 90),
  max_members INTEGER CHECK(max_members IS NULL OR max_members BETWEEN 1 AND 100000),
  request_permissions TEXT NOT NULL CHECK(json_valid(request_permissions) AND json_type(request_permissions)='array'),
  movie_limit INTEGER CHECK(movie_limit IS NULL OR movie_limit BETWEEN 1 AND 1000),
  movie_days INTEGER NOT NULL CHECK(movie_days BETWEEN 1 AND 365),
  season_limit INTEGER CHECK(season_limit IS NULL OR season_limit BETWEEN 1 AND 1000),
  season_days INTEGER NOT NULL CHECK(season_days BETWEEN 1 AND 365),
  album_limit INTEGER CHECK(album_limit IS NULL OR album_limit BETWEEN 1 AND 1000),
  album_days INTEGER NOT NULL CHECK(album_days BETWEEN 1 AND 365),
  -- Who accepted the warning about charging for Plex, and when.
  plex_terms_accepted_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
  plex_terms_accepted_at TEXT,
  revision INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  archived_at TEXT,
  CHECK((price_amount IS NULL)=(price_currency IS NULL) AND (price_amount IS NULL)=(price_every IS NULL)),
  CHECK(price_amount IS NULL OR length_days IS NULL),
  CHECK(price_amount IS NOT NULL OR trial_days IS NULL)
);
CREATE UNIQUE INDEX plans_name ON plans(name COLLATE NOCASE) WHERE archived_at IS NULL;

CREATE TABLE plan_servers (
  plan_id INTEGER NOT NULL REFERENCES plans(id) ON DELETE CASCADE,
  server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
  all_libraries INTEGER NOT NULL CHECK(all_libraries IN (0,1)),
  library_ids TEXT NOT NULL CHECK(json_valid(library_ids) AND json_type(library_ids)='array'),
  allow_downloads INTEGER NOT NULL CHECK(allow_downloads IN (0,1)),
  allow_4k_transcode INTEGER NOT NULL CHECK(allow_4k_transcode IN (0,1)),
  allow_live_tv INTEGER NOT NULL CHECK(allow_live_tv IN (0,1)),
  PRIMARY KEY(plan_id,server_id)
) WITHOUT ROWID;
CREATE INDEX plan_servers_server ON plan_servers(server_id);
