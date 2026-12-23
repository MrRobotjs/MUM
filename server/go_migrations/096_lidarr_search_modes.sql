-- How Keep searching looks for albums on Lidarr: one album at a time, or all
-- of an artist's albums together.
ALTER TABLE keep_searching_settings ADD COLUMN lidarr_search_mode TEXT NOT NULL DEFAULT 'album' CHECK(lidarr_search_mode IN ('album','artist_context'));
ALTER TABLE keep_searching_settings ADD COLUMN upgrade_lidarr_search_mode TEXT NOT NULL DEFAULT 'album' CHECK(upgrade_lidarr_search_mode IN ('album','artist_context'));
