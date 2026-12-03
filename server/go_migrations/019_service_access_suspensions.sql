-- One row per server account whose access MUM disabled. The row lasts until
-- the access comes back (re-enabled in MUM or restored on the server) and
-- goes with the account only when MUM's record of it is deleted; an account
-- removed on the server keeps it.
--   state: disabled; reenable_pending (re-invited, waiting for acceptance);
--          review (the server no longer matches what MUM did; review_code says why)
--   effect: what disabling did on the server
--   before_access: the access to restore, as it was before disabling; never
--                  credentials or raw server responses
CREATE TABLE service_access_suspensions(
 service_uuid TEXT PRIMARY KEY REFERENCES service_accounts(uuid) ON DELETE CASCADE,
 state TEXT NOT NULL CHECK(state IN ('disabled','reenable_pending','review')),
 effect TEXT NOT NULL CHECK(effect IN ('share_removed','libraries_removed','platforms_hidden')),
 before_access TEXT NOT NULL CHECK(json_valid(before_access) AND json_type(before_access)='object' AND length(before_access)<=65536),
 operation_id TEXT NOT NULL REFERENCES "edit_operations"(id),
 disabled_by TEXT NOT NULL REFERENCES user_accounts(uuid),
 disabled_at TEXT NOT NULL,
 revision INTEGER NOT NULL DEFAULT 1 CHECK(revision>0 AND typeof(revision)='integer'),
 updated_at TEXT NOT NULL,
 review_code TEXT CHECK(review_code IS NULL OR length(review_code) BETWEEN 1 AND 64),
 CHECK((state='review')=(review_code IS NOT NULL))
);
