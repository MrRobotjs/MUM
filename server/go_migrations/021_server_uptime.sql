-- Uptime history for each server. Every health check is kept for 30 days;
-- hourly summaries and WebSocket connection events are kept for 90 days.
-- Time with no rows means MUM was not checking, never that the server was down.
CREATE TABLE server_checks (
 server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
 checked_at TEXT NOT NULL,
 online INTEGER NOT NULL CHECK(online IN (0,1)),
 response_ms INTEGER CHECK(response_ms IS NULL OR response_ms>=0),
 source TEXT NOT NULL CHECK(source IN ('check','activity'))
);
CREATE INDEX server_checks_server_time ON server_checks(server_id,checked_at);
CREATE INDEX server_checks_time ON server_checks(checked_at);

-- One row per server per UTC hour, added to by each check.
CREATE TABLE server_uptime_hours (
 server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
 hour TEXT NOT NULL,
 checks INTEGER NOT NULL DEFAULT 0 CHECK(checks>=0),
 up INTEGER NOT NULL DEFAULT 0 CHECK(up>=0 AND up<=checks),
 response_count INTEGER NOT NULL DEFAULT 0 CHECK(response_count>=0),
 response_sum INTEGER NOT NULL DEFAULT 0 CHECK(response_sum>=0),
 response_max INTEGER NOT NULL DEFAULT 0 CHECK(response_max>=0),
 PRIMARY KEY(server_id,hour)
);
CREATE INDEX server_uptime_hours_hour ON server_uptime_hours(hour);

-- The WebSocket connection's state from each moment until the next event:
-- connected, disconnected (MUM running but not connected) or stopped (not
-- observed).
CREATE TABLE server_socket_events (
 server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
 at TEXT NOT NULL,
 state TEXT NOT NULL CHECK(state IN ('connected','disconnected','stopped')),
 code TEXT CHECK(code IS NULL OR length(code) BETWEEN 1 AND 64)
);
CREATE INDEX server_socket_events_server_time ON server_socket_events(server_id,at);
CREATE INDEX server_socket_events_time ON server_socket_events(at);
