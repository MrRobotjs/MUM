-- Badges are facts a server reports about one of its accounts: downloads,
-- Plex Home, sharing back and owning the Plex server. Each service type has its
-- own look for each badge; a NULL colour follows the colour of the server the
-- account is on. Only server sync gives or removes badges.
CREATE TABLE service_badges (
 service_type TEXT NOT NULL CHECK(service_type IN ('plex','jellyfin','emby','kavita','audiobookshelf','komga','romm')),
 badge TEXT NOT NULL CHECK(badge IN ('downloads','home_user','shares_back','server_owner')),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 100),
 description TEXT,
 color TEXT CHECK(color IS NULL OR (length(color)=7 AND color GLOB '#[0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f]')),
 icon TEXT,
 badge_style TEXT NOT NULL DEFAULT 'default' CHECK(badge_style IN ('default','fill','outline')),
 PRIMARY KEY(service_type, badge),
 CHECK(badge='downloads' OR service_type='plex')
);
CREATE TABLE service_account_badges (
 service_uuid TEXT NOT NULL REFERENCES service_accounts(uuid) ON DELETE CASCADE,
 badge TEXT NOT NULL CHECK(badge IN ('downloads','home_user','shares_back','server_owner')),
 PRIMARY KEY(service_uuid, badge)
);
CREATE TABLE service_badge_state (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0 AND typeof(revision)='integer')
);
INSERT INTO service_badge_state(singleton,revision) VALUES(1,1);
CREATE TRIGGER service_badge_update_revision AFTER UPDATE ON service_badges BEGIN
 UPDATE service_badge_state SET revision=revision+1;
END;

-- Looks carry over from the automatic roles. A colour never changed from its
-- default follows the server's colour from now on.
INSERT INTO service_badges(service_type,badge,name,description,color,icon,badge_style)
SELECT t.value,'downloads',coalesce(r.name,'Downloads'),
 CASE WHEN r.description IS NULL OR r.description='Last explicitly observed provider download permission; not proof of current access.' THEN 'Allowed to download from this server.' ELSE r.description END,
 CASE WHEN lower(coalesce(r.color,'')) IN ('','#808080','#3b82f6') THEN NULL ELSE r.color END,
 coalesce(r.icon,'fa-solid fa-download'),coalesce(r.badge_style,'default')
FROM json_each('["plex","jellyfin","emby","kavita","audiobookshelf","komga","romm"]') t
LEFT JOIN download_role d ON d.singleton=1 LEFT JOIN user_roles r ON r.id=d.role_id;

INSERT INTO service_badges(service_type,badge,name,description,color,icon,badge_style)
SELECT 'plex',k.badge,coalesce(r.name,k.name),coalesce(r.description,k.description),
 CASE WHEN lower(coalesce(r.color,'')) IN ('','#808080',k.color) THEN NULL ELSE r.color END,
 coalesce(r.icon,k.icon),coalesce(r.badge_style,k.style)
FROM (SELECT 'home_user' badge,'Home User' name,'Plex Home User with managed access' description,'#a855f7' color,'fa-solid fa-house' icon,'default' style,
  (SELECT role_id FROM relationship_roles WHERE kind='home_user') role_id
 UNION ALL SELECT 'shares_back','Shares Back','User shares their library back with you','#22c55e','fa-solid fa-share','default',
  (SELECT role_id FROM relationship_roles WHERE kind='shares_back')
 UNION ALL SELECT 'server_owner','Owner','Owns this Plex server.','#f59e0b','fa-solid fa-crown','outline',
  (SELECT role_id FROM plex_owner_role)) k
LEFT JOIN user_roles r ON r.id=k.role_id;

-- Members carry over for server accounts on a service type with that badge.
INSERT OR IGNORE INTO service_account_badges(service_uuid,badge)
SELECT m.user_uuid,'downloads' FROM identity_user_roles m JOIN download_role d ON d.role_id=m.role_id
 JOIN service_accounts a ON a.uuid=m.user_uuid JOIN media_servers s ON s.id=a.server_id
 WHERE s.service_type IN ('plex','jellyfin','emby','kavita','audiobookshelf','komga','romm');
INSERT OR IGNORE INTO service_account_badges(service_uuid,badge)
SELECT m.user_uuid,k.kind FROM identity_user_roles m JOIN relationship_roles k ON k.role_id=m.role_id
 JOIN service_accounts a ON a.uuid=m.user_uuid JOIN media_servers s ON s.id=a.server_id WHERE s.service_type='plex';
INSERT OR IGNORE INTO service_account_badges(service_uuid,badge)
SELECT m.user_uuid,'server_owner' FROM identity_user_roles m JOIN plex_owner_role o ON o.role_id=m.role_id
 JOIN service_accounts a ON a.uuid=m.user_uuid JOIN media_servers s ON s.id=a.server_id WHERE s.service_type='plex';

-- The automatic roles and their registries are replaced by badges.
DROP TRIGGER download_definition_update;
DROP TABLE download_observations;
DROP TABLE download_role;
DROP TABLE download_role_state;
DROP TABLE relationship_roles;
DROP TABLE plex_owner_role;
DELETE FROM user_roles WHERE is_auto_managed=1;
