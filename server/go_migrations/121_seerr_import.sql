-- What an import from Seerr already brought in. The key is Seerr's number for it
-- and when it was made, so another Seerr's entries are never taken for the same.
-- A row outlives the request or issue it made: deleted ones don't come back.
CREATE TABLE seerr_imported (
 kind TEXT NOT NULL CHECK(kind IN ('request','issue')),
 source_key TEXT NOT NULL CHECK(length(source_key) BETWEEN 1 AND 64),
 request_id INTEGER REFERENCES media_requests(id) ON DELETE SET NULL,
 issue_id INTEGER REFERENCES media_issues(id) ON DELETE SET NULL,
 PRIMARY KEY(kind,source_key),
 CHECK(kind='request' AND issue_id IS NULL OR kind='issue' AND request_id IS NULL)
) WITHOUT ROWID;
CREATE INDEX seerr_imported_request ON seerr_imported(request_id) WHERE request_id IS NOT NULL;
CREATE INDEX seerr_imported_issue ON seerr_imported(issue_id) WHERE issue_id IS NOT NULL;

-- How the last import ended and what it added.
CREATE TABLE seerr_last_import (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 state TEXT NOT NULL CHECK(state IN ('completed','failed','stopped')),
 finished_at TEXT NOT NULL,
 requests INTEGER NOT NULL CHECK(requests>=0),
 issues INTEGER NOT NULL CHECK(issues>=0),
 blocked_titles INTEGER NOT NULL CHECK(blocked_titles>=0),
 people_skipped INTEGER NOT NULL CHECK(people_skipped>=0)
);

-- Lists of requests and issues go by when they were made, which imported ones
-- keep, instead of by number.
CREATE INDEX media_requests_created ON media_requests(created_at,id);
CREATE INDEX media_issues_created ON media_issues(created_at,id);
