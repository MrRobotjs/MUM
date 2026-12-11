-- Issues have their own page. An issue has a subject and may be about a title
-- on a media server, about a server, or about neither. A public issue can be
-- read by anyone who may view issues; a private one only by its reporter and
-- administrators. An anonymous issue hides the reporter's name from other
-- members; administrators always see it. Account issues are always private.
-- The same problem may be reported more than once. Viewing and reporting
-- issues are permissions that @everyone holds unless they are turned off.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('view_issues','view_issues','Can see other people''s public issues.'),
 ('report_issues','report_issues','Can report issues.');

-- @everyone may hold every permission except Administrator.
CREATE TABLE everyone_permissions_new (
    permission_id TEXT PRIMARY KEY REFERENCES admin_permissions(id) ON DELETE CASCADE
        CHECK (permission_id IN ('request_movies','request_series','request_4k_movies','request_4k_series','view_issues','report_issues'))
);
INSERT INTO everyone_permissions_new(permission_id) SELECT permission_id FROM everyone_permissions;
DROP TABLE everyone_permissions;
ALTER TABLE everyone_permissions_new RENAME TO everyone_permissions;
CREATE TRIGGER everyone_permissions_insert_revision AFTER INSERT ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
CREATE TRIGGER everyone_permissions_delete_revision AFTER DELETE ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
INSERT INTO everyone_permissions(permission_id) VALUES('view_issues'),('report_issues');

-- Dropping the issues table removes its posts, notices and their receipts, so
-- they are kept aside and restored.
CREATE TABLE media_issue_posts_kept AS SELECT * FROM media_issue_posts;
CREATE TABLE issue_notices_kept AS SELECT * FROM admin_notifications WHERE issue_id IS NOT NULL;
CREATE TABLE issue_receipts_kept AS SELECT r.* FROM admin_notification_receipts r JOIN admin_notifications n ON n.id=r.notification_id WHERE n.issue_id IS NOT NULL;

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
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','fixed','wont_fix')),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 CHECK((title_id IS NOT NULL AND kind IN ('video','audio','subtitles','other')) OR (title_id IS NULL AND kind IN ('playback','connection','account','requests','other'))),
 CHECK(kind <> 'account' OR visibility = 'private')
);
-- Earlier issues were seen only by their reporters and administrators, so
-- they stay private.
INSERT INTO media_issues_new(id,subject,title_id,reported_by,kind,visibility,season_number,episode_number,status,revision,created_at,updated_at)
 SELECT id,CASE kind WHEN 'video' THEN 'Video problem' WHEN 'audio' THEN 'Audio problem' WHEN 'subtitles' THEN 'Subtitle problem' ELSE 'Other problem' END,
  title_id,reported_by,kind,'private',season_number,episode_number,status,revision,created_at,updated_at FROM media_issues;
DROP TABLE media_issues;
ALTER TABLE media_issues_new RENAME TO media_issues;
CREATE INDEX media_issues_status ON media_issues(status, updated_at);
CREATE INDEX media_issues_reporter ON media_issues(reported_by, id);
CREATE INDEX media_issues_title ON media_issues(title_id) WHERE title_id IS NOT NULL;

INSERT INTO media_issue_posts SELECT * FROM media_issue_posts_kept;
INSERT INTO admin_notifications SELECT * FROM issue_notices_kept;
INSERT INTO admin_notification_receipts SELECT * FROM issue_receipts_kept;
DROP TABLE media_issue_posts_kept;
DROP TABLE issue_notices_kept;
DROP TABLE issue_receipts_kept;
