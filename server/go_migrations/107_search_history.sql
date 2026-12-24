-- Every title Keep searching searched for, kept for 30 days. The run log keeps
-- only the newest runs, most of which may have found nothing to search.
-- Filled in from the runs still on record.
CREATE TABLE keep_searching_history (
 id INTEGER PRIMARY KEY,
 app_id INTEGER NOT NULL REFERENCES arr_apps(id) ON DELETE CASCADE,
 title TEXT NOT NULL,
 pass TEXT NOT NULL CHECK(pass IN ('missing','cutoff','upgrade','request')),
 searched_at TEXT NOT NULL
);
CREATE INDEX keep_searching_history_app ON keep_searching_history(app_id,searched_at DESC,id);
INSERT INTO keep_searching_history(app_id,title,pass,searched_at)
SELECT r.app_id,
 CASE WHEN t.value LIKE '% (request)' OR t.value LIKE '% (upgrade)' THEN substr(t.value,1,length(t.value)-10)
  WHEN t.value LIKE '% (cutoff)' THEN substr(t.value,1,length(t.value)-9) ELSE t.value END,
 CASE WHEN t.value LIKE '% (request)' THEN 'request' WHEN t.value LIKE '% (upgrade)' THEN 'upgrade'
  WHEN t.value LIKE '% (cutoff)' THEN 'cutoff' ELSE 'missing' END,
 r.finished_at
FROM keep_searching_runs r, json_each(r.titles) t ORDER BY r.id,t.key;
