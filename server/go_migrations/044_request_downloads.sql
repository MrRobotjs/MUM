-- Download progress for sent requests: what Radarr or Sonarr is downloading
-- for each one, read from their download queues about once a minute. Sizes
-- are bytes; downloads counts distinct downloads (a season pack is one).
CREATE TABLE request_downloads (
 request_id INTEGER PRIMARY KEY REFERENCES media_requests(id) ON DELETE CASCADE,
 size INTEGER NOT NULL CHECK(size >= 0),
 size_left INTEGER NOT NULL CHECK(size_left >= 0 AND size_left <= size),
 downloads INTEGER NOT NULL CHECK(downloads > 0),
 state TEXT NOT NULL CHECK(state IN ('downloading','queued','stalled','importing','import_failed')),
 eta TEXT,
 seen_at TEXT NOT NULL
);
