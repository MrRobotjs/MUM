CREATE TABLE arr_uptime_hours (
 server_id INTEGER NOT NULL REFERENCES arr_servers(id) ON DELETE CASCADE,
 hour TEXT NOT NULL,
 checks INTEGER NOT NULL CHECK(checks > 0),
 up INTEGER NOT NULL CHECK(up >= 0 AND up <= checks),
 PRIMARY KEY(server_id,hour)
);
CREATE INDEX arr_uptime_hours_hour ON arr_uptime_hours(hour);
