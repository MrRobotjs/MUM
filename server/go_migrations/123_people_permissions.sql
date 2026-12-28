-- Permissions to manage people and roles. A Manage permission is the sum of
-- the ones it includes. Nothing holds them yet: roles keep what they give.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('manage_users','manage_users','Can see, add, edit, link and delete users.'),
 ('view_users','view_users','Can see the user list, their accounts and the notes about them.'),
 ('create_users','create_users','Can add MUM accounts.'),
 ('edit_users','edit_users','Can change library access, expiration, request limits and notes, turn accounts on or off and sign people out.'),
 ('link_accounts','link_accounts','Can link media server accounts to people, move them and unlink them.'),
 ('delete_users','delete_users','Can delete people and their server accounts, and clear out inactive users.'),
 ('manage_roles','manage_roles','Can see, create, edit, delete and assign roles, and change what everyone can do.'),
 ('view_roles','view_roles','Can see roles, what they allow and who has them.'),
 ('create_roles','create_roles','Can create roles below their own.'),
 ('edit_roles','edit_roles','Can change the name, look, order and permissions of roles below their own.'),
 ('delete_roles','delete_roles','Can delete roles below their own.'),
 ('assign_roles','assign_roles','Can give and take away roles below their own.'),
 ('edit_everyone','edit_everyone','Can change what every account can do.');
UPDATE admin_permissions SET description='Every permission, also ones added later. Only the owner gives it.' WHERE id='admin';
