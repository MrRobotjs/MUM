-- Lidarr joins Radarr and Sonarr as an Arr app. It takes no requests, so it
-- has no quality profile, root folder or request options; the other two keep
-- theirs. The table is rebuilt with its rows, as its checks can't be changed
-- in place; everything that points at an app keeps pointing at it.
CREATE TABLE arr_apps_new (
 id INTEGER PRIMARY KEY,
 kind TEXT NOT NULL CHECK(kind IN ('radarr','sonarr','lidarr')),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 100),
 url TEXT NOT NULL CHECK(length(url) BETWEEN 1 AND 512),
 api_key TEXT NOT NULL CHECK(length(api_key) BETWEEN 1 AND 256),
 is_default INTEGER NOT NULL DEFAULT 0 CHECK(is_default IN (0,1)),
 enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1)),
 quality_profile_id INTEGER CHECK(quality_profile_id > 0),
 root_folder TEXT CHECK(length(root_folder) BETWEEN 1 AND 1024),
 tags TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tags) AND json_type(tags)='array' AND json_array_length(tags) <= 20),
 minimum_availability TEXT CHECK(minimum_availability IN ('announced','inCinemas','released')),
 series_type TEXT CHECK(series_type IN ('standard','daily','anime')),
 season_folders INTEGER CHECK(season_folders IN (0,1)),
 search_on_add INTEGER NOT NULL DEFAULT 1 CHECK(search_on_add IN (0,1)),
 version TEXT NOT NULL CHECK(length(version) BETWEEN 1 AND 64),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 is_4k INTEGER NOT NULL DEFAULT 0 CHECK(is_4k IN (0,1)),
 tag_requests INTEGER NOT NULL DEFAULT 0 CHECK(tag_requests IN (0,1)),
 link_url TEXT NOT NULL DEFAULT '' CHECK(length(link_url) <= 512),
 UNIQUE(kind,name),
 CHECK(kind='radarr' AND quality_profile_id IS NOT NULL AND root_folder IS NOT NULL AND minimum_availability IS NOT NULL AND series_type IS NULL AND season_folders IS NULL
    OR kind='sonarr' AND quality_profile_id IS NOT NULL AND root_folder IS NOT NULL AND minimum_availability IS NULL AND series_type IS NOT NULL AND season_folders IS NOT NULL
    OR kind='lidarr' AND minimum_availability IS NULL AND series_type IS NULL AND season_folders IS NULL)
);
INSERT INTO arr_apps_new(id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,series_type,season_folders,search_on_add,version,revision,created_at,updated_at,is_4k,tag_requests,link_url)
SELECT id,kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,series_type,season_folders,search_on_add,version,revision,created_at,updated_at,is_4k,tag_requests,link_url FROM arr_apps;
DROP TABLE arr_apps;
ALTER TABLE arr_apps_new RENAME TO arr_apps;
CREATE UNIQUE INDEX arr_apps_one_default ON arr_apps(kind,is_4k) WHERE is_default=1;
CREATE TRIGGER keep_searching_totals_new_app AFTER INSERT ON arr_apps BEGIN
 INSERT INTO keep_searching_totals(app_id,since_at) VALUES(NEW.id,strftime('%Y-%m-%dT%H:%M:%fZ','now'));
END;
