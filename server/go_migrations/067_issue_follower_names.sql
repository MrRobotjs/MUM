ALTER TABLE media_issue_followers ADD COLUMN name_public INTEGER NOT NULL DEFAULT 0 CHECK(name_public IN (0,1));

-- Earlier copies can survive without their source event. Only newer follows
-- can be verified as direct by their timestamp.
UPDATE media_issue_followers SET name_public=1
WHERE julianday(created_at) > (
 SELECT julianday(applied_at) FROM schema_migrations WHERE version='066_issue_access.sql'
);

DROP VIEW issue_subscriptions;
CREATE VIEW issue_subscriptions AS
WITH RECURSIVE subscriptions(issue_id,user_uuid,name_public) AS (
 SELECT issue_id,user_uuid,name_public FROM media_issue_followers
 UNION
 SELECT i.duplicate_of,i.reported_by,i.visibility='public' AND i.anonymous=0
 FROM media_issues i JOIN user_accounts u ON u.uuid=i.reported_by
 WHERE i.duplicate_of IS NOT NULL AND u.kind<>'owner'
 AND NOT (coalesce(u.password_hash,'')<>'' AND EXISTS (
  SELECT 1 FROM admin_privileges g JOIN admin_role_permissions p ON p.role_id=g.role_id
  WHERE g.user_uuid=u.uuid AND p.permission_id='admin'
 ))
 AND NOT EXISTS (SELECT 1 FROM media_issue_follow_opt_outs o WHERE o.issue_id=i.duplicate_of AND o.user_uuid=i.reported_by)
 UNION
 SELECT i.duplicate_of,s.user_uuid,s.name_public AND i.anonymous=0
 FROM subscriptions s JOIN media_issues i ON i.id=s.issue_id
 WHERE i.duplicate_of IS NOT NULL AND i.visibility='public'
 AND NOT EXISTS (SELECT 1 FROM media_issue_follow_opt_outs o WHERE o.issue_id=i.duplicate_of AND o.user_uuid=s.user_uuid)
)
SELECT s.issue_id,s.user_uuid,max(s.name_public) AS name_public
FROM subscriptions s JOIN media_issues i ON i.id=s.issue_id
WHERE s.user_uuid<>i.reported_by
GROUP BY s.issue_id,s.user_uuid;
