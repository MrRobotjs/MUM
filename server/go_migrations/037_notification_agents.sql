-- Notification agents: any number of Discord channels, each with its own
-- triggers, conditions and message text. The single Discord setting becomes
-- the first agent when it was set up.
CREATE TABLE notification_agents (
 id INTEGER PRIMARY KEY,
 type TEXT NOT NULL CHECK(type IN ('discord')),
 name TEXT NOT NULL CHECK(length(name) BETWEEN 1 AND 80),
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 match_all INTEGER NOT NULL DEFAULT 1 CHECK(match_all IN (0,1)),
 webhook_id TEXT CHECK(webhook_id IS NULL OR (webhook_id NOT GLOB '*[^0-9]*' AND length(webhook_id) BETWEEN 15 AND 25)),
 webhook_token TEXT CHECK(webhook_token IS NULL OR (webhook_token NOT GLOB '*[^A-Za-z0-9_-]*' AND length(webhook_token) BETWEEN 30 AND 100)),
 username TEXT CHECK(username IS NULL OR length(username) BETWEEN 1 AND 80),
 avatar_url TEXT CHECK(avatar_url IS NULL OR (avatar_url LIKE 'https://%' AND length(avatar_url) <= 2048)),
 colour INTEGER NOT NULL DEFAULT 3900150 CHECK(colour BETWEEN 0 AND 16777215),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 last_delivery_at TEXT,
 last_delivery_code TEXT CHECK(last_delivery_code IS NULL OR length(last_delivery_code) <= 40),
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 CHECK(enabled=0 OR (webhook_id IS NOT NULL AND webhook_token IS NOT NULL)),
 CHECK((webhook_id IS NULL) = (webhook_token IS NULL))
);

CREATE TABLE notification_agent_triggers (
 agent_id INTEGER NOT NULL REFERENCES notification_agents(id) ON DELETE CASCADE,
 trigger TEXT NOT NULL CHECK(length(trigger) BETWEEN 1 AND 40),
 title TEXT CHECK(title IS NULL OR length(title) <= 256),
 message TEXT CHECK(message IS NULL OR length(message) <= 4096),
 PRIMARY KEY(agent_id, trigger)
);

CREATE TABLE notification_agent_conditions (
 agent_id INTEGER NOT NULL REFERENCES notification_agents(id) ON DELETE CASCADE,
 position INTEGER NOT NULL CHECK(position >= 0),
 field TEXT NOT NULL CHECK(length(field) BETWEEN 1 AND 40),
 operator TEXT NOT NULL CHECK(operator IN ('is','is_not','contains')),
 value TEXT NOT NULL CHECK(length(value) BETWEEN 1 AND 256),
 PRIMARY KEY(agent_id, position)
);

INSERT INTO notification_agents(id,type,name,enabled,webhook_id,webhook_token,username,last_delivery_at,last_delivery_code,created_at,updated_at)
 SELECT 1,'discord','Discord',enabled,webhook_id,webhook_token,username,last_delivery_at,last_delivery_code,strftime('%Y-%m-%dT%H:%M:%fZ','now'),strftime('%Y-%m-%dT%H:%M:%fZ','now')
 FROM discord_notifications WHERE singleton=1 AND (enabled=1 OR webhook_id IS NOT NULL);

INSERT INTO notification_agent_triggers(agent_id,trigger)
 SELECT 1,e.value FROM discord_notifications d, json_each(d.events) e
 WHERE d.singleton=1 AND EXISTS(SELECT 1 FROM notification_agents WHERE id=1) AND e.type='text' AND length(e.value) BETWEEN 1 AND 40
 ORDER BY e.key;

-- Messages now carry their finished Discord body; ones queued in the old
-- form are dropped.
DROP TABLE notification_deliveries;
CREATE TABLE notification_deliveries (
 id INTEGER PRIMARY KEY,
 agent_id INTEGER NOT NULL REFERENCES notification_agents(id) ON DELETE CASCADE,
 trigger TEXT NOT NULL CHECK(length(trigger) BETWEEN 1 AND 40),
 body TEXT NOT NULL CHECK(json_valid(body) AND length(body) <= 16384),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts >= 0),
 next_attempt_at TEXT NOT NULL,
 runner_id TEXT,
 lease_until TEXT,
 created_at TEXT NOT NULL
);
CREATE INDEX notification_deliveries_due ON notification_deliveries(next_attempt_at);
CREATE INDEX notification_deliveries_agent ON notification_deliveries(agent_id);

DROP TABLE discord_notifications;
