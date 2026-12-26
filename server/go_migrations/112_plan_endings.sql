-- When the time someone has on a plan runs out, their access ends too: after a
-- grace period on a plan with a price, at once on any other.
ALTER TABLE subscription_settings ADD COLUMN grace_days INTEGER NOT NULL DEFAULT 3 CHECK(grace_days BETWEEN 0 AND 30);
-- Whether ending a plan also removes the person from Plex, which frees their
-- place, or only stops sharing the server.
ALTER TABLE subscription_settings ADD COLUMN remove_from_plex INTEGER NOT NULL DEFAULT 1 CHECK(remove_from_plex IN (0,1));

-- 0 takes back what the plan gave; 1 ends everything they have on its servers.
ALTER TABLE plan_members ADD COLUMN ends_all_access INTEGER NOT NULL DEFAULT 0 CHECK(ends_all_access IN (0,1));
ALTER TABLE plan_members ADD COLUMN reminded_at TEXT;
-- When their access ends, set once MUM sees that their time is over.
ALTER TABLE plan_members ADD COLUMN grace_ends_at TEXT;
-- Held endings wait until an administrator approves them.
ALTER TABLE plan_members ADD COLUMN held_at TEXT;
ALTER TABLE plan_members ADD COLUMN end_approved INTEGER NOT NULL DEFAULT 0 CHECK(end_approved IN (0,1));
-- When taking the access began, is tried again, and was done.
ALTER TABLE plan_members ADD COLUMN ending_at TEXT;
ALTER TABLE plan_members ADD COLUMN try_end_at TEXT;
ALTER TABLE plan_members ADD COLUMN access_ended_at TEXT;
-- The hash of the key one run may take access away with.
ALTER TABLE plan_members ADD COLUMN run_key TEXT;
CREATE INDEX plan_members_ending ON plan_members(ends_at) WHERE ended_at IS NULL AND access_ended_at IS NULL AND ends_at IS NOT NULL;

-- A server is ended once the access there was taken. turned_off is set while
-- the whole account is off because of the plan, and removed once the person
-- was also removed from Plex; giving the plan again turns it back on.
CREATE TABLE plan_access_new (
  member_id INTEGER NOT NULL REFERENCES plan_members(id) ON DELETE CASCADE,
  server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
  service_uuid TEXT REFERENCES service_accounts(uuid) ON DELETE SET NULL,
  state TEXT NOT NULL CHECK(state IN ('pending','working','given','attention','ended')),
  code TEXT,
  given TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(given)),
  turned_off INTEGER NOT NULL DEFAULT 0 CHECK(turned_off IN (0,1)),
  removed INTEGER NOT NULL DEFAULT 0 CHECK(removed IN (0,1)),
  step TEXT CHECK(step IS NULL OR json_valid(step)),
  operation_id TEXT,
  updated_at TEXT NOT NULL,
  PRIMARY KEY(member_id,server_id),
  CHECK((state='attention')=(code IS NOT NULL)),
  CHECK((step IS NULL)=(operation_id IS NULL))
) WITHOUT ROWID;
INSERT INTO plan_access_new(member_id,server_id,service_uuid,state,code,given,step,operation_id,updated_at)
 SELECT member_id,server_id,service_uuid,state,code,given,step,operation_id,updated_at FROM plan_access;
DROP TABLE plan_access;
ALTER TABLE plan_access_new RENAME TO plan_access;
CREATE INDEX plan_access_server ON plan_access(server_id);
CREATE INDEX plan_access_account ON plan_access(service_uuid);

-- Subscriptions send notices. Dropping the table removes its receipts, so they
-- are kept aside and restored. The triggers on other tables that add notices
-- are recreated unchanged.
CREATE TABLE admin_notification_receipts_kept AS SELECT * FROM admin_notification_receipts;
DROP TRIGGER admin_access_started_password;
DROP TRIGGER service_account_roles_move;

CREATE TABLE "admin_notifications_new" (
 id INTEGER PRIMARY KEY AUTOINCREMENT CHECK(id>0 AND id<=9007199254740991),
 notification_type TEXT NOT NULL CHECK(notification_type IN ('SERVER_NOT_SYNCED','ACCOUNT_EXPIRED','SERVICE_EXPIRED','ADMIN_ACCESS_STARTED','REQUEST_PENDING','REQUEST_FAILED','REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE','ISSUE_OPENED','ISSUE_REPLY','ISSUE_UPDATED','SUBSCRIPTION_ENDING','SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED','SUBSCRIPTION_ENDINGS_HELD')),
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
 CHECK((audience='administrators' AND recipient_uuid IS NULL) OR (audience='recipient' AND recipient_uuid IS NOT NULL)),
 CHECK((notification_type LIKE 'SUBSCRIPTION_%')=(member_id IS NOT NULL OR notification_type='SUBSCRIPTION_ENDINGS_HELD')),
 CHECK((notification_type='SERVER_NOT_SYNCED' AND server_id IS NOT NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('ACCOUNT_EXPIRED','SERVICE_EXPIRED') AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NOT NULL AND expiry_revision IS NOT NULL AND expiry_revision>0 AND typeof(expiry_revision)='integer' AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type='ADMIN_ACCESS_STARTED' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NOT NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('REQUEST_PENDING','REQUEST_FAILED') AND audience='administrators' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NOT NULL AND issue_id IS NULL)
 OR (notification_type IN ('REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE') AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NOT NULL AND issue_id IS NULL)
 OR (notification_type IN ('ISSUE_OPENED','ISSUE_REPLY') AND audience='administrators' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NOT NULL)
 OR (notification_type='ISSUE_UPDATED' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NOT NULL)
 OR (notification_type='SUBSCRIPTION_ENDING' AND audience='recipient' AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type IN ('SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED') AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
 OR (notification_type='SUBSCRIPTION_ENDINGS_HELD' AND audience='administrators' AND member_id IS NULL AND server_id IS NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL))
);
INSERT INTO admin_notifications_new(id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id)
 SELECT id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id FROM admin_notifications;
DROP TABLE admin_notifications;
ALTER TABLE admin_notifications_new RENAME TO admin_notifications;
CREATE UNIQUE INDEX admin_server_notice ON admin_notifications(server_id,notification_type) WHERE audience='administrators';
CREATE UNIQUE INDEX local_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='ACCOUNT_EXPIRED';
CREATE UNIQUE INDEX service_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='SERVICE_EXPIRED';
CREATE INDEX member_notice ON admin_notifications(member_id) WHERE member_id IS NOT NULL;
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
