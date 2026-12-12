CREATE TABLE arr_search_totals (
 server_id INTEGER PRIMARY KEY REFERENCES arr_servers(id) ON DELETE CASCADE,
 missing_total INTEGER NOT NULL DEFAULT 0 CHECK(missing_total >= 0),
 upgrade_total INTEGER NOT NULL DEFAULT 0 CHECK(upgrade_total >= 0),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 since_at TEXT NOT NULL
);

INSERT INTO arr_search_totals(server_id,since_at)
 SELECT id,strftime('%Y-%m-%dT%H:%M:%fZ','now') FROM arr_servers;

CREATE TRIGGER arr_search_totals_new_server AFTER INSERT ON arr_servers BEGIN
 INSERT INTO arr_search_totals(server_id,since_at) VALUES(NEW.id,strftime('%Y-%m-%dT%H:%M:%fZ','now'));
END;
