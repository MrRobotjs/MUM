-- Which media types can be requested follows the Radarr and Sonarr apps
-- that take requests, so Discover no longer stores its own switches.
ALTER TABLE discover_settings DROP COLUMN request_movies;
ALTER TABLE discover_settings DROP COLUMN request_tv;
