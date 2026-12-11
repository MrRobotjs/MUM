-- Requesting for someone else is a permission of its own. Holders can request
-- a title for anyone who could request it themselves; Administrator includes
-- it. It is never held by @everyone.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('request_for_others','request_for_others','Can request titles for anyone who could request them.');
