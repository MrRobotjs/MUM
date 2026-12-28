-- Permissions for invites, subscriptions and the list of blocked titles. A
-- Manage permission is the sum of the ones it includes. Nothing holds the new
-- ones yet: roles keep what they give.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('block_titles','block_titles','Can block titles nobody should request, and unblock them.'),
 ('manage_invites','manage_invites','Can see, create, change and revoke invites, and settle sign-ups that got stuck.'),
 ('view_invites','view_invites','Can see invites and who used them.'),
 ('create_invites','create_invites','Can make new invites and copy their links.'),
 ('edit_invites','edit_invites','Can change existing invites.'),
 ('revoke_invites','revoke_invites','Can stop invites from working, and archive and delete them.'),
 ('settle_sign_ups','settle_sign_ups','Can finish or cancel sign-ups that got stuck.'),
 ('manage_subscriptions','manage_subscriptions','Can see and change plans, manage who is on them and set up payments.'),
 ('view_subscriptions','view_subscriptions','Can see plans, members and who still has to pay.'),
 ('edit_plans','edit_plans','Can create, change and archive plans.'),
 ('manage_members','manage_members','Can put people on a plan, mark them as paid, move or end them.'),
 ('payment_settings','payment_settings','Can change how payments work and connect Stripe.');

-- Manage Requests now includes Block Titles. Whoever has it gets the
-- permissions it stood for until now instead, still only with a MUM password,
-- so nobody gains Block Titles. Permissions given on their own keep their rules.
CREATE TEMP TABLE request_grants (id TEXT PRIMARY KEY);
INSERT INTO request_grants VALUES ('view_requests'),('review_requests'),('delete_requests'),('remove_requested_media'),('advanced_requests'),
 ('auto_approve_movies'),('auto_approve_series'),('auto_approve_music'),('auto_approve_4k_movies'),('auto_approve_4k_series');

INSERT INTO role_password_grants
 SELECT r.role_id,g.id FROM admin_role_permissions r CROSS JOIN request_grants g
 WHERE r.permission_id='manage_requests'
 AND NOT EXISTS (SELECT 1 FROM admin_role_permissions p WHERE p.role_id=r.role_id AND p.permission_id=g.id);
INSERT INTO everyone_password_grants
 SELECT id FROM request_grants WHERE EXISTS (SELECT 1 FROM everyone_permissions WHERE permission_id='manage_requests')
 AND NOT EXISTS (SELECT 1 FROM everyone_permissions WHERE permission_id=id);
INSERT INTO admin_role_permissions
 SELECT r.role_id,g.id FROM admin_role_permissions r CROSS JOIN request_grants g
 WHERE r.permission_id='manage_requests'
 AND NOT EXISTS (SELECT 1 FROM admin_role_permissions p WHERE p.role_id=r.role_id AND p.permission_id=g.id);
INSERT INTO everyone_permissions
 SELECT id FROM request_grants WHERE EXISTS (SELECT 1 FROM everyone_permissions WHERE permission_id='manage_requests')
 AND NOT EXISTS (SELECT 1 FROM everyone_permissions WHERE permission_id=id);
DROP TABLE request_grants;
DELETE FROM admin_role_permissions WHERE permission_id='manage_requests';
DELETE FROM everyone_permissions WHERE permission_id='manage_requests';
UPDATE admin_permissions SET description='Can see, review and delete requests, remove requested media where allowed, block titles, choose advanced options and have their own requests approved automatically.'
 WHERE id='manage_requests';
