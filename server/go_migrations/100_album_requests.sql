-- People can request albums, which go to Lidarr. An album is known by its
-- MusicBrainz ID instead of a TMDB ID, and has an artist. The three tables are
-- rebuilt with their rows, as their checks can't be changed in place;
-- everything that points at them keeps pointing at them.
CREATE TABLE request_titles_new (
 id INTEGER PRIMARY KEY,
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv','album')),
 tmdb_id INTEGER CHECK(tmdb_id IS NULL OR (typeof(tmdb_id)='integer' AND tmdb_id BETWEEN 1 AND 2147483648)),
 tvdb_id INTEGER CHECK(tvdb_id IS NULL OR (typeof(tvdb_id)='integer' AND tvdb_id BETWEEN 1 AND 2147483648)),
 imdb_id TEXT CHECK(imdb_id IS NULL OR (imdb_id GLOB 'tt[0-9]*' AND length(imdb_id) BETWEEN 8 AND 12)),
 album_id TEXT CHECK(album_id IS NULL OR (length(album_id)=36 AND album_id NOT GLOB '*[^0-9a-f-]*')),
 title TEXT NOT NULL CHECK(length(title) BETWEEN 1 AND 300),
 artist TEXT CHECK(artist IS NULL OR length(artist) BETWEEN 1 AND 300),
 year INTEGER CHECK(year IS NULL OR year BETWEEN 1870 AND 2200),
 poster TEXT CHECK(poster IS NULL OR length(poster) BETWEEN 1 AND 300),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 UNIQUE(media_type, tmdb_id),
 CHECK(media_type='album' AND album_id IS NOT NULL AND tmdb_id IS NULL AND tvdb_id IS NULL AND imdb_id IS NULL
    OR media_type<>'album' AND album_id IS NULL AND artist IS NULL AND tmdb_id IS NOT NULL)
);
INSERT INTO request_titles_new(id,media_type,tmdb_id,tvdb_id,imdb_id,title,year,poster,created_at,updated_at)
SELECT id,media_type,tmdb_id,tvdb_id,imdb_id,title,year,poster,created_at,updated_at FROM request_titles;
DROP TABLE request_titles;
ALTER TABLE request_titles_new RENAME TO request_titles;
CREATE UNIQUE INDEX request_titles_album ON request_titles(album_id) WHERE album_id IS NOT NULL;

