-- Every play history import run is kept: who started it, how it ended, what
-- it read and added, and the span, accounts and kinds of the plays it added.
-- history_import_runs stays the current run's progress.
CREATE TABLE history_import_log (
 id INTEGER PRIMARY KEY,
 server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
 source TEXT NOT NULL CHECK(source IN ('server','tautulli')),
 started_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 state TEXT NOT NULL CHECK(state IN ('running','completed','failed','stopped')),
 started_at TEXT NOT NULL,
 finished_at TEXT,
 total INTEGER NOT NULL DEFAULT 0 CHECK(total>=0),
 read_count INTEGER NOT NULL DEFAULT 0 CHECK(read_count>=0),
 added INTEGER NOT NULL DEFAULT 0 CHECK(added>=0),
 already_stored INTEGER NOT NULL DEFAULT 0 CHECK(already_stored>=0),
 already_recorded INTEGER NOT NULL DEFAULT 0 CHECK(already_recorded>=0),
 unknown_accounts INTEGER NOT NULL DEFAULT 0 CHECK(unknown_accounts>=0),
 accounts INTEGER NOT NULL DEFAULT 0 CHECK(accounts>=0),
 media TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(media) AND json_type(media)='object'),
 oldest_play TEXT,
 newest_play TEXT,
 error_code TEXT CHECK(error_code IS NULL OR length(error_code) BETWEEN 1 AND 64)
);
CREATE INDEX history_import_log_server ON history_import_log(server_id, id);
CREATE UNIQUE INDEX history_import_log_one_running ON history_import_log(server_id) WHERE state='running';

-- The last whole-server run each server already has, with the plays stored
-- since it started.
INSERT INTO history_import_log(server_id,source,state,started_at,finished_at,total,read_count,added,already_stored,already_recorded,unknown_accounts,error_code,accounts,media,oldest_play,newest_play)
SELECT r.server_id,'server',r.state,r.started_at,r.finished_at,r.total,r.read_count,r.added,r.already_stored,r.already_recorded,r.unknown_accounts,r.error_code,
 (SELECT count(DISTINCT h.account_id) FROM history_imports h WHERE h.server_id=r.server_id AND h.imported_at>=r.started_at),
 (SELECT coalesce(json_group_object(kind,n),'{}') FROM (SELECT coalesce(h.media_type,'other') AS kind,count(*) AS n FROM history_imports h WHERE h.server_id=r.server_id AND h.imported_at>=r.started_at GROUP BY 1)),
 (SELECT min(h.viewed_at) FROM history_imports h WHERE h.server_id=r.server_id AND h.imported_at>=r.started_at),
 (SELECT max(h.viewed_at) FROM history_imports h WHERE h.server_id=r.server_id AND h.imported_at>=r.started_at)
FROM history_import_runs r WHERE r.account_id IS NULL;
