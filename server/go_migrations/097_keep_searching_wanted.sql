-- Whether the app still wants a title that was searched: 0 once it has
-- arrived or left the list it was searched from. The cooldown still counts,
-- but the title is no longer shown as waiting.
ALTER TABLE keep_searching_state ADD COLUMN wanted INTEGER NOT NULL DEFAULT 1 CHECK(wanted IN (0,1));
