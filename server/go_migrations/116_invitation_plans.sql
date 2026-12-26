-- An invitation can offer several plans; whoever accepts it picks one. Its
-- grants are then everything those plans give together.
CREATE TABLE invitation_plans (
 invite_id INTEGER NOT NULL REFERENCES invites(id),
 plan_id INTEGER NOT NULL REFERENCES plans(id),
 position INTEGER NOT NULL,
 PRIMARY KEY(invite_id,plan_id)
);
CREATE INDEX invitation_plans_plan ON invitation_plans(plan_id);
INSERT INTO invitation_plans(invite_id,plan_id,position) SELECT id,plan_id,0 FROM invites WHERE plan_id IS NOT NULL;

-- The plan someone picked while accepting an invitation, and what they pay for
-- it. payment is 'waiting' while they have to pay before anything is set up,
-- until pay_until, and 'paid' afterwards. sign_up holds the details needed to
-- set up their accounts, sealed with invitation.key, and is erased once used.
ALTER TABLE provisioning_jobs ADD COLUMN plan_id INTEGER REFERENCES plans(id);
ALTER TABLE provisioning_jobs ADD COLUMN payment TEXT CHECK(payment IS NULL OR payment IN ('waiting','paid'));
ALTER TABLE provisioning_jobs ADD COLUMN price_amount INTEGER;
ALTER TABLE provisioning_jobs ADD COLUMN price_currency TEXT;
ALTER TABLE provisioning_jobs ADD COLUMN price_every TEXT CHECK(price_every IS NULL OR price_every IN ('month','year'));
ALTER TABLE provisioning_jobs ADD COLUMN pay_until TEXT;
ALTER TABLE provisioning_jobs ADD COLUMN paid_at TEXT;
ALTER TABLE provisioning_jobs ADD COLUMN try_at TEXT;
ALTER TABLE provisioning_jobs ADD COLUMN sign_up BLOB;
UPDATE provisioning_jobs SET plan_id=(SELECT plan_id FROM invites WHERE id=provisioning_jobs.invite_id);
CREATE INDEX provisioning_jobs_plan ON provisioning_jobs(plan_id) WHERE reservation_held=1;
CREATE INDEX provisioning_jobs_payment ON provisioning_jobs(payment) WHERE payment IS NOT NULL;
ALTER TABLE stripe_checkouts ADD COLUMN job_id TEXT REFERENCES provisioning_jobs(id);
CREATE INDEX stripe_checkouts_job ON stripe_checkouts(job_id) WHERE job_id IS NOT NULL;

DROP INDEX invites_plan;
ALTER TABLE invites DROP COLUMN plan_id;

-- Whether the people who accept an invitation see subscriptions. Invitations
-- from before this setting keep showing them.
ALTER TABLE invites ADD COLUMN show_subscriptions INTEGER NOT NULL DEFAULT 1 CHECK(show_subscriptions IN (0,1));
-- Set for someone who never sees plans or prices and can't start a plan.
ALTER TABLE user_accounts ADD COLUMN subscriptions_hidden INTEGER NOT NULL DEFAULT 0 CHECK(subscriptions_hidden IN (0,1));

-- While someone is on a plan, only the plan decides when their access ends.
-- The end dates their accounts had are kept here and come back with the end of
-- the plan, unless a new one was set in the meantime.
CREATE TABLE plan_paused_end_dates (
 account_uuid TEXT PRIMARY KEY REFERENCES identities(uuid) ON DELETE CASCADE,
 user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
 access_expires_at TEXT NOT NULL
);
CREATE INDEX plan_paused_end_dates_user ON plan_paused_end_dates(user_uuid);
CREATE TRIGGER plan_member_pauses_end_dates AFTER INSERT ON plan_members WHEN NEW.ended_at IS NULL AND NEW.access_ended_at IS NULL BEGIN
 INSERT OR REPLACE INTO plan_paused_end_dates(account_uuid,user_uuid,access_expires_at)
 SELECT uuid,uuid,access_expires_at FROM user_accounts WHERE uuid=NEW.user_uuid AND access_expires_at IS NOT NULL
 UNION ALL SELECT a.uuid,NEW.user_uuid,a.access_expires_at FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid
  WHERE l.user_uuid=NEW.user_uuid AND l.link_kind='owner' AND a.access_expires_at IS NOT NULL AND a.server_id IN (SELECT server_id FROM plan_servers WHERE plan_id=NEW.plan_id);
 UPDATE user_accounts SET access_expires_at=NULL WHERE uuid=NEW.user_uuid AND access_expires_at IS NOT NULL;
 UPDATE service_accounts SET access_expires_at=NULL WHERE access_expires_at IS NOT NULL AND uuid IN (SELECT account_uuid FROM plan_paused_end_dates WHERE user_uuid=NEW.user_uuid);
