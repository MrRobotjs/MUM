-- Move both kinds of grants before retiring the old permission.
INSERT INTO admin_permissions(id,name,description)
VALUES ('advanced_requests','advanced_requests','Can choose the app, quality profile, root folder and tags for a request.');

UPDATE admin_role_permissions SET permission_id='advanced_requests' WHERE permission_id='request_advanced';
UPDATE everyone_permissions SET permission_id='advanced_requests' WHERE permission_id='request_advanced';
DELETE FROM admin_permissions WHERE id='request_advanced';
