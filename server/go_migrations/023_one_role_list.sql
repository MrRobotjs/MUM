-- One ranked role list for everyone. Roles that only labelled people join the
-- list below every role with permissions, keeping their order and looks. A
-- role's permissions decide what it does; a role without any is a label.

-- Make room below the existing roles.
UPDATE admin_roles SET position=position+(SELECT count(*) FROM user_roles);

INSERT INTO admin_roles(id,name,description,position,color,icon,badge_style)
SELECT r.id,
 CASE WHEN EXISTS(SELECT 1 FROM admin_roles a WHERE lower(a.name)=lower(r.name)) THEN r.name||' (2)' ELSE r.name END,
 r.description,
 (SELECT count(*) FROM user_roles o WHERE o.position<r.position OR (o.position=r.position AND o.id<r.id)),
 r.color,r.icon,r.badge_style
FROM user_roles r;

-- Roles given to a server account wait there until it has a MUM account.
CREATE TABLE service_account_roles (
 service_uuid TEXT NOT NULL REFERENCES service_accounts(uuid) ON DELETE CASCADE,
 role_id TEXT NOT NULL REFERENCES admin_roles(id) ON DELETE CASCADE,
 PRIMARY KEY(service_uuid, role_id)
);
CREATE INDEX service_account_roles_role ON service_account_roles(role_id, service_uuid);
CREATE TRIGGER service_account_roles_insert_revision AFTER INSERT ON service_account_roles BEGIN UPDATE admin_role_state SET revision=revision+1; END;
CREATE TRIGGER service_account_roles_delete_revision AFTER DELETE ON service_account_roles BEGIN UPDATE admin_role_state SET revision=revision+1; END;

INSERT OR IGNORE INTO admin_privileges(user_uuid,role_id)
SELECT m.user_uuid,m.role_id FROM identity_user_roles m JOIN identities i ON i.uuid=m.user_uuid WHERE i.kind IN ('owner','local');
INSERT OR IGNORE INTO admin_privileges(user_uuid,role_id)
SELECT l.user_uuid,m.role_id FROM identity_user_roles m JOIN service_links l ON l.service_uuid=m.user_uuid AND l.link_kind='owner';
INSERT OR IGNORE INTO service_account_roles(service_uuid,role_id)
SELECT m.user_uuid,m.role_id FROM identity_user_roles m JOIN service_accounts a ON a.uuid=m.user_uuid
 WHERE NOT EXISTS(SELECT 1 FROM service_links l WHERE l.service_uuid=m.user_uuid AND l.link_kind='owner');

DROP TRIGGER role_selector_identity_insert;
DROP TRIGGER role_selector_identity_delete;
DROP TRIGGER role_selector_identity_update;
DROP TRIGGER role_selector_human_update;
DROP TRIGGER role_selector_service_insert;
DROP TRIGGER role_selector_service_delete;
DROP TRIGGER role_selector_service_update;
DROP TRIGGER role_selector_server_update;
DROP TABLE identity_user_roles;
DROP TABLE user_roles;
DROP TABLE user_role_state;
DROP TABLE user_role_selector_state;

