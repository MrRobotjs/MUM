-- Text can be kept for a trigger that is off. Every row so far belongs to a
-- trigger that is on.
ALTER TABLE notification_destination_triggers ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1 CHECK(enabled IN (0,1));
