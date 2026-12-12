CREATE TABLE arr_search_settings_new (
 server_id INTEGER PRIMARY KEY REFERENCES arr_servers(id) ON DELETE CASCADE,
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 missing_per_run INTEGER NOT NULL DEFAULT 1 CHECK(missing_per_run BETWEEN 0 AND 50),
 upgrades_per_run INTEGER NOT NULL DEFAULT 0 CHECK(upgrades_per_run BETWEEN 0 AND 50),
 interval_minutes INTEGER NOT NULL DEFAULT 15 CHECK(interval_minutes BETWEEN 1 AND 10080),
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
INSERT INTO arr_search_settings_new SELECT * FROM arr_search_settings;
DROP TABLE arr_search_settings;
ALTER TABLE arr_search_settings_new RENAME TO arr_search_settings;
CREATE INDEX arr_search_settings_due ON arr_search_settings(next_run_at) WHERE enabled=1 AND run_state='idle';
