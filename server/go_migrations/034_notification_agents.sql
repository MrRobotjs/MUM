-- Notification agents send notices outside MUM. Discord posts to one channel
-- through a channel webhook; only its ID and token are kept, and the token is
-- never returned. Messages wait in notification_deliveries, written in the
-- same transaction as the change they report, until a worker sends them.
CREATE TABLE discord_notifications (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),
 enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1)),
 webhook_id TEXT CHECK(webhook_id IS NULL OR (webhook_id NOT GLOB '*[^0-9]*' AND length(webhook_id) BETWEEN 15 AND 25)),
 webhook_token TEXT CHECK(webhook_token IS NULL OR (webhook_token NOT GLOB '*[^A-Za-z0-9_-]*' AND length(webhook_token) BETWEEN 30 AND 100)),
 username TEXT CHECK(username IS NULL OR length(username) BETWEEN 1 AND 80),
 events TEXT NOT NULL DEFAULT '["REQUEST_PENDING","REQUEST_AVAILABLE"]' CHECK(length(events) <= 200),
 last_delivery_at TEXT,
 last_delivery_code TEXT CHECK(last_delivery_code IS NULL OR length(last_delivery_code) <= 40),
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision > 0),
 updated_at TEXT,
 CHECK(enabled=0 OR (webhook_id IS NOT NULL AND webhook_token IS NOT NULL)),
 CHECK((webhook_id IS NULL) = (webhook_token IS NULL))
);
INSERT INTO discord_notifications(singleton) VALUES(1);

CREATE TABLE notification_deliveries (
 id INTEGER PRIMARY KEY,
 agent TEXT NOT NULL CHECK(agent IN ('discord')),
 event TEXT NOT NULL CHECK(length(event) <= 40),
 payload TEXT NOT NULL CHECK(length(payload) <= 8192),
 attempts INTEGER NOT NULL DEFAULT 0 CHECK(attempts >= 0),
 next_attempt_at TEXT NOT NULL,
 runner_id TEXT,
 lease_until TEXT,
 created_at TEXT NOT NULL
);
CREATE INDEX notification_deliveries_due ON notification_deliveries(next_attempt_at);
