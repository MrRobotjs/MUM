-- Keep searching runs three passes: missing titles, titles below their
-- quality cutoff, and upgrades of titles that already meet it. Each pass has
-- its own batch, cooldown, rolling-hour cap and tag filter. Old settings are
-- carried over: a missing batch of 0 turns the missing pass off, the old
-- upgrade batch becomes the cutoff pass, the forget period becomes whole
-- cooldown days, and a release delay becomes the grace after release.
-- Daily schedule rules are dropped.
CREATE TABLE keep_searching_settings_new (
 app_id INTEGER PRIMARY KEY REFERENCES arr_apps(id) ON DELETE CASCADE,
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 missing_enabled INTEGER NOT NULL DEFAULT 1 CHECK(missing_enabled IN (0,1)),
 batch_size INTEGER NOT NULL DEFAULT 2 CHECK(batch_size BETWEEN 1 AND 250),
 sleep_interval_mins INTEGER NOT NULL DEFAULT 30 CHECK(sleep_interval_mins BETWEEN 1 AND 525600),
 hourly_cap INTEGER NOT NULL DEFAULT 4 CHECK(hourly_cap BETWEEN 0 AND 10000),
 cooldown_days INTEGER NOT NULL DEFAULT 14 CHECK(cooldown_days BETWEEN 0 AND 3650),
 post_release_grace_hrs INTEGER NOT NULL DEFAULT 6 CHECK(post_release_grace_hrs BETWEEN 0 AND 8760),
 missing_hot_retry_window_hrs INTEGER NOT NULL DEFAULT 0 CHECK(missing_hot_retry_window_hrs BETWEEN 0 AND 8760),
 missing_hot_retry_interval_hrs INTEGER NOT NULL DEFAULT 2 CHECK(missing_hot_retry_interval_hrs BETWEEN 0 AND 8760),
 queue_limit INTEGER NOT NULL DEFAULT 0 CHECK(queue_limit BETWEEN 0 AND 10000),
 allowed_time_window TEXT NOT NULL DEFAULT '' CHECK(length(allowed_time_window) <= 200),
 search_order TEXT NOT NULL DEFAULT 'random' CHECK(search_order IN ('random','chronological')),
 tag_filter_include TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tag_filter_include) AND json_type(tag_filter_include)='array' AND json_array_length(tag_filter_include) <= 32),
 tag_filter_exclude TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tag_filter_exclude) AND json_type(tag_filter_exclude)='array' AND json_array_length(tag_filter_exclude) <= 32),
 tag_filter_missing_exclude TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tag_filter_missing_exclude) AND json_type(tag_filter_missing_exclude)='array' AND json_array_length(tag_filter_missing_exclude) <= 32),
 sonarr_search_mode TEXT NOT NULL DEFAULT 'episode' CHECK(sonarr_search_mode IN ('episode','season_context')),
 cutoff_enabled INTEGER NOT NULL DEFAULT 0 CHECK(cutoff_enabled IN (0,1)),
 cutoff_batch_size INTEGER NOT NULL DEFAULT 1 CHECK(cutoff_batch_size BETWEEN 1 AND 250),
 cutoff_cooldown_days INTEGER NOT NULL DEFAULT 21 CHECK(cutoff_cooldown_days BETWEEN 0 AND 3650),
 cutoff_hourly_cap INTEGER NOT NULL DEFAULT 1 CHECK(cutoff_hourly_cap BETWEEN 0 AND 10000),
 tag_filter_cutoff_exclude TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tag_filter_cutoff_exclude) AND json_type(tag_filter_cutoff_exclude)='array' AND json_array_length(tag_filter_cutoff_exclude) <= 32),
 upgrade_enabled INTEGER NOT NULL DEFAULT 0 CHECK(upgrade_enabled IN (0,1)),
 upgrade_batch_size INTEGER NOT NULL DEFAULT 1 CHECK(upgrade_batch_size BETWEEN 1 AND 5),
 upgrade_cooldown_days INTEGER NOT NULL DEFAULT 90 CHECK(upgrade_cooldown_days BETWEEN 7 AND 3650),
 upgrade_hourly_cap INTEGER NOT NULL DEFAULT 1 CHECK(upgrade_hourly_cap BETWEEN 0 AND 5),
 tag_filter_upgrade_exclude TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(tag_filter_upgrade_exclude) AND json_type(tag_filter_upgrade_exclude)='array' AND json_array_length(tag_filter_upgrade_exclude) <= 32),
 upgrade_sonarr_search_mode TEXT NOT NULL DEFAULT 'episode' CHECK(upgrade_sonarr_search_mode IN ('episode','season_context')),
 upgrade_series_window_size INTEGER NOT NULL DEFAULT 5 CHECK(upgrade_series_window_size BETWEEN 1 AND 100),
 missing_page_offset INTEGER NOT NULL DEFAULT 1 CHECK(missing_page_offset >= 1),
 cutoff_page_offset INTEGER NOT NULL DEFAULT 1 CHECK(cutoff_page_offset >= 1),
 upgrade_item_offset INTEGER NOT NULL DEFAULT 0 CHECK(upgrade_item_offset >= 0),
 upgrade_series_offset INTEGER NOT NULL DEFAULT 0 CHECK(upgrade_series_offset >= 0),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 run_state TEXT NOT NULL DEFAULT 'idle' CHECK(run_state IN ('idle','running')),
 runner_id TEXT,
 next_run_at TEXT,
 last_started_at TEXT,
 last_finished_at TEXT,
 updated_at TEXT NOT NULL,
 CHECK(run_state='idle' OR runner_id IS NOT NULL)
);
INSERT INTO keep_searching_settings_new(app_id,enabled,missing_enabled,batch_size,sleep_interval_mins,hourly_cap,cooldown_days,post_release_grace_hrs,queue_limit,
 tag_filter_exclude,sonarr_search_mode,cutoff_enabled,cutoff_batch_size,revision,run_state,runner_id,next_run_at,last_started_at,last_finished_at,updated_at)
