-- Stale decisions and queued searches must never target a replacement request.
CREATE TABLE request_sequence (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 last_id INTEGER NOT NULL CHECK(last_id>=0)
);
INSERT INTO request_sequence SELECT 1,coalesce(max(id),0) FROM media_requests;
CREATE TRIGGER remember_request_id AFTER INSERT ON media_requests BEGIN
 UPDATE request_sequence SET last_id=max(last_id,NEW.id);
END;
