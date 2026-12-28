-- Administrators can be told when a server goes down or comes back and when an
-- invitation is used. Dropping the table removes its receipts, so they are kept
-- aside and restored. The triggers on other tables that add notices are
-- recreated unchanged.
CREATE TABLE admin_notification_receipts_kept AS SELECT * FROM admin_notification_receipts;
DROP TRIGGER admin_access_started_password;
DROP TRIGGER service_account_roles_move;

CREATE TABLE "admin_notifications_new" (
 id INTEGER PRIMARY KEY AUTOINCREMENT CHECK(id>0 AND id<=9007199254740991),
 notification_type TEXT NOT NULL CHECK(notification_type IN ('SERVER_NOT_SYNCED','ACCOUNT_EXPIRED','SERVICE_EXPIRED','ADMIN_ACCESS_STARTED','REQUEST_PENDING','REQUEST_FAILED','REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE','ISSUE_OPENED','ISSUE_REPLY','ISSUE_UPDATED','SUBSCRIPTION_ENDING','SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED','SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_STARTED','SUBSCRIPTION_PAYMENT_PROBLEM','SERVER_DOWN','SERVER_UP','INVITATION_USED')),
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
INSERT INTO admin_notifications_new(id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id,member_id,checkout_id)
 SELECT id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id,member_id,checkout_id FROM admin_notifications;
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
DROP TABLE admin_notification_receipts_kept;

-- What each account chose for a topic, in MUM and on its devices. A topic
-- without a row has its usual setting.
CREATE TABLE notification_choices (
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 topic TEXT NOT NULL CHECK(length(topic) BETWEEN 1 AND 40),
 in_mum INTEGER NOT NULL CHECK(in_mum IN (0,1)),
 on_devices INTEGER NOT NULL CHECK(on_devices IN (0,1)),
 PRIMARY KEY(user_uuid,topic)
) WITHOUT ROWID;
-- One switch used to cover requests and issues: off stays off for each of them.
INSERT INTO notification_choices(user_uuid,topic,in_mum,on_devices)
 SELECT u.uuid,t.value,0,0 FROM user_accounts u JOIN json_each('["request_approved","request_declined","request_available","issue_updates","request_pending","request_failed","issue_opened","issue_reply"]') t WHERE u.request_notifications=0;
ALTER TABLE user_accounts DROP COLUMN request_notifications;
ALTER TABLE user_accounts ADD COLUMN hide_notification_details INTEGER NOT NULL DEFAULT 0 CHECK(hide_notification_details IN (0,1));
-- A changed choice changes the inbox.
CREATE TRIGGER notification_choice_insert AFTER INSERT ON notification_choices BEGIN
 INSERT INTO admin_notification_inboxes VALUES(NEW.user_uuid,2) ON CONFLICT(user_uuid) DO UPDATE SET revision=revision+1;
END;
CREATE TRIGGER notification_choice_update AFTER UPDATE ON notification_choices BEGIN
 INSERT INTO admin_notification_inboxes VALUES(NEW.user_uuid,2) ON CONFLICT(user_uuid) DO UPDATE SET revision=revision+1;
END;

-- The key MUM signs its messages to phones and computers with.
CREATE TABLE device_message_key (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 private_key BLOB NOT NULL CHECK(length(private_key)=32)
);
-- A browser or installed app that shows notifications. The address and its two
-- keys come from the browser and are secret. session_id is the sign-in that
-- turned it on or used it last.
CREATE TABLE notification_devices (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 session_id TEXT NOT NULL,
 endpoint TEXT NOT NULL UNIQUE CHECK(length(endpoint) BETWEEN 1 AND 1024),
 public_key BLOB NOT NULL CHECK(length(public_key)=65),
 auth_secret BLOB NOT NULL CHECK(length(auth_secret)=16),
 user_agent TEXT CHECK(user_agent IS NULL OR length(user_agent)<=512),
 created_at TEXT NOT NULL,
 last_used_at TEXT NOT NULL
);
CREATE INDEX notification_devices_user ON notification_devices(user_uuid);
CREATE INDEX notification_devices_session ON notification_devices(session_id);
-- Signing a device out also stops its notifications. A sign-in that only ran
-- out leaves them on, so people still hear from MUM after a week away.
CREATE TRIGGER notification_device_sign_out AFTER DELETE ON app_sessions
WHEN OLD.refresh_expires_at>strftime('%Y-%m-%dT%H:%M:%fZ','now') BEGIN
 DELETE FROM notification_devices WHERE session_id=OLD.id;
END;
-- Devices someone took off their list. An open copy of MUM there doesn't add
-- itself again until notifications are turned on by hand. When the address
-- stopped working instead (gone), that copy asks the browser for a new one.
CREATE TABLE removed_notification_devices (
 endpoint_hash TEXT PRIMARY KEY,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 gone INTEGER NOT NULL DEFAULT 0 CHECK(gone IN (0,1))
) WITHOUT ROWID;
CREATE INDEX removed_notification_devices_user ON removed_notification_devices(user_uuid);
-- New notices whose devices are still to be worked out, while anyone has one.
CREATE TABLE device_notices (
 notification_id INTEGER PRIMARY KEY REFERENCES admin_notifications(id) ON DELETE CASCADE
);
CREATE TRIGGER device_notice_insert AFTER INSERT ON admin_notifications WHEN EXISTS(SELECT 1 FROM notification_devices) BEGIN
 INSERT INTO device_notices VALUES(NEW.id);
END;
CREATE TABLE device_deliveries (
 notification_id INTEGER NOT NULL REFERENCES admin_notifications(id) ON DELETE CASCADE,
 device_id INTEGER NOT NULL REFERENCES notification_devices(id) ON DELETE CASCADE,
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts>=0),
 next_attempt_at TEXT NOT NULL,
 PRIMARY KEY(notification_id,device_id)
) WITHOUT ROWID;
CREATE INDEX device_deliveries_due ON device_deliveries(next_attempt_at);
CREATE INDEX device_deliveries_device ON device_deliveries(device_id);