END;
CREATE TRIGGER plan_member_pauses_end_dates_again AFTER UPDATE OF access_ended_at ON plan_members WHEN OLD.access_ended_at IS NOT NULL AND NEW.access_ended_at IS NULL AND NEW.ended_at IS NULL BEGIN
 INSERT OR REPLACE INTO plan_paused_end_dates(account_uuid,user_uuid,access_expires_at)
 SELECT uuid,uuid,access_expires_at FROM user_accounts WHERE uuid=NEW.user_uuid AND access_expires_at IS NOT NULL
 UNION ALL SELECT a.uuid,NEW.user_uuid,a.access_expires_at FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid
  WHERE l.user_uuid=NEW.user_uuid AND l.link_kind='owner' AND a.access_expires_at IS NOT NULL AND a.server_id IN (SELECT server_id FROM plan_servers WHERE plan_id=NEW.plan_id);
 UPDATE user_accounts SET access_expires_at=NULL WHERE uuid=NEW.user_uuid AND access_expires_at IS NOT NULL;
 UPDATE service_accounts SET access_expires_at=NULL WHERE access_expires_at IS NOT NULL AND uuid IN (SELECT account_uuid FROM plan_paused_end_dates WHERE user_uuid=NEW.user_uuid);
END;
CREATE TRIGGER plan_member_restores_end_dates AFTER UPDATE OF ended_at,access_ended_at ON plan_members
WHEN OLD.ended_at IS NULL AND NEW.ended_at IS NOT NULL OR OLD.access_ended_at IS NULL AND NEW.access_ended_at IS NOT NULL BEGIN
 UPDATE user_accounts SET access_expires_at=(SELECT p.access_expires_at FROM plan_paused_end_dates p WHERE p.account_uuid=user_accounts.uuid)
  WHERE uuid=NEW.user_uuid AND access_expires_at IS NULL AND uuid IN (SELECT account_uuid FROM plan_paused_end_dates);
 UPDATE service_accounts SET access_expires_at=(SELECT p.access_expires_at FROM plan_paused_end_dates p WHERE p.account_uuid=service_accounts.uuid)
  WHERE access_expires_at IS NULL AND uuid IN (SELECT account_uuid FROM plan_paused_end_dates WHERE user_uuid=NEW.user_uuid);
 DELETE FROM plan_paused_end_dates WHERE user_uuid=NEW.user_uuid;
END;
INSERT INTO plan_paused_end_dates(account_uuid,user_uuid,access_expires_at)
 SELECT u.uuid,u.uuid,u.access_expires_at FROM user_accounts u JOIN plan_members m ON m.user_uuid=u.uuid AND m.ended_at IS NULL AND m.access_ended_at IS NULL WHERE u.access_expires_at IS NOT NULL
 UNION ALL SELECT a.uuid,m.user_uuid,a.access_expires_at FROM plan_members m JOIN service_links l ON l.user_uuid=m.user_uuid AND l.link_kind='owner' JOIN service_accounts a ON a.uuid=l.service_uuid JOIN plan_servers s ON s.plan_id=m.plan_id AND s.server_id=a.server_id
  WHERE m.ended_at IS NULL AND m.access_ended_at IS NULL AND a.access_expires_at IS NOT NULL;
UPDATE user_accounts SET access_expires_at=NULL WHERE access_expires_at IS NOT NULL AND uuid IN (SELECT account_uuid FROM plan_paused_end_dates);
UPDATE service_accounts SET access_expires_at=NULL WHERE access_expires_at IS NOT NULL AND uuid IN (SELECT account_uuid FROM plan_paused_end_dates);
