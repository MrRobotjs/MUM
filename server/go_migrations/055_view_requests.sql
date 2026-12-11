-- Viewing requests is a permission of its own: holders see every request
-- without deciding them. Manage Requests includes it.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('view_requests','view_requests','Can see every request, without deciding them.');
