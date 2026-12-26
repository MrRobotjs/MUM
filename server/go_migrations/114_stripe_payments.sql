-- Paying for plans through Stripe. The key is sealed with stripe.key, which is
-- kept outside the database. problem says why Stripe last refused the key.
CREATE TABLE stripe_settings (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 api_key BLOB,
 live INTEGER NOT NULL DEFAULT 0 CHECK(live IN (0,1)),
 test_payments INTEGER NOT NULL DEFAULT 0 CHECK(test_payments IN (0,1)),
 portal_configuration TEXT,
 problem TEXT CHECK(problem IS NULL OR problem IN ('refused','permission','key_lost')),
 revision INTEGER NOT NULL DEFAULT 1,
 updated_at TEXT NOT NULL,
 CHECK((api_key IS NULL)=(portal_configuration IS NULL))
);
INSERT INTO stripe_settings(singleton,updated_at) VALUES(1,strftime('%Y-%m-%dT%H:%M:%fZ','now'));

-- One visit to Stripe's payment page. Everything sent to Stripe is saved first,
-- and id is the idempotency key, so asking again after a lost answer opens the
-- same page. An open one holds a place on the plan. The times are Unix times.
CREATE TABLE stripe_checkouts (
 id TEXT PRIMARY KEY,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid),
 plan_id INTEGER NOT NULL REFERENCES plans(id),
 plan_name TEXT NOT NULL,
 price_amount INTEGER NOT NULL,
 price_currency TEXT NOT NULL,
 price_every TEXT NOT NULL CHECK(price_every IN ('month','year')),
 -- When the first payment is taken, or null for right away.
 first_payment_at INTEGER,
 return_url TEXT NOT NULL,
 expires_at INTEGER NOT NULL,
 session_id TEXT UNIQUE,
 url TEXT,
 state TEXT NOT NULL DEFAULT 'opening' CHECK(state IN ('opening','open','done','expired','refused')),
 -- When the person came back from the payment page.
 returned_at TEXT,
 read_at TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 CHECK((session_id IS NULL)=(url IS NULL)),
 CHECK(state NOT IN ('open','done','refused') OR session_id IS NOT NULL)
);
CREATE UNIQUE INDEX stripe_checkouts_open ON stripe_checkouts(user_uuid) WHERE state IN ('opening','open');
CREATE INDEX stripe_checkouts_plan ON stripe_checkouts(plan_id) WHERE state IN ('opening','open');

-- The subscriptions people pay for. MUM reads each one until it is closed at
-- Stripe, and access never ends before that. member_id is null when the person
-- couldn't be put on the plan.
CREATE TABLE stripe_subscriptions (
 id TEXT PRIMARY KEY,
 checkout_id TEXT NOT NULL UNIQUE REFERENCES stripe_checkouts(id),
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid),
 member_id INTEGER REFERENCES plan_members(id) ON DELETE SET NULL,
 customer TEXT NOT NULL,
 status TEXT NOT NULL,
 -- When it stops by itself because the person cancelled it.
 cancels_at TEXT,
 -- When MUM decided to cancel it.
 cancel_wanted_at TEXT,
 -- Set while Stripe doesn't know it.
 missing INTEGER NOT NULL DEFAULT 0 CHECK(missing IN (0,1)),
 read_at TEXT,
 try_at TEXT,
 closed_at TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE INDEX stripe_subscriptions_open ON stripe_subscriptions(try_at) WHERE closed_at IS NULL;
CREATE UNIQUE INDEX stripe_subscriptions_member ON stripe_subscriptions(member_id) WHERE closed_at IS NULL AND member_id IS NOT NULL;

-- by_stripe is set while an open subscription pays for the membership.
-- stopped is set when an administrator ended it or removed the person, who then
-- can't pay their way back in.
ALTER TABLE plan_members ADD COLUMN by_stripe INTEGER NOT NULL DEFAULT 0 CHECK(by_stripe IN (0,1));
ALTER TABLE plan_members ADD COLUMN stopped INTEGER NOT NULL DEFAULT 0 CHECK(stopped IN (0,1));

-- Administrators are told when someone paid but can't be on the plan. Dropping
-- the table removes its receipts, so they are kept aside and restored. The
-- triggers on other tables that add notices are recreated unchanged.
CREATE TABLE admin_notification_receipts_kept AS SELECT * FROM admin_notification_receipts;
DROP TRIGGER admin_access_started_password;
DROP TRIGGER service_account_roles_move;

CREATE TABLE "admin_notifications_new" (
 id INTEGER PRIMARY KEY AUTOINCREMENT CHECK(id>0 AND id<=9007199254740991),
 notification_type TEXT NOT NULL CHECK(notification_type IN ('SERVER_NOT_SYNCED','ACCOUNT_EXPIRED','SERVICE_EXPIRED','ADMIN_ACCESS_STARTED','REQUEST_PENDING','REQUEST_FAILED','REQUEST_APPROVED','REQUEST_DECLINED','REQUEST_AVAILABLE','ISSUE_OPENED','ISSUE_REPLY','ISSUE_UPDATED','SUBSCRIPTION_ENDING','SUBSCRIPTION_DUE','SUBSCRIPTION_ENDED','SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_STARTED','SUBSCRIPTION_PAYMENT_PROBLEM')),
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
 CHECK((audience='administrators' AND recipient_uuid IS NULL) OR (audience='recipient' AND recipient_uuid IS NOT NULL)),
 CHECK((notification_type LIKE 'SUBSCRIPTION_%')=(member_id IS NOT NULL OR notification_type IN ('SUBSCRIPTION_ENDINGS_HELD','SUBSCRIPTION_PAYMENT_PROBLEM'))),
 CHECK((notification_type='SUBSCRIPTION_PAYMENT_PROBLEM')=(checkout_id IS NOT NULL)),
 CHECK((notification_type='SERVER_NOT_SYNCED' AND server_id IS NOT NULL AND subject_uuid IS NULL AND expiry_revision IS NULL AND request_id IS NULL AND issue_id IS NULL)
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
INSERT INTO admin_notifications_new(id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id,member_id)
 SELECT id,notification_type,occurred_at,audience,recipient_uuid,server_id,subject_uuid,expiry_revision,resolved,request_id,issue_id,member_id FROM admin_notifications;
DROP TABLE admin_notifications;
ALTER TABLE admin_notifications_new RENAME TO admin_notifications;
CREATE UNIQUE INDEX admin_server_notice ON admin_notifications(server_id,notification_type) WHERE audience='administrators';
CREATE UNIQUE INDEX local_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='ACCOUNT_EXPIRED';
CREATE UNIQUE INDEX service_expiry_notice ON admin_notifications(subject_uuid,expiry_revision) WHERE notification_type='SERVICE_EXPIRED';
CREATE INDEX member_notice ON admin_notifications(member_id) WHERE member_id IS NOT NULL;
CREATE UNIQUE INDEX checkout_notice ON admin_notifications(checkout_id) WHERE checkout_id IS NOT NULL;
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
