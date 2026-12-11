-- People with the same problem say "me too" and follow an issue: they may
-- reply in its thread and hear when an administrator replies or changes its
-- status. Administrators can close an issue as a duplicate of another; the
-- duplicate's reporter and followers then follow the other issue.

-- Dropping the issues table removes its posts, notices and their receipts, so
-- they are kept aside and restored.
CREATE TABLE media_issue_posts_kept AS SELECT * FROM media_issue_posts;
CREATE TABLE issue_notices_kept AS SELECT * FROM admin_notifications WHERE issue_id IS NOT NULL;
CREATE TABLE issue_receipts_kept AS SELECT r.* FROM admin_notification_receipts r JOIN admin_notifications n ON n.id=r.notification_id WHERE n.issue_id IS NOT NULL;
DROP TABLE media_issue_posts;

-- An issue closed as a duplicate names the other issue while that exists.
CREATE TABLE media_issues_new (
 id INTEGER PRIMARY KEY,
 subject TEXT NOT NULL CHECK(length(subject) BETWEEN 1 AND 120),
 title_id INTEGER REFERENCES request_titles(id) ON DELETE CASCADE,
 server_id INTEGER REFERENCES media_servers(id) ON DELETE SET NULL,
 reported_by TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 kind TEXT NOT NULL CHECK(kind IN ('video','audio','subtitles','playback','connection','account','requests','other')),
 visibility TEXT NOT NULL DEFAULT 'public' CHECK(visibility IN ('public','private')),
 anonymous INTEGER NOT NULL DEFAULT 0 CHECK(anonymous IN (0,1)),
 season_number INTEGER CHECK(season_number IS NULL OR (title_id IS NOT NULL AND season_number BETWEEN 0 AND 1000)),
 episode_number INTEGER CHECK(episode_number IS NULL OR (season_number IS NOT NULL AND episode_number BETWEEN 1 AND 10000)),
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','fixed','wont_fix','duplicate')),
 duplicate_of INTEGER REFERENCES media_issues_new(id) ON DELETE SET NULL,
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 CHECK((title_id IS NOT NULL AND kind IN ('video','audio','subtitles','other')) OR (title_id IS NULL AND kind IN ('playback','connection','account','requests','other'))),
 CHECK(kind <> 'account' OR visibility = 'private'),
 CHECK(duplicate_of IS NULL OR (status = 'duplicate' AND duplicate_of <> id))
);
INSERT INTO media_issues_new(id,subject,title_id,server_id,reported_by,kind,visibility,anonymous,season_number,episode_number,status,revision,created_at,updated_at)
 SELECT id,subject,title_id,server_id,reported_by,kind,visibility,anonymous,season_number,episode_number,status,revision,created_at,updated_at FROM media_issues;
DROP TABLE media_issues;
ALTER TABLE media_issues_new RENAME TO media_issues;
CREATE INDEX media_issues_status ON media_issues(status, updated_at);
CREATE INDEX media_issues_reporter ON media_issues(reported_by, id);
CREATE INDEX media_issues_title ON media_issues(title_id) WHERE title_id IS NOT NULL;
CREATE INDEX media_issues_duplicate ON media_issues(duplicate_of) WHERE duplicate_of IS NOT NULL;

-- A duplicate post names the issue it was closed in favour of.
CREATE TABLE media_issue_posts (
 id INTEGER PRIMARY KEY,
 issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
 author_uuid TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 kind TEXT NOT NULL CHECK(kind IN ('message','open','fixed','wont_fix','reopened','duplicate')),
 body TEXT CHECK(body IS NULL OR length(body) BETWEEN 1 AND 2000),
 duplicate_of INTEGER REFERENCES media_issues(id) ON DELETE SET NULL,
 created_at TEXT NOT NULL,
 CHECK(kind <> 'message' OR body IS NOT NULL),
 CHECK(duplicate_of IS NULL OR kind = 'duplicate')
);
CREATE INDEX media_issue_posts_issue ON media_issue_posts(issue_id, id);
CREATE INDEX media_issue_posts_duplicate ON media_issue_posts(duplicate_of) WHERE duplicate_of IS NOT NULL;

INSERT INTO media_issue_posts(id,issue_id,author_uuid,kind,body,created_at) SELECT id,issue_id,author_uuid,kind,body,created_at FROM media_issue_posts_kept;
INSERT INTO admin_notifications SELECT * FROM issue_notices_kept;
INSERT INTO admin_notification_receipts SELECT * FROM issue_receipts_kept;
DROP TABLE media_issue_posts_kept;
DROP TABLE issue_notices_kept;
DROP TABLE issue_receipts_kept;

CREATE TABLE media_issue_followers (
 issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 created_at TEXT NOT NULL,
 PRIMARY KEY(issue_id, user_uuid)
) WITHOUT ROWID;
CREATE INDEX media_issue_followers_user ON media_issue_followers(user_uuid);
