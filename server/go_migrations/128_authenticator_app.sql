-- An authenticator app adds a 6-digit code to signing in.

-- The key in authenticator.key encrypts the secrets below. Its fingerprint is
-- kept here, so a lost key is noticed and never quietly replaced.
CREATE TABLE authenticator_key_metadata (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 key_hash TEXT NOT NULL CHECK(length(key_hash)=64)
);
-- One authenticator app per account. last_step is the time step of the last
-- code used, so no code works twice. wrong_codes counts the wrong ones since
-- the last right one; after every fifth, codes wait until locked_until.
CREATE TABLE account_authenticators (
 user_uuid TEXT PRIMARY KEY REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 secret BLOB NOT NULL,
 enabled_at TEXT NOT NULL,
 last_step INTEGER NOT NULL CHECK(last_step>=0),
 wrong_codes INTEGER NOT NULL DEFAULT 0 CHECK(wrong_codes>=0),
 locked_until TEXT
) WITHOUT ROWID;
-- An authenticator app being set up, in the session that confirmed who it is.
CREATE TABLE authenticator_setups (
 user_uuid TEXT PRIMARY KEY REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 session_id TEXT NOT NULL REFERENCES app_sessions(id) ON DELETE CASCADE,
 secret BLOB NOT NULL,
 expires_at TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX authenticator_setups_session ON authenticator_setups(session_id);
-- The recovery codes left, each as a keyed hash. A used one is deleted.
CREATE TABLE account_recovery_codes (
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 code_hash TEXT NOT NULL CHECK(length(code_hash)=64),
 PRIMARY KEY(user_uuid,code_hash)
) WITHOUT ROWID;
-- A sign-in that was accepted and still needs the code. It is no session and
-- opens nothing.
CREATE TABLE sign_in_code_checks (
 token_hash TEXT PRIMARY KEY CHECK(length(token_hash)=64),
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 sign_in_origin TEXT NOT NULL CHECK(sign_in_origin IN ('password','service','discord')),
 via_service_uuid TEXT REFERENCES service_accounts(uuid) ON DELETE CASCADE,
 via_discord_id TEXT,
 audit_action TEXT NOT NULL,
 remember_device INTEGER NOT NULL CHECK(remember_device IN (0,1)),
 expires_at TEXT NOT NULL
) WITHOUT ROWID;
CREATE INDEX sign_in_code_checks_user ON sign_in_code_checks(user_uuid);
CREATE INDEX sign_in_code_checks_expiry ON sign_in_code_checks(expires_at);

-- People are told when their authenticator app changes or wrong codes are
-- entered. Dropping the notices also removes what hangs on them, so that is
-- kept aside and restored. The triggers on other tables that add notices are
-- recreated unchanged.
CREATE TABLE admin_notification_receipts_kept AS SELECT * FROM admin_notification_receipts;
CREATE TABLE device_notices_kept AS SELECT * FROM device_notices;
CREATE TABLE device_deliveries_kept AS SELECT * FROM device_deliveries;
DROP TRIGGER admin_access_started_password;
DROP TRIGGER service_account_roles_move;

CREATE TABLE "admin_notifications_new" (
 id INTEGER PRIMARY KEY AUTOINCREMENT CHECK(id>0 AND id<=9007199254740991),
 notification_type TEXT NOT NULL CHECK(notification_type IN ('SERVER_NOT_SYNCED','ACCOUNT_EXPIRED','SERVICE_EXPIRED','ADMIN_ACCESS_STARTED','REQUEST_PENDING','REQUEST_FAILED','REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE','ISSUE_OPENED','ISSUE_REPLY','ISSUE_UPDATED','SUBSCRIPTION_ENDING','SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED','SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_STARTED','SUBSCRIPTION_PAYMENT_PROBLEM','SERVER_DOWN','SERVER_UP','INVITATION_USED','AUTHENTICATOR_ON','AUTHENTICATOR_OFF','AUTHENTICATOR_REMOVED','RECOVERY_CODE_USED','RECOVERY_CODES_MADE','WRONG_SIGN_IN_CODES')),
 occurred_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
 audience TEXT NOT NULL CHECK(audience IN ('administrators','recipient')),
 recipient_uuid TEXT REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 server_id INTEGER REFERENCES media_servers(id) ON DELETE CASCADE,
 subject_uuid TEXT REFERENCES identities(uuid) ON DELETE CASCADE,
 expiry_revision INTEGER,
 resolved INTEGER NOT NULL DEFAULT 0 CHECK(resolved IN (0,1)),
 request_id INTEGER REFERENCES media_requests(id) ON DELETE CASCADE,
 issue_id INTEGER REFERENCES media_issues(id) ON DELETE CASCADE,
 member_id INTEGER REFERENCES plan_members(id) ON DELETE CASCADE,
 checkout_id TEXT REFERENCES stripe_checkouts(id) ON DELETE CASCADE,
 job_id TEXT REFERENCES provisioning_jobs(id) ON DELETE CASCADE,
 CHECK((audience='administrators' AND recipient_uuid IS NULL) OR (audience='recipient' AND recipient_uuid IS NOT NULL)),
 CHECK((notification_type LIKE 'SUBSCRIPTION_%')=(member_id IS NOT NULL OR notification_type IN ('SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_PAYMENT_PROBLEM'))),
 CHECK((notification_type='SUBSCRIPTION_PAYMENT_PROBLEM')=(checkout_id IS NOT NULL)),
 CHECK((notification_type='INVITATION_USED')=(job_id IS NOT NULL)),
 CHECK((notification_type='SERVER_NOT_SYNCED' AND server_id IS NOT NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('SERVER_DOWN','SERVER_UP') AND audience='administrators' AND server_id IS NOT NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type='INVITATION_USED' AND audience='administrators' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('ACCOUNT_EXPIRED','SERVICE_EXPIRED') AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NOT NULL AND expiry_revision IS NOT NULL AND expiry_revision>0 AND typeof(expiry_revision)='integer' AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('AUTHENTICATOR_ON','AUTHENTICATOR_OFF','AUTHENTICATOR_REMOVED','RECOVERY_CODE_USED','RECOVERY_CODES_MADE','WRONG_SIGN_IN_CODES') AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type='ADMIN_ACCESS_STARTED' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NOT NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('REQUEST_PENDING','REQUEST_FAILED') AND audience='administrators' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NOT NULL AND issue_id IS NULL)
 OR (notification_type IN ('REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE') AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NOT NULL AND issue_id IS NULL)
 OR (notification_type IN ('ISSUE_OPENED','ISSUE_REPLY') AND audience='administrators' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NOT NULL)
 OR (notification_type='ISSUE_UPDATED' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NOT NULL)
 OR (notification_type='SUBSCRIPTION_ENDING' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED') AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type='SUBSCRIPTION_STARTED' AND audience='administrators' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_PAYMENT_PROBLEM') AND audience='administrators' AND member_id IS NULL AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL))
);
INSERT INTO admin_notifications_new(id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id,member_id,checkout_id,job_id)
 SELECT id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id,member_id,checkout_id,job_id FROM admin_notifications;
