CREATE TABLE media_issue_details_edits (
    issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
    revision INTEGER NOT NULL CHECK (revision > 1),
    edited_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
    edited_at TEXT NOT NULL,
    public INTEGER NOT NULL CHECK (public IN (0, 1)),
    before_details TEXT NOT NULL CHECK (json_valid(before_details)),
    after_details TEXT NOT NULL CHECK (json_valid(after_details)),
    PRIMARY KEY (issue_id, revision)
) WITHOUT ROWID;
