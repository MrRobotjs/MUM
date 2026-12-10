-- Issue reports: someone tells administrators that a title on a media server
-- has a problem. Each issue is a thread of posts; status changes are posts
-- too, so the thread shows who changed what. Only one issue per problem
-- (title, kind, season and episode) can be open at a time.
CREATE TABLE media_issues (
 id INTEGER PRIMARY KEY,
 title_id INTEGER NOT NULL REFERENCES request_titles(id) ON DELETE CASCADE,
 reported_by TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('video','audio','subtitles','other')),
 season_number INTEGER CHECK(season_number IS NULL OR season_number BETWEEN 0 AND 1000),
 episode_number INTEGER CHECK(episode_number IS NULL OR (season_number IS NOT NULL AND episode_number BETWEEN 1 AND 10000)),
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','fixed','wont_fix')),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX media_issues_one_open ON media_issues(title_id, kind, coalesce(season_number, -1), coalesce(episode_number, -1)) WHERE status = 'open';
CREATE INDEX media_issues_status ON media_issues(status, updated_at);
CREATE INDEX media_issues_reporter ON media_issues(reported_by, id);

CREATE TABLE media_issue_posts (
 id INTEGER PRIMARY KEY,
 issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
 author_uuid TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 kind TEXT NOT NULL CHECK(kind IN ('message','open','fixed','wont_fix','reopened')),
 body TEXT CHECK(body IS NULL OR length(body) BETWEEN 1 AND 2000),
 created_at TEXT NOT NULL,
 CHECK(kind <> 'message' OR body IS NOT NULL)
);
CREATE INDEX media_issue_posts_issue ON media_issue_posts(issue_id, id);
