-- A run outside the allowed search window is recorded as such, and a run
-- started with Run now is marked so the hot retry interval doesn't hold it.
ALTER TABLE keep_searching_settings ADD COLUMN run_now INTEGER NOT NULL DEFAULT 0 CHECK(run_now IN (0,1));

CREATE TABLE keep_searching_runs_new (
 id INTEGER PRIMARY KEY,
 app_id INTEGER NOT NULL REFERENCES arr_apps(id) ON DELETE CASCADE,
 started_at TEXT NOT NULL,
 finished_at TEXT NOT NULL,
 missing_searched INTEGER NOT NULL CHECK(missing_searched >= 0),
 upgrades_searched INTEGER NOT NULL CHECK(upgrades_searched >= 0),
 code TEXT NOT NULL CHECK(code IN ('searched','nothing_to_search','cap_reached','queue_full','outside_window','failed','stopped')),
 message TEXT NOT NULL DEFAULT '' CHECK(length(message) <= 200),
 titles TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(titles) AND json_type(titles)='array' AND json_array_length(titles) <= 100)
);
INSERT INTO keep_searching_runs_new(id,app_id,started_at,finished_at,missing_searched,upgrades_searched,code,message,titles)
 SELECT id,app_id,started_at,finished_at,missing_searched,upgrades_searched,code,message,titles FROM keep_searching_runs;
DROP TABLE keep_searching_runs;
ALTER TABLE keep_searching_runs_new RENAME TO keep_searching_runs;
CREATE INDEX keep_searching_runs_app ON keep_searching_runs(app_id,id);
