-- Administrators block titles that must not be requested. A blocked title
-- can't be requested by anyone and is hidden from members in Discover; the
-- reason is optional and shown to administrators.
CREATE TABLE request_blocklist (
 title_id INTEGER PRIMARY KEY REFERENCES request_titles(id) ON DELETE CASCADE,
 reason TEXT CHECK(reason IS NULL OR length(reason) BETWEEN 1 AND 200),
 blocked_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
