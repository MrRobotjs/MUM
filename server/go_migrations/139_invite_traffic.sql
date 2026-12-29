CREATE TABLE invite_views (
    invite_id INTEGER NOT NULL REFERENCES invites(id) ON DELETE CASCADE,
    quarter INTEGER NOT NULL,
    visitor_hash TEXT NOT NULL CHECK(length(visitor_hash)=64),
    views INTEGER NOT NULL CHECK(views>0),
    PRIMARY KEY(invite_id,quarter,visitor_hash)
) WITHOUT ROWID;

ALTER TABLE provisioning_jobs ADD COLUMN invite_visitor_hash TEXT CHECK(length(invite_visitor_hash)=64);
CREATE INDEX invite_traffic_sign_ups ON provisioning_jobs(invite_id,created_at);
