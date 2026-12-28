-- @everyone can hold every permission a role can, Administrator included.
-- Dropping the table also drops what refers to it, so that is kept aside.
CREATE TABLE everyone_password_grants_kept AS SELECT * FROM everyone_password_grants;
CREATE TABLE everyone_permissions_new (
    permission_id TEXT PRIMARY KEY REFERENCES admin_permissions(id) ON DELETE CASCADE
);
INSERT INTO everyone_permissions_new(permission_id) SELECT permission_id FROM everyone_permissions;
DROP TABLE everyone_permissions;
ALTER TABLE everyone_permissions_new RENAME TO everyone_permissions;
CREATE TRIGGER everyone_permissions_insert_revision AFTER INSERT ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
CREATE TRIGGER everyone_permissions_delete_revision AFTER DELETE ON everyone_permissions BEGIN UPDATE admin_role_state SET revision=revision+1; END;
DELETE FROM everyone_password_grants;
INSERT INTO everyone_password_grants(permission_id) SELECT permission_id FROM everyone_password_grants_kept;
DROP TABLE everyone_password_grants_kept;
UPDATE admin_role_state SET revision=revision+1;

-- Administrator access starts without a MUM password when administrators may
-- sign in with a media server login or their linked Discord account.
DROP TRIGGER admin_access_started_password;
CREATE TRIGGER admin_access_started_password AFTER UPDATE OF password_hash ON user_accounts
WHEN NEW.kind='local' AND coalesce(OLD.password_hash,'')='' AND coalesce(NEW.password_hash,'')<>''
 AND NOT EXISTS(SELECT 1 FROM settings WHERE key='SERVICE_SIGN_IN_ADMINS' AND value='true')
 AND NOT (NEW.discord_user_id IS NOT NULL AND EXISTS(SELECT 1 FROM discord_settings WHERE singleton=1 AND oauth_enabled=1 AND sign_in_enabled=1 AND sign_in_admins=1))
 AND EXISTS(SELECT 1 FROM admin_privileges g JOIN admin_role_permissions rp ON rp.role_id=g.role_id WHERE g.user_uuid=NEW.uuid AND rp.permission_id='admin')
 AND EXISTS(SELECT 1 FROM user_accounts WHERE kind='owner')
BEGIN
 INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,subject_uuid)
 VALUES('ADMIN_ACCESS_STARTED','recipient',(SELECT uuid FROM user_accounts WHERE kind='owner'),NEW.uuid);
END;

DROP TRIGGER service_account_roles_move;
CREATE TRIGGER service_account_roles_move AFTER INSERT ON service_links WHEN NEW.link_kind='owner' BEGIN
 INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,subject_uuid)
 SELECT 'ADMIN_ACCESS_STARTED','recipient',o.uuid,u.uuid FROM user_accounts u JOIN user_accounts o ON o.kind='owner'
 WHERE u.uuid=NEW.user_uuid AND u.kind='local' AND (coalesce(u.password_hash,'')<>''
   OR EXISTS(SELECT 1 FROM settings WHERE key='SERVICE_SIGN_IN_ADMINS' AND value='true')
   OR u.discord_user_id IS NOT NULL AND EXISTS(SELECT 1 FROM discord_settings WHERE singleton=1 AND oauth_enabled=1 AND sign_in_enabled=1 AND sign_in_admins=1))
  AND NOT EXISTS(SELECT 1 FROM admin_privileges g JOIN admin_role_permissions rp ON rp.role_id=g.role_id WHERE g.user_uuid=u.uuid AND rp.permission_id='admin')
  AND EXISTS(SELECT 1 FROM service_account_roles s JOIN admin_role_permissions rp ON rp.role_id=s.role_id WHERE s.service_uuid=NEW.service_uuid AND rp.permission_id='admin');
 INSERT OR IGNORE INTO admin_privileges(user_uuid,role_id) SELECT NEW.user_uuid,role_id FROM service_account_roles WHERE service_uuid=NEW.service_uuid;
 DELETE FROM service_account_roles WHERE service_uuid=NEW.service_uuid;
END;
