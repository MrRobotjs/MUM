-- Managing issues is a permission of its own: holders look after every issue
-- and include View Issues and Report Issues. Like Administrator, it works
-- only for accounts with a MUM password.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('manage_issues','manage_issues','Can see, answer, change and delete every issue, and see who reported anonymous ones.');
