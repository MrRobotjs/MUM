-- Radarr and Sonarr servers MUM hands requests to and keeps searching.
-- The API key is never returned by the API; it is only sent to this row's URL.
-- Radarr rows carry a minimum availability, Sonarr rows a series type and
-- season folder choice; one server per kind is the default.
CREATE TABLE arr_servers (
 id INTEGER PRIMARY KEY,
 kind TEXT NOT NULL CHECK(kind IN ('radarr','sonarr')),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 100),
 url TEXT NOT NULL CHECK(length(url) BETWEEN 1 AND 512),
 api_key TEXT NOT NULL CHECK(length(api_key) BETWEEN 1 AND 256),
 is_default INTEGER NOT NULL DEFAULT 0 CHECK(is_default IN (0,1)),
 enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
 quality_profile_id INTEGER NOT NULL CHECK(quality_profile_id > 0),
 root_folder TEXT NOT NULL CHECK(length(root_folder) BETWEEN 1 AND 1024),
 tags TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tags) AND json_type(tags)='array' AND json_array_length(tags) <= 20),
 minimum_availability TEXT CHECK(minimum_availability IN ('announced','inCinemas','released')),
 series_type TEXT CHECK(series_type IN ('standard','daily','anime')),
 season_folders INTEGER CHECK(season_folders IN (0,1)),
 search_on_add INTEGER NOT NULL DEFAULT 1 CHECK(search_on_add IN (0,1)),
 version TEXT NOT NULL CHECK(length(version) BETWEEN 1 AND 64),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 UNIQUE(kind,name),
 CHECK(kind='radarr' AND minimum_availability IS NOT NULL AND series_type IS NULL AND season_folders IS NULL
    OR kind='sonarr' AND minimum_availability IS NULL AND series_type IS NOT NULL AND season_folders IS NOT NULL)
);
CREATE UNIQUE INDEX arr_servers_one_default ON arr_servers(kind) WHERE is_default=1;
