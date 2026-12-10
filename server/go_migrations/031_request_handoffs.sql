-- Approved requests are handed to Radarr or Sonarr by a background worker.
-- One row per approved request records how far the hand-off got:
--   queued      nothing has been sent; the next attempt starts by looking the title up
--   adding      an add was about to be sent; its outcome is unknown until the
--               title is looked up again, and it is never sent blindly a second time
--   monitoring  the title exists remotely and is being set to monitored
--   done        the server has the title monitored
-- The server is fixed on the first attempt so a lost reply is checked on the
-- server that received it. A runner holds a row while it works on it.
CREATE TABLE request_handoffs (
 request_id INTEGER PRIMARY KEY REFERENCES media_requests(id) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('radarr','sonarr')),
 server_id INTEGER REFERENCES arr_servers(id) ON DELETE SET NULL,
 stage TEXT NOT NULL DEFAULT 'queued' CHECK(stage IN ('queued','adding','monitoring','done')),
 remote_id INTEGER CHECK(remote_id IS NULL OR remote_id > 0),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts >= 0),
 next_attempt_at TEXT,
 runner_id TEXT,
 lease_until TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE INDEX request_handoffs_due ON request_handoffs(stage, next_attempt_at);
