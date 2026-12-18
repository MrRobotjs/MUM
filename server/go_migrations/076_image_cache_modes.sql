-- Each media server, and TMDB artwork, either shares the global cache limit
-- or has a limit of its own. A server that is not cached at all keeps
-- media_servers.cache_images=0; TMDB artwork records that in tmdb_mode.
ALTER TABLE image_cache_server_limits ADD COLUMN mode TEXT NOT NULL DEFAULT 'global' CHECK(mode IN ('global','override'));
ALTER TABLE image_cache_settings ADD COLUMN tmdb_mode TEXT NOT NULL DEFAULT 'global' CHECK(tmdb_mode IN ('global','override','disabled'));
ALTER TABLE image_cache_settings ADD COLUMN tmdb_limit_mb INTEGER NOT NULL DEFAULT 1024 CHECK(tmdb_limit_mb BETWEEN 1 AND 1048576);

-- Limits that were managed per server become overrides with the same size.
INSERT INTO image_cache_server_limits(server_id,limit_mb)
 SELECT id,1024 FROM media_servers
 WHERE (SELECT mode FROM image_cache_settings WHERE singleton=1)='per_server'
  AND id NOT IN (SELECT server_id FROM image_cache_server_limits);
UPDATE image_cache_server_limits SET mode='override'
 WHERE (SELECT mode FROM image_cache_settings WHERE singleton=1)='per_server';
UPDATE image_cache_settings SET tmdb_mode='override' WHERE mode='per_server';

ALTER TABLE image_cache_settings DROP COLUMN mode;
