-- Permissions for streams, history, addresses, libraries and media servers. A
-- Manage permission is the sum of the ones it includes. Nothing holds them
-- yet: roles keep what they give.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('manage_streams','manage_streams','Can see what everyone is watching and stop streams.'),
 ('view_streams','view_streams','Can see what everyone is watching now.'),
 ('stop_streams','stop_streams','Can stop the streams of people below their own role, with a message.'),
 ('manage_history','manage_history','Can see, delete and import history.'),
 ('view_history','view_history','Can see everyone''s history and the graphs.'),
 ('delete_history','delete_history','Can delete recorded plays.'),
 ('import_history','import_history','Can import older plays from a server or Tautulli.'),
 ('see_ip_addresses','see_ip_addresses','Can see addresses and places in streams, history and on the map.'),
 ('manage_libraries','manage_libraries','Can see and sync libraries.'),
 ('view_libraries','view_libraries','Can browse every library and its statistics.'),
 ('sync_libraries','sync_libraries','Can sync and refresh libraries, and clear saved items.'),
 ('manage_media_servers','manage_media_servers','Can see, add, change and remove media servers, and choose the language rules.'),
 ('view_media_servers','view_media_servers','Can see servers, their status and accounts.'),
 ('edit_media_servers','edit_media_servers','Can add servers and change their connection and schedule.'),
 ('remove_media_servers','remove_media_servers','Can remove servers from MUM.'),
 ('auto_languages','auto_languages','Can choose and run the audio and subtitle language rules.');
