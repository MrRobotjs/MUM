-- Managing requests is a permission of its own: holders see and decide every
-- request and include Request Advanced and the Auto-Approve permissions.
-- Like Administrator, it works only for accounts with a MUM password.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('manage_requests','manage_requests','Can see and decide every request. Their own requests are approved automatically.');
