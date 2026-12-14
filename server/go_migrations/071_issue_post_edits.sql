ALTER TABLE media_issue_posts ADD COLUMN revision INTEGER NOT NULL DEFAULT 1 CHECK (revision >= 1);

CREATE TABLE media_issue_post_edits (
    post_id INTEGER NOT NULL REFERENCES media_issue_posts(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision > 1),
    edited_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
    edited_at TEXT NOT NULL,
    PRIMARY KEY (post_id, revision)
) WITHOUT ROWID;
