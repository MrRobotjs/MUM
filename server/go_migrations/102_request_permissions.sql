INSERT INTO admin_permissions(id,name,description) VALUES
 ('review_requests','review_requests','Can see, approve, decline and retry requests and receive request notifications.'),
 ('delete_requests','delete_requests','Can see and delete requests.'),
 ('remove_requested_media','remove_requested_media','Can also remove requested media when deleting a request if the Arr app allows it.');
UPDATE admin_permissions SET description='Can review and delete requests, remove requested media where allowed, choose advanced options and have their own requests approved automatically.'
 WHERE id='manage_requests';

-- Keep the password requirement on grants inherited from Manage Requests.
-- Explicit grants already on the role or @everyone keep their own rules.
CREATE TABLE role_password_grants (
    role_id TEXT NOT NULL,
    permission_id TEXT NOT NULL,
    PRIMARY KEY (role_id,permission_id),
    FOREIGN KEY (role_id,permission_id) REFERENCES admin_role_permissions(role_id,permission_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);
CREATE TABLE everyone_password_grants (
    permission_id TEXT PRIMARY KEY REFERENCES everyone_permissions(permission_id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);

-- Review includes View. Neither deletion nor media removal was part of the old grant.
CREATE TEMP TABLE request_grants (id TEXT PRIMARY KEY);
INSERT INTO request_grants VALUES ('review_requests'),('advanced_requests'),('auto_approve_movies'),
 ('auto_approve_series'),('auto_approve_music'),('auto_approve_4k_movies'),('auto_approve_4k_series');

INSERT INTO role_password_grants
 SELECT r.role_id,g.id FROM admin_role_permissions r CROSS JOIN request_grants g
 WHERE r.permission_id='manage_requests'
 AND NOT EXISTS (SELECT 1 FROM admin_role_permissions p WHERE p.role_id=r.role_id AND p.permission_id=g.id);
INSERT INTO everyone_password_grants
 SELECT id FROM request_grants WHERE EXISTS (SELECT 1 FROM everyone_permissions WHERE permission_id='manage_requests')
 AND NOT EXISTS (SELECT 1 FROM everyone_permissions WHERE permission_id=id);
DROP TABLE request_grants;

INSERT INTO admin_role_permissions SELECT role_id,permission_id FROM role_password_grants;
INSERT INTO everyone_permissions SELECT permission_id FROM everyone_password_grants;
DELETE FROM admin_role_permissions WHERE permission_id='manage_requests';
DELETE FROM everyone_permissions WHERE permission_id='manage_requests';
