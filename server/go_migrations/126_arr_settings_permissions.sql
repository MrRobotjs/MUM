-- Permissions for Arr apps and MUM's own settings. A Manage permission is the
-- sum of the ones it includes. Nothing holds them yet: roles keep what they
-- give.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('manage_arr_apps','manage_arr_apps','Can see, add, change and remove Arr apps, and run their searches and checks.'),
 ('view_arr_apps','view_arr_apps','Can see the Arr apps, their health and what was searched for.'),
 ('edit_arr_apps','edit_arr_apps','Can add Arr apps, change them and choose which take requests.'),
 ('remove_arr_apps','remove_arr_apps','Can remove Arr apps from MUM.'),
 ('keep_searching','keep_searching','Can change the Keep searching settings and search now.'),
 ('stuck_downloads','stuck_downloads','Can change the Stuck downloads settings and check now.'),
 ('manage_settings','manage_settings','Can change how MUM works and see its logs.'),
 ('general_settings','general_settings','Can change the app name, the Home page message and profiles.'),
 ('sign_in_settings','sign_in_settings','Can choose who can sign in, and how.'),
 ('discover_settings','discover_settings','Can set up Discover, TMDB and the default request limits.'),
 ('integrations_destinations','integrations_destinations','Can set up Discord, the map key and where MUM sends messages.'),
 ('system_settings','system_settings','Can change the network, sessions, job schedules, cache and API Debug logging.'),
 ('view_logs','view_logs','Can see recent activity and API Debug.');
