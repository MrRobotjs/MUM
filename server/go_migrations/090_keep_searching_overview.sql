-- The Arr Apps overview: each app's latest run leaves what it saw of the
-- app (wanted list sizes, the upgrade pool and titles not out yet), and
-- searched titles keep their names for the "next out of cooldown" list.
CREATE TABLE keep_searching_snapshots (
 app_id INTEGER PRIMARY KEY REFERENCES arr_apps(id) ON DELETE CASCADE,
 missing_wanted INTEGER NOT NULL CHECK(missing_wanted >= 0),
 cutoff_wanted INTEGER NOT NULL CHECK(cutoff_wanted >= 0),
 upgrade_pool INTEGER NOT NULL CHECK(upgrade_pool >= 0),
 unreleased INTEGER NOT NULL CHECK(unreleased >= 0),
 taken_at TEXT NOT NULL
);
ALTER TABLE keep_searching_state ADD COLUMN title TEXT NOT NULL DEFAULT '' CHECK(length(title) <= 300);
