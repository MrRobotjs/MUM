-- Reporting an issue that is closed as a duplicate follows the original for
-- every reporter, whatever their permissions; following still stops for
-- anyone who opted out of the original.
DROP VIEW issue_subscriptions;
CREATE VIEW issue_subscriptions AS
WITH RECURSIVE subscriptions(issue_id,user_uuid,name_public) AS (
 SELECT issue_id,user_uuid,name_public FROM media_issue_followers
 UNION
 SELECT i.duplicate_of,i.reported_by,i.visibility='public' AND i.anonymous=0
 FROM media_issues i
 WHERE i.duplicate_of IS NOT NULL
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
