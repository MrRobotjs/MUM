-- Keep searching: on each run a Radarr/Sonarr server is asked to search a
-- small batch of missing and below-cutoff titles, within an hourly cap.
-- Settings are revisioned for the settings form; run state is separate so a
-- running search never makes a save conflict.
CREATE TABLE arr_search_settings (
 server_id INTEGER PRIMARY KEY REFERENCES arr_servers(id) ON DELETE CASCADE,
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 missing_per_run INTEGER NOT NULL DEFAULT 1 CHECK(missing_per_run BETWEEN 0 AND 50),
 upgrades_per_run INTEGER NOT NULL DEFAULT 0 CHECK(upgrades_per_run BETWEEN 0 AND 50),
 interval_minutes INTEGER NOT NULL DEFAULT 15 CHECK(interval_minutes BETWEEN 5 AND 1440),
 hourly_cap INTEGER NOT NULL DEFAULT 20 CHECK(hourly_cap BETWEEN 1 AND 200),
 monitored_only INTEGER NOT NULL DEFAULT 1 CHECK(monitored_only IN (0,1)),
 skip_unreleased INTEGER NOT NULL DEFAULT 1 CHECK(skip_unreleased IN (0,1)),
 release_delay_days INTEGER NOT NULL DEFAULT 0 CHECK(release_delay_days BETWEEN 0 AND 365),
 forget_hours INTEGER NOT NULL DEFAULT 72 CHECK(forget_hours BETWEEN 1 AND 2160),
 queue_limit INTEGER CHECK(queue_limit IS NULL OR queue_limit BETWEEN 0 AND 10000),
 skip_tags TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(skip_tags) AND json_type(skip_tags)='array' AND json_array_length(skip_tags) <= 20),
 search_by TEXT NOT NULL DEFAULT 'season' CHECK(search_by IN ('season','show','episode')),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 run_state TEXT NOT NULL DEFAULT 'idle' CHECK(run_state IN ('idle','running')),
 runner_id TEXT,
 next_run_at TEXT,
 last_started_at TEXT,
 last_finished_at TEXT,
 updated_at TEXT NOT NULL,
 CHECK(run_state='idle' OR runner_id IS NOT NULL)
);
CREATE INDEX arr_search_settings_due ON arr_search_settings(next_run_at) WHERE enabled=1 AND run_state='idle';

-- Titles searched recently, skipped until the forget period passes.
CREATE TABLE arr_search_state (
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 list TEXT NOT NULL CHECK(list IN ('missing','upgrade')),
 remote_key TEXT NOT NULL CHECK(length(remote_key) BETWEEN 1 AND 64),
 searched_at TEXT NOT NULL,
 PRIMARY KEY(server_id,list,remote_key)
);

-- Search commands sent per server per UTC hour, for the hourly cap.
CREATE TABLE arr_search_counts (
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 hour TEXT NOT NULL CHECK(length(hour)=13),
 searches INTEGER NOT NULL CHECK(searches >= 0),
 PRIMARY KEY(server_id,hour)
);

-- The newest runs per server, for the run log.
CREATE TABLE arr_search_runs (
 id INTEGER PRIMARY KEY,
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 started_at TEXT NOT NULL,
 finished_at TEXT NOT NULL,
 missing_searched INTEGER NOT NULL CHECK(missing_searched >= 0),
 upgrades_searched INTEGER NOT NULL CHECK(upgrades_searched >= 0),
 code TEXT NOT NULL CHECK(code IN ('searched','nothing_to_search','cap_reached','queue_full','failed','stopped')),
 message TEXT NOT NULL DEFAULT '' CHECK(length(message) <= 200),
 titles TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(titles) AND json_type(titles)='array' AND json_array_length(titles) <= 100)
);
CREATE INDEX arr_search_runs_server ON arr_search_runs(server_id,id);
