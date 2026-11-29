-- A libraries refresh an administrator started from the server's Libraries
-- page: whether that one run also reads TV episodes and music tracks, in place
-- of the server's setting. Cleared when the run is claimed.
ALTER TABLE server_refresh_schedules ADD COLUMN requested_episodes_and_tracks INTEGER CHECK(requested_episodes_and_tracks IS NULL OR requested_episodes_and_tracks IN (0,1));
