CREATE TABLE media_issue_posts_new (
 id INTEGER PRIMARY KEY,
 issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
 author_uuid TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 kind TEXT NOT NULL CHECK(kind IN ('message','open','fixed','not_planned','reopened','duplicate','progress')),
 body TEXT CHECK(body IS NULL OR length(body) BETWEEN 1 AND 2000),
 duplicate_of INTEGER REFERENCES media_issues(id) ON DELETE SET NULL,
 created_at TEXT NOT NULL,
 CHECK(kind <> 'message' OR body IS NOT NULL),
 CHECK(kind <> 'progress' OR body IN ('open','backlog','todo','in_progress','in_review')),
 CHECK(duplicate_of IS NULL OR kind = 'duplicate')
);
INSERT INTO media_issue_posts_new SELECT id,issue_id,author_uuid,CASE WHEN kind='wont_fix' THEN 'not_planned' ELSE kind END,body,duplicate_of,created_at FROM media_issue_posts;
DROP TABLE media_issue_posts;
ALTER TABLE media_issue_posts_new RENAME TO media_issue_posts;
CREATE INDEX media_issue_posts_issue ON media_issue_posts(issue_id, id);
CREATE INDEX media_issue_posts_duplicate ON media_issue_posts(duplicate_of) WHERE duplicate_of IS NOT NULL;
