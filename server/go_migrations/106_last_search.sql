-- When Keep searching last sent a search for each app. The run log keeps only
-- the newest runs, so it can't answer this for long. Filled in from the runs
-- and searched titles still on record.
ALTER TABLE keep_searching_totals ADD COLUMN last_searched_at TEXT;
UPDATE keep_searching_totals SET last_searched_at=(SELECT max(at) FROM (
 SELECT app_id,finished_at AS at FROM keep_searching_runs WHERE missing_searched+upgrades_searched>0
 UNION ALL SELECT app_id,searched_at FROM keep_searching_state) known WHERE known.app_id=keep_searching_totals.app_id);