CREATE TABLE media_requests_new (
 id INTEGER PRIMARY KEY,
 title_id INTEGER NOT NULL REFERENCES request_titles(id) ON DELETE CASCADE,
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv','album')),
 requested_by TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 status TEXT NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','declined','processing','failed','completed')),
 decided_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 decline_reason TEXT CHECK(decline_reason IS NULL OR length(decline_reason) <= 500),
 failure_code TEXT CHECK(failure_code IS NULL OR length(failure_code) <= 64),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(typeof(revision)='integer' AND revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 decided_at TEXT,
 completed_at TEXT,
 is_4k INTEGER NOT NULL DEFAULT 0 CHECK(is_4k IN (0,1)),
 app_id INTEGER REFERENCES arr_apps(id) ON DELETE SET NULL,
 quality_profile_id INTEGER CHECK(quality_profile_id IS NULL OR quality_profile_id > 0),
 root_folder TEXT CHECK(root_folder IS NULL OR length(root_folder) BETWEEN 1 AND 1024),
 tags TEXT CHECK(tags IS NULL OR (json_valid(tags) AND json_type(tags)='array' AND json_array_length(tags) <= 20)),
 CHECK(media_type<>'album' OR is_4k=0)
);
INSERT INTO media_requests_new(id,title_id,media_type,requested_by,status,decided_by,decline_reason,failure_code,revision,created_at,updated_at,decided_at,completed_at,is_4k,app_id,quality_profile_id,root_folder,tags)
SELECT id,title_id,media_type,requested_by,status,decided_by,decline_reason,failure_code,revision,created_at,updated_at,decided_at,completed_at,is_4k,app_id,quality_profile_id,root_folder,tags FROM media_requests;
DROP TABLE media_requests;
ALTER TABLE media_requests_new RENAME TO media_requests;
CREATE INDEX media_requests_title ON media_requests(title_id, status);
CREATE INDEX media_requests_requester ON media_requests(requested_by, id);
CREATE INDEX media_requests_status ON media_requests(status, id);
CREATE INDEX media_requests_requester_created ON media_requests(requested_by, created_at);
CREATE UNIQUE INDEX media_requests_one_open ON media_requests(title_id,is_4k) WHERE media_type IN ('movie','album') AND status IN ('pending','approved','processing');

CREATE TABLE request_handoffs_new (
 request_id INTEGER PRIMARY KEY REFERENCES media_requests(id) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('radarr','sonarr','lidarr')),
 app_id INTEGER REFERENCES arr_apps(id) ON DELETE SET NULL,
 stage TEXT NOT NULL DEFAULT 'queued' CHECK(stage IN ('queued','adding','monitoring','done')),
 remote_id INTEGER CHECK(remote_id IS NULL OR remote_id > 0),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts >= 0),
 next_attempt_at TEXT,
 runner_id TEXT,
 lease_until TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 sent_at TEXT,
 searches INTEGER NOT NULL DEFAULT 0 CHECK(searches >= 0),
 last_searched_at TEXT,
 arr_ready_at TEXT,
 quality_profile_id INTEGER CHECK(quality_profile_id IS NULL OR quality_profile_id > 0),
 root_folder TEXT CHECK(root_folder IS NULL OR length(root_folder) BETWEEN 1 AND 1024),
 tags TEXT CHECK(tags IS NULL OR (json_valid(tags) AND json_type(tags)='array' AND json_array_length(tags) <= 20))
);
INSERT INTO request_handoffs_new(request_id,kind,app_id,stage,remote_id,attempts,next_attempt_at,runner_id,lease_until,created_at,updated_at,sent_at,searches,last_searched_at,arr_ready_at,quality_profile_id,root_folder,tags)
SELECT request_id,kind,app_id,stage,remote_id,attempts,next_attempt_at,runner_id,lease_until,created_at,updated_at,sent_at,searches,last_searched_at,arr_ready_at,quality_profile_id,root_folder,tags FROM request_handoffs;
DROP TABLE request_handoffs;
ALTER TABLE request_handoffs_new RENAME TO request_handoffs;
CREATE INDEX request_handoffs_due ON request_handoffs(stage, next_attempt_at);
CREATE INDEX request_handoffs_searching ON request_handoffs(app_id, stage);

-- Which kinds of albums Lidarr gets for an artist MUM adds. A Lidarr without
-- one takes no requests.
ALTER TABLE arr_apps ADD COLUMN metadata_profile_id INTEGER CHECK(metadata_profile_id IS NULL OR metadata_profile_id > 0);

ALTER TABLE request_limit_defaults ADD COLUMN album_limit INTEGER CHECK(album_limit IS NULL OR album_limit BETWEEN 1 AND 1000);
ALTER TABLE request_limit_defaults ADD COLUMN album_days INTEGER NOT NULL DEFAULT 7 CHECK(album_days BETWEEN 1 AND 365);
ALTER TABLE user_request_limits ADD COLUMN album_limit INTEGER CHECK(album_limit IS NULL OR album_limit BETWEEN 1 AND 1000);
ALTER TABLE user_request_limits ADD COLUMN album_days INTEGER NOT NULL DEFAULT 7 CHECK(album_days BETWEEN 1 AND 365);

INSERT INTO admin_permissions(id,name,description) VALUES
 ('request_music','request_music','Can request albums.'),
 ('auto_approve_music','auto_approve_music','Album requests they make are approved straight away.');
