-- When sync finds that a person was removed from every server they were on,
-- an administrator decides whether their MUM account stays. Keeping it is
-- remembered here; if the person regains access and loses it again later,
-- they are asked about again.
CREATE TABLE server_access_reviews (
  user_uuid TEXT PRIMARY KEY REFERENCES user_accounts(uuid) ON DELETE CASCADE,
  kept_at TEXT NOT NULL,
  kept_by TEXT REFERENCES identities(uuid) ON DELETE SET NULL
);