SELECT app_id,enabled,missing_per_run>0,CASE WHEN missing_per_run>0 THEN missing_per_run ELSE 2 END,interval_minutes,hourly_cap,
 CAST(max(1,round(forget_hours/24.0)) AS INTEGER),CASE WHEN skip_unreleased=1 THEN release_delay_days*24 ELSE 6 END,coalesce(queue_limit,0),
 skip_tags,CASE WHEN search_by='episode' THEN 'episode' ELSE 'season_context' END,upgrades_per_run>0,max(upgrades_per_run,1),
 revision,run_state,runner_id,next_run_at,last_started_at,last_finished_at,updated_at
FROM keep_searching_settings;
DROP TABLE keep_searching_settings;
ALTER TABLE keep_searching_settings_new RENAME TO keep_searching_settings;
CREATE INDEX keep_searching_settings_due ON keep_searching_settings(next_run_at) WHERE enabled=1 AND run_state='idle';

-- Titles searched recently, per pass. The old upgrade list was the cutoff list.
CREATE TABLE keep_searching_state_new (
 app_id INTEGER NOT NULL REFERENCES arr_apps(id) ON DELETE CASCADE,
 list TEXT NOT NULL CHECK(list IN ('missing','cutoff','upgrade')),
 remote_key TEXT NOT NULL CHECK(length(remote_key) BETWEEN 1 AND 64),
 searched_at TEXT NOT NULL,
 PRIMARY KEY(app_id,list,remote_key)
);
INSERT INTO keep_searching_state_new(app_id,list,remote_key,searched_at)
SELECT app_id,CASE WHEN list='upgrade' THEN 'cutoff' ELSE list END,remote_key,searched_at FROM keep_searching_state;
DROP TABLE keep_searching_state;
ALTER TABLE keep_searching_state_new RENAME TO keep_searching_state;

-- Each search sent, by pass, for the rolling-hour caps; rows older than a day
-- are pruned.
DROP TABLE keep_searching_counts;
CREATE TABLE keep_searching_sends (
 app_id INTEGER NOT NULL REFERENCES arr_apps(id) ON DELETE CASCADE,
 pass TEXT NOT NULL CHECK(pass IN ('missing','cutoff','upgrade')),
 sent_at TEXT NOT NULL
);
CREATE INDEX keep_searching_sends_pass ON keep_searching_sends(app_id,pass,sent_at);