-- The owner hears when someone's administrator access starts: their first
-- MUM password while holding an administrator role, or an administrator role
-- arriving with a server account on an account that already has a password.
CREATE TABLE "admin_notifications_new" (
 id INTEGER PRIMARY KEY AUTOINCREMENT CHECK(id>0 AND id<=9007199254740991),
 notification_type TEXT NOT NULL CHECK(notification_type IN ('SERVER_NOT_SYNCED','ACCOUNT_EXPIRED','SERVICE_EXPIRED','ADMIN_ACCESS_STARTED')),
 occurred_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 audience TEXT NOT NULL CHECK(audience IN ('administrators','recipient')),
 recipient_uuid TEXT REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 server_id INTEGER REFERENCES media_servers(id) ON DELETE CASCADE,
 subject_uuid TEXT REFERENCES identities(uuid) ON DELETE CASCADE,
 expiry_revision INTEGER,
 resolved INTEGER NOT NULL DEFAULT 0 CHECK(resolved IN (0,1)),
 CHECK((audience='administrators' AND recipient_uuid IS NULL) OR (audience='recipient' AND recipient_uuid IS NOT NULL)),
 CHECK((notification_type='SERVER_NOT_SYNCED' AND server_id IS NOT NULL AND subject_uuid IS NULL AND expiry_revision IS NULL)
 OR (notification_type IN ('ACCOUNT_EXPIRED','SERVICE_EXPIRED') AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NOT NULL AND expiry_revision IS NOT NULL AND expiry_revision>0 AND typeof(expiry_revision)='integer')
 OR (notification_type='ADMIN_ACCESS_STARTED' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NOT NULL AND expiry_revision IS NULL))
);
INSERT INTO admin_notifications_new SELECT * FROM admin_notifications;
DROP TABLE admin_notifications;
ALTER TABLE admin_notifications_new RENAME TO admin_notifications;
CREATE UNIQUE INDEX admin_server_notice ON admin_notifications(server_id,notification_type) WHERE audience='administrators';
CREATE UNIQUE INDEX local_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='ACCOUNT_EXPIRED';
CREATE UNIQUE INDEX service_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='SERVICE_EXPIRED';
CREATE TRIGGER admin_notice_insert AFTER INSERT ON admin_notifications BEGIN UPDATE admin_notification_content SET revision=revision+1; END;
CREATE TRIGGER admin_notice_update AFTER UPDATE ON admin_notifications BEGIN UPDATE admin_notification_content SET revision=revision+1; END;
CREATE TRIGGER admin_notice_delete AFTER DELETE ON admin_notifications BEGIN UPDATE admin_notification_content SET revision=revision+1; END;
CREATE TRIGGER admin_notice_signal_insert AFTER INSERT ON admin_notifications BEGIN
 INSERT INTO admin_notification_signals VALUES(CASE WHEN NEW.audience='administrators' THEN 'administrators' ELSE NEW.recipient_uuid END,1)
 ON CONFLICT(scope) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER admin_notice_signal_delete AFTER DELETE ON admin_notifications BEGIN
 INSERT INTO admin_notification_signals VALUES(CASE WHEN OLD.audience='administrators' THEN 'administrators' ELSE OLD.recipient_uuid END,1)
 ON CONFLICT(scope) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER admin_notice_signal_update AFTER UPDATE ON admin_notifications BEGIN
 INSERT INTO admin_notification_signals VALUES(CASE WHEN OLD.audience='administrators' THEN 'administrators' ELSE OLD.recipient_uuid END,1)
 ON CONFLICT(scope) DO UPDATE SET revision=revision+1;
 INSERT INTO admin_notification_signals VALUES(CASE WHEN NEW.audience='administrators' THEN 'administrators' ELSE NEW.recipient_uuid END,1)
 ON CONFLICT(scope) DO UPDATE SET revision=revision+1;
END;

CREATE TRIGGER admin_access_started_password AFTER UPDATE OF password_hash ON user_accounts
WHEN NEW.kind='local' AND coalesce(OLD.password_hash,'')='' AND coalesce(NEW.password_hash,'')<>''
 AND EXISTS(SELECT 1 FROM admin_privileges g JOIN admin_role_permissions rp ON rp.role_id=g.role_id WHERE g.user_uuid=NEW.uuid AND rp.permission_id='admin')
 AND EXISTS(SELECT 1 FROM user_accounts WHERE kind='owner')
BEGIN
 INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,subject_uuid)
 VALUES('ADMIN_ACCESS_STARTED','recipient',(SELECT uuid FROM user_accounts WHERE kind='owner'),NEW.uuid);
END;

-- A server account's roles move onto the MUM account that owns it.
CREATE TRIGGER service_account_roles_move AFTER INSERT ON service_links WHEN NEW.link_kind='owner' BEGIN
 INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,subject_uuid)
 SELECT 'ADMIN_ACCESS_STARTED','recipient',o.uuid,u.uuid FROM user_accounts u JOIN user_accounts o ON o.kind='owner'
 WHERE u.uuid=NEW.user_uuid AND u.kind='local' AND coalesce(u.password_hash,'')<>''
  AND NOT EXISTS(SELECT 1 FROM admin_privileges g JOIN admin_role_permissions rp ON rp.role_id=g.role_id WHERE g.user_uuid=u.uuid AND rp.permission_id='admin')
  AND EXISTS(SELECT 1 FROM service_account_roles s JOIN admin_role_permissions rp ON rp.role_id=s.role_id WHERE s.service_uuid=NEW.service_uuid AND rp.permission_id='admin');
 INSERT OR IGNORE INTO admin_privileges(user_uuid,role_id) SELECT NEW.user_uuid,role_id FROM service_account_roles WHERE service_uuid=NEW.service_uuid;
 DELETE FROM service_account_roles WHERE service_uuid=NEW.service_uuid;
END;
CREATE TRIGGER service_account_roles_move_update AFTER UPDATE OF link_kind,user_uuid ON service_links WHEN NEW.link_kind='owner' BEGIN
 INSERT OR IGNORE INTO admin_privileges(user_uuid,role_id) SELECT NEW.user_uuid,role_id FROM service_account_roles WHERE service_uuid=NEW.service_uuid;
 DELETE FROM service_account_roles WHERE service_uuid=NEW.service_uuid;
END;
