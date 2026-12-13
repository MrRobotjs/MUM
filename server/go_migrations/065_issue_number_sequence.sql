CREATE TABLE issue_number_sequence (
 id INTEGER PRIMARY KEY CHECK(id=1),
 last_number INTEGER NOT NULL CHECK(last_number>=0)
);
INSERT INTO issue_number_sequence(id,last_number) SELECT 1,coalesce(max(id),0) FROM media_issues;
