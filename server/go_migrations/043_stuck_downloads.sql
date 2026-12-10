-- Stuck downloads: each run reads a Radarr/Sonarr download queue, gives a
-- strike to downloads that stopped moving and, after enough strikes, removes
-- them from the queue and the download client and blocklists the release so
-- the next search picks another. Dry run (the default) only reports what it
-- would remove. Removals act for the administrator who turned them on.
CREATE TABLE arr_stuck_settings (
 server_id INTEGER PRIMARY KEY REFERENCES arr_servers(id) ON DELETE CASCADE,
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 dry_run INTEGER NOT NULL DEFAULT 1 CHECK(dry_run IN (0,1)),
 strikes INTEGER NOT NULL DEFAULT 3 CHECK(strikes BETWEEN 1 AND 10),
 max_size_gb INTEGER NOT NULL DEFAULT 25 CHECK(max_size_gb BETWEEN 1 AND 1000),
 max_download_minutes INTEGER NOT NULL DEFAULT 120 CHECK(max_download_minutes BETWEEN 0 AND 10080),
 search_again INTEGER NOT NULL DEFAULT 1 CHECK(search_again IN (0,1)),
 remove_failed_imports INTEGER NOT NULL DEFAULT 0 CHECK(remove_failed_imports IN (0,1)),
 interval_minutes INTEGER NOT NULL DEFAULT 10 CHECK(interval_minutes BETWEEN 5 AND 1440),
 authorized_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 run_state TEXT NOT NULL DEFAULT 'idle' CHECK(run_state IN ('idle','running')),
 runner_id TEXT,
 next_run_at TEXT,
 last_started_at TEXT,
 last_finished_at TEXT,
 updated_at TEXT NOT NULL,
 CHECK(run_state='idle' OR runner_id IS NOT NULL)
);
CREATE INDEX arr_stuck_settings_due ON arr_stuck_settings(next_run_at) WHERE enabled=1 AND run_state='idle';

-- Downloads in the queue at the last run: how much was left, their strikes
-- and whether Radarr/Sonarr couldn't import them.
CREATE TABLE arr_stuck_items (
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 download_key TEXT NOT NULL CHECK(length(download_key) BETWEEN 1 AND 200),
 title TEXT NOT NULL CHECK(length(title) <= 300),
 size_left INTEGER NOT NULL CHECK(size_left >= 0),
 strikes INTEGER NOT NULL CHECK(strikes >= 0),
 failed_import INTEGER NOT NULL DEFAULT 0 CHECK(failed_import IN (0,1)),
 first_seen_at TEXT NOT NULL,
 seen_at TEXT NOT NULL,
 PRIMARY KEY(server_id,download_key)
);

-- What was removed, or would have been in a dry run. A removed release that
-- comes back within 7 days is removed again at once.
CREATE TABLE arr_stuck_removals (
 id INTEGER PRIMARY KEY,
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 download_key TEXT NOT NULL CHECK(length(download_key) BETWEEN 1 AND 200),
 title TEXT NOT NULL CHECK(length(title) <= 300),
 reason TEXT NOT NULL CHECK(reason IN ('stalled','no_progress','failed_import','returned')),
 outcome TEXT NOT NULL CHECK(outcome IN ('removed','would_remove','gone','failed','unconfirmed')),
 strikes INTEGER NOT NULL CHECK(strikes >= 0),
 occurred_at TEXT NOT NULL
);
CREATE INDEX arr_stuck_removals_server ON arr_stuck_removals(server_id,id);
CREATE INDEX arr_stuck_removals_key ON arr_stuck_removals(server_id,download_key,occurred_at);

-- The newest runs per server, for the run log.
CREATE TABLE arr_stuck_runs (
 id INTEGER PRIMARY KEY,
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 started_at TEXT NOT NULL,
 finished_at TEXT NOT NULL,
 checked INTEGER NOT NULL CHECK(checked >= 0),
 struck INTEGER NOT NULL CHECK(struck >= 0),
 removed INTEGER NOT NULL CHECK(removed >= 0),
 failed_imports INTEGER NOT NULL CHECK(failed_imports >= 0),
 code TEXT NOT NULL CHECK(code IN ('checked','removed','failed','stopped')),
 message TEXT NOT NULL DEFAULT '' CHECK(length(message) <= 200)
);
CREATE INDEX arr_stuck_runs_server ON arr_stuck_runs(server_id,id);
