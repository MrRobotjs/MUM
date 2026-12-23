-- Each catalogue pictures come from (TMDB, TVDB, Cover Art Archive) has a
-- cache mode and limit of its own. They used to share TMDB's, so each starts
-- with those.
CREATE TABLE image_cache_catalogue_limits (
 catalogue TEXT PRIMARY KEY CHECK(length(catalogue) BETWEEN 1 AND 40),
 mode TEXT NOT NULL DEFAULT 'global' CHECK(mode IN ('global','override','disabled')),
 limit_mb INTEGER NOT NULL DEFAULT 1024 CHECK(limit_mb BETWEEN 1 AND 1048576)
);
INSERT INTO image_cache_catalogue_limits(catalogue,mode,limit_mb)
 SELECT c.column1,s.tmdb_mode,s.tmdb_limit_mb FROM image_cache_settings s CROSS JOIN (VALUES('tmdb'),('tvdb'),('cover_art_archive')) c;
ALTER TABLE image_cache_settings DROP COLUMN tmdb_mode;
ALTER TABLE image_cache_settings DROP COLUMN tmdb_limit_mb;