DROP TABLE admin_notifications;
ALTER TABLE admin_notifications_new RENAME TO admin_notifications;
CREATE UNIQUE INDEX admin_server_notice ON admin_notifications(server_id,notification_type) WHERE audience='administrators';
CREATE UNIQUE INDEX local_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='ACCOUNT_EXPIRED';
CREATE UNIQUE INDEX service_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='SERVICE_EXPIRED';
CREATE INDEX member_notice ON admin_notifications(member_id) WHERE member_id IS NOT NULL;
CREATE UNIQUE INDEX checkout_notice ON admin_notifications(checkout_id) WHERE checkout_id IS NOT NULL;
CREATE UNIQUE INDEX invitation_notice ON admin_notifications(job_id) WHERE job_id IS NOT NULL;
-- One administrator notice of each kind per request, and one notice of each
-- kind per request for each person.
CREATE UNIQUE INDEX request_admin_notice ON admin_notifications(request_id,notification_type) WHERE audience='administrators' AND request_id IS NOT NULL;
CREATE UNIQUE INDEX request_recipient_notice ON admin_notifications(request_id,notification_type,recipient_uuid) WHERE audience='recipient' AND request_id IS NOT NULL;
-- The same for issues.
CREATE UNIQUE INDEX issue_admin_notice ON admin_notifications(issue_id,notification_type) WHERE audience='administrators' AND issue_id IS NOT NULL;
CREATE UNIQUE INDEX issue_recipient_notice ON admin_notifications(issue_id,notification_type,recipient_uuid) WHERE audience='recipient' AND issue_id IS NOT NULL;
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

INSERT INTO admin_notification_receipts SELECT * FROM admin_notification_receipts_kept WHERE notification_id IN (SELECT id FROM admin_notifications);
INSERT INTO device_notices SELECT * FROM device_notices_kept;
INSERT INTO device_deliveries SELECT * FROM device_deliveries_kept;
DROP TABLE admin_notification_receipts_kept;
DROP TABLE device_notices_kept;
DROP TABLE device_deliveries_kept;
CREATE TRIGGER device_notice_insert AFTER INSERT ON admin_notifications WHEN EXISTS(SELECT 1 FROM notification_devices) BEGIN
 INSERT INTO device_notices VALUES(NEW.id);
END;
