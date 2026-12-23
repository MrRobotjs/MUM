ALTER TABLE arr_apps ADD COLUMN request_deletion TEXT NOT NULL DEFAULT 'mum'
 CHECK(request_deletion IN ('mum','both','ask'));

-- A successful lookup alone cannot establish who added the title.
ALTER TABLE request_handoffs ADD COLUMN added_by_request INTEGER NOT NULL DEFAULT 0
 CHECK(added_by_request IN (0,1));
CREATE TRIGGER forget_request_addition AFTER UPDATE OF url,api_key,is_4k ON arr_apps
 WHEN OLD.url<>NEW.url OR OLD.api_key<>NEW.api_key OR OLD.is_4k<>NEW.is_4k
 BEGIN
  UPDATE request_handoffs SET added_by_request=0 WHERE app_id=OLD.id;
 END;

-- A lost reply or interrupted removal needs review before clearing the request.
CREATE TABLE request_removals (
 request_id INTEGER PRIMARY KEY REFERENCES media_requests(id) ON DELETE CASCADE,
 operation TEXT NOT NULL UNIQUE,
 state TEXT NOT NULL CHECK(state IN ('sending','uncertain','removed')),
 started_at INTEGER NOT NULL
);
