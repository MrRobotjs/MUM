CREATE TABLE media_issue_mentions (
 post_id INTEGER NOT NULL REFERENCES media_issue_posts(id) ON DELETE CASCADE,
 issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
 PRIMARY KEY (post_id, issue_id)
) WITHOUT ROWID;

CREATE INDEX media_issue_mentions_issue ON media_issue_mentions(issue_id, post_id);
