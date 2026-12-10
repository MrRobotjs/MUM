-- Discover is a feature an administrator turns on for browsing movies and
-- shows. Requests sit under it, one switch per media type, and each needs its
-- Radarr or Sonarr; browsing alone needs neither.
CREATE TABLE discover_settings (
 singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 request_movies INTEGER NOT NULL DEFAULT 0 CHECK(request_movies IN (0,1)),
 request_tv INTEGER NOT NULL DEFAULT 0 CHECK(request_tv IN (0,1)),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(typeof(revision)='integer' AND revision > 0),
 updated_at TEXT
);
INSERT INTO discover_settings(singleton,enabled,request_movies,request_tv,revision,updated_at)
 SELECT 1,enabled,enabled AND movies,enabled AND tv,revision,updated_at FROM request_settings WHERE singleton=1;
DROP TABLE request_settings;

-- When Radarr or Sonarr last reported having a request's files; it marks the
-- request ready when no media server has a library of that type.
ALTER TABLE request_handoffs ADD COLUMN arr_ready_at TEXT;
