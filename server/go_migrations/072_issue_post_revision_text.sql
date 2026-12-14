ALTER TABLE media_issue_post_edits
    ADD COLUMN previous_body TEXT CHECK (previous_body IS NULL OR length(previous_body) BETWEEN 1 AND 2000);
