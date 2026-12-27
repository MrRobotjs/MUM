-- Plays imported from Tautulli say when they started and stopped and what
-- they played on. started_at is set only on those. playing_until is the start
-- plus the watched and paused time: a play resumed on another day stops days
-- later without having played all that time.
ALTER TABLE history_imports ADD COLUMN started_at TEXT;
ALTER TABLE history_imports ADD COLUMN stopped_at TEXT;
ALTER TABLE history_imports ADD COLUMN playing_until TEXT;
ALTER TABLE history_imports ADD COLUMN watched_seconds INTEGER CHECK(watched_seconds IS NULL OR watched_seconds>=0);
ALTER TABLE history_imports ADD COLUMN paused_seconds INTEGER CHECK(paused_seconds IS NULL OR paused_seconds>=0);
ALTER TABLE history_imports ADD COLUMN parent_item_id TEXT CHECK(parent_item_id IS NULL OR length(parent_item_id) BETWEEN 1 AND 256);
ALTER TABLE history_imports ADD COLUMN client TEXT CHECK(client IS NULL OR length(client) BETWEEN 1 AND 128);
ALTER TABLE history_imports ADD COLUMN device_name TEXT CHECK(device_name IS NULL OR length(device_name) BETWEEN 1 AND 256);
ALTER TABLE history_imports ADD COLUMN platform TEXT CHECK(platform IS NULL OR length(platform) BETWEEN 1 AND 64);
ALTER TABLE history_imports ADD COLUMN ip_address TEXT CHECK(ip_address IS NULL OR length(ip_address) BETWEEN 2 AND 45);
ALTER TABLE history_imports ADD COLUMN play_method TEXT CHECK(play_method IS NULL OR play_method IN ('direct_play','direct_stream','transcode'));
ALTER TABLE history_imports ADD COLUMN source_resolution TEXT CHECK(source_resolution IS NULL OR length(source_resolution) BETWEEN 2 AND 8);
ALTER TABLE history_imports ADD COLUMN stream_resolution TEXT CHECK(stream_resolution IS NULL OR length(stream_resolution) BETWEEN 2 AND 8);
CREATE INDEX history_imports_started ON history_imports(started_at) WHERE started_at IS NOT NULL;
-- The statistics read a server's plays from a date on.
CREATE INDEX history_imports_server_viewed ON history_imports(server_id,viewed_at);

-- Plays MUM already had that a run filled in with details.
ALTER TABLE history_import_runs ADD COLUMN updated INTEGER NOT NULL DEFAULT 0 CHECK(updated>=0);
ALTER TABLE history_import_log ADD COLUMN updated INTEGER NOT NULL DEFAULT 0 CHECK(updated>=0);
