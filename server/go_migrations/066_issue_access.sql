ALTER TABLE media_issues ADD COLUMN conversation_locked INTEGER NOT NULL DEFAULT 0 CHECK(conversation_locked IN (0,1));

CREATE TABLE media_issue_follow_opt_outs (
 issue_id INTEGER NOT NULL REFERENCES media_issues(id) ON DELETE CASCADE,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 PRIMARY KEY(issue_id,user_uuid)
) WITHOUT ROWID;
CREATE INDEX media_issue_follow_opt_outs_user ON media_issue_follow_opt_outs(user_uuid);

CREATE VIEW issue_subscriptions AS
WITH RECURSIVE subscriptions(issue_id,user_uuid) AS (
 SELECT issue_id,user_uuid FROM media_issue_followers
 UNION
 SELECT i.duplicate_of,i.reported_by
 FROM media_issues i JOIN user_accounts u ON u.uuid=i.reported_by
 WHERE i.duplicate_of IS NOT NULL AND u.kind<>'owner'
 AND NOT (coalesce(u.password_hash,'')<>'' AND EXISTS (
  SELECT 1 FROM admin_privileges g JOIN admin_role_permissions p ON p.role_id=g.role_id
  WHERE g.user_uuid=u.uuid AND p.permission_id='admin'
 ))
 AND NOT EXISTS (SELECT 1 FROM media_issue_follow_opt_outs o WHERE o.issue_id=i.duplicate_of AND o.user_uuid=i.reported_by)
 UNION
 SELECT i.duplicate_of,s.user_uuid
 FROM subscriptions s JOIN media_issues i ON i.id=s.issue_id
 WHERE i.duplicate_of IS NOT NULL AND i.visibility='public'
 AND NOT EXISTS (SELECT 1 FROM media_issue_follow_opt_outs o WHERE o.issue_id=i.duplicate_of AND o.user_uuid=s.user_uuid)
)
SELECT s.issue_id,s.user_uuid FROM subscriptions s JOIN media_issues i ON i.id=s.issue_id WHERE s.user_uuid<>i.reported_by;

-- Preserve prior unfollows when deriving subscriptions from existing links.
INSERT INTO media_issue_follow_opt_outs(issue_id,user_uuid)
SELECT s.issue_id,s.user_uuid FROM issue_subscriptions s
WHERE NOT EXISTS (
 SELECT 1 FROM media_issue_followers f WHERE f.issue_id=s.issue_id AND f.user_uuid=s.user_uuid
);

-- Closing as a duplicate used the same timestamp for the event and each copied follow.
DELETE FROM media_issue_followers AS f WHERE EXISTS (
 SELECT 1 FROM media_issue_posts p
 WHERE p.kind='duplicate' AND p.duplicate_of=f.issue_id AND p.created_at=f.created_at
);

ALTER TABLE notification_deliveries ADD COLUMN issue_id INTEGER REFERENCES media_issues(id) ON DELETE CASCADE;
CREATE INDEX notification_deliveries_issue ON notification_deliveries(issue_id) WHERE issue_id IS NOT NULL;

-- Older deliveries contain rendered text and have no issue association.
UPDATE notification_deliveries SET body='{"embeds":[{"title":"Issue reported","description":"An issue was reported."}],"allowed_mentions":{"parse":[]}}'
WHERE trigger='ISSUE_OPENED';
