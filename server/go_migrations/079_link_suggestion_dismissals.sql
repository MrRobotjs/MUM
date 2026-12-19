-- A suggestion to move a server account onto the person with the same email
-- that an administrator turned down. It is not suggested again for that
-- person.
CREATE TABLE link_suggestion_dismissals (
  service_uuid TEXT NOT NULL REFERENCES service_accounts(uuid) ON DELETE CASCADE,
  user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
  dismissed_at TEXT NOT NULL,
  dismissed_by TEXT REFERENCES identities(uuid) ON DELETE SET NULL,
  PRIMARY KEY (service_uuid, user_uuid)
);
