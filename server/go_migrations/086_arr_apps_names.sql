-- Radarr and Sonarr connections are called Arr apps everywhere: on screen,
-- in the API and in the database. Tables move to the names of the features
-- that own them (Keep searching, Stuck downloads) and every column pointing
-- at an app is called app_id. Renames keep rows, foreign keys and triggers.

ALTER TABLE arr_servers RENAME TO arr_apps;
DROP INDEX arr_servers_one_default;
CREATE UNIQUE INDEX arr_apps_one_default ON arr_apps(kind,is_4k) WHERE is_default=1;

ALTER TABLE arr_search_settings RENAME TO keep_searching_settings;
ALTER TABLE keep_searching_settings RENAME COLUMN server_id TO app_id;
DROP INDEX arr_search_settings_due;
CREATE INDEX keep_searching_settings_due ON keep_searching_settings(next_run_at) WHERE enabled=1 AND run_state='idle';

ALTER TABLE arr_search_state RENAME TO keep_searching_state;
ALTER TABLE keep_searching_state RENAME COLUMN server_id TO app_id;

ALTER TABLE arr_search_counts RENAME TO keep_searching_counts;
ALTER TABLE keep_searching_counts RENAME COLUMN server_id TO app_id;

ALTER TABLE arr_search_runs RENAME TO keep_searching_runs;
ALTER TABLE keep_searching_runs RENAME COLUMN server_id TO app_id;
DROP INDEX arr_search_runs_server;
CREATE INDEX keep_searching_runs_app ON keep_searching_runs(app_id,id);

DROP TRIGGER arr_search_totals_new_server;
ALTER TABLE arr_search_totals RENAME TO keep_searching_totals;
ALTER TABLE keep_searching_totals RENAME COLUMN server_id TO app_id;
CREATE TRIGGER keep_searching_totals_new_app AFTER INSERT ON arr_apps BEGIN
 INSERT INTO keep_searching_totals(app_id,since_at) VALUES(NEW.id,strftime('%Y-%m-%dT%H:%M:%fZ','now'));
END;

ALTER TABLE arr_stuck_settings RENAME TO stuck_downloads_settings;
ALTER TABLE stuck_downloads_settings RENAME COLUMN server_id TO app_id;
DROP INDEX arr_stuck_settings_due;
CREATE INDEX stuck_downloads_settings_due ON stuck_downloads_settings(next_run_at) WHERE enabled=1 AND run_state='idle';

ALTER TABLE arr_stuck_items RENAME TO stuck_downloads_items;
ALTER TABLE stuck_downloads_items RENAME COLUMN server_id TO app_id;

ALTER TABLE arr_stuck_removals RENAME TO stuck_downloads_removals;
ALTER TABLE stuck_downloads_removals RENAME COLUMN server_id TO app_id;
DROP INDEX arr_stuck_removals_server;
DROP INDEX arr_stuck_removals_key;
CREATE INDEX stuck_downloads_removals_app ON stuck_downloads_removals(app_id,id);
CREATE INDEX stuck_downloads_removals_key ON stuck_downloads_removals(app_id,download_key,occurred_at);

ALTER TABLE arr_stuck_runs RENAME TO stuck_downloads_runs;
ALTER TABLE stuck_downloads_runs RENAME COLUMN server_id TO app_id;
DROP INDEX arr_stuck_runs_server;
CREATE INDEX stuck_downloads_runs_app ON stuck_downloads_runs(app_id,id);

ALTER TABLE arr_uptime_hours RENAME COLUMN server_id TO app_id;

ALTER TABLE request_handoffs RENAME COLUMN server_id TO app_id;
DROP INDEX request_handoffs_searching;
CREATE INDEX request_handoffs_searching ON request_handoffs(app_id, stage);
ALTER TABLE media_requests RENAME COLUMN server_id TO app_id;

UPDATE media_requests SET failure_code='ARR_APP_MISSING' WHERE failure_code='ARR_SERVER_MISSING';
