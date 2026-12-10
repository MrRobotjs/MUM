-- Requests are a feature an administrator turns on. While they are off,
-- Discover, requests and request notices are unavailable; nothing is deleted.
-- Each media type can be turned off on its own, but one stays on while
-- requests are on.
CREATE TABLE request_settings (
 singleton INTEGER PRIMARY KEY CHECK(singleton = 1),
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 movies INTEGER NOT NULL DEFAULT 1 CHECK(movies IN (0,1)),
 tv INTEGER NOT NULL DEFAULT 1 CHECK(tv IN (0,1)),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(typeof(revision)='integer' AND revision > 0),
 updated_at TEXT,
 CHECK(enabled = 0 OR movies + tv >= 1)
);
INSERT INTO request_settings(singleton) VALUES(1);
