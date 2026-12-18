-- Stuck downloads and removals keep the movie or series they belong to, as
-- Radarr and Sonarr report it with the queue: its name, the year or episode,
-- and a poster on one of the fixed image hosts.
ALTER TABLE arr_stuck_items ADD COLUMN media_name TEXT CHECK(media_name IS NULL OR length(media_name) BETWEEN 1 AND 300);
ALTER TABLE arr_stuck_items ADD COLUMN media_detail TEXT CHECK(media_detail IS NULL OR length(media_detail) BETWEEN 1 AND 20);
ALTER TABLE arr_stuck_items ADD COLUMN poster TEXT CHECK(poster IS NULL OR length(poster) BETWEEN 1 AND 300);
ALTER TABLE arr_stuck_removals ADD COLUMN media_name TEXT CHECK(media_name IS NULL OR length(media_name) BETWEEN 1 AND 300);
ALTER TABLE arr_stuck_removals ADD COLUMN media_detail TEXT CHECK(media_detail IS NULL OR length(media_detail) BETWEEN 1 AND 20);
ALTER TABLE arr_stuck_removals ADD COLUMN poster TEXT CHECK(poster IS NULL OR length(poster) BETWEEN 1 AND 300);
