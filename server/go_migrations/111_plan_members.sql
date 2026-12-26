-- Who is on which plan. A person is on one plan at a time; ending it keeps the
-- row. ends_at is when the time they have runs out, or null for life.
CREATE TABLE plan_members (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  plan_id INTEGER NOT NULL REFERENCES plans(id),
  user_uuid TEXT NOT NULL REFERENCES user_accounts(uuid) ON DELETE CASCADE,
  added_by TEXT REFERENCES user_accounts(uuid) ON DELETE SET NULL,
  started_at TEXT NOT NULL,
  ends_at TEXT,
  ended_at TEXT,
  -- Set while MUM is giving this member their access.
  run_token TEXT,
  revision INTEGER NOT NULL DEFAULT 1,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX plan_members_user ON plan_members(user_uuid) WHERE ended_at IS NULL;
CREATE INDEX plan_members_plan ON plan_members(plan_id) WHERE ended_at IS NULL;

-- What a membership gave on each server. given holds only what the person
-- didn't have before. step is the change being made and operation_id its
-- journal entry, written before the server is asked.
CREATE TABLE plan_access (
  member_id INTEGER NOT NULL REFERENCES plan_members(id) ON DELETE CASCADE,
  server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
  service_uuid TEXT REFERENCES service_accounts(uuid) ON DELETE SET NULL,
  state TEXT NOT NULL CHECK(state IN ('pending','working','given','attention')),
  code TEXT,
  given TEXT NOT NULL DEFAULT '{}' CHECK(json_valid(given)),
  step TEXT CHECK(step IS NULL OR json_valid(step)),
  operation_id TEXT,
  updated_at TEXT NOT NULL,
  PRIMARY KEY(member_id,server_id),
  CHECK((state='attention')=(code IS NOT NULL)),
  CHECK((step IS NULL)=(operation_id IS NULL))
) WITHOUT ROWID;
CREATE INDEX plan_access_server ON plan_access(server_id);
CREATE INDEX plan_access_account ON plan_access(service_uuid);
