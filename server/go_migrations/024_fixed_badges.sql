-- Badges look the same everywhere and take the colour of the server the
-- account is on, so their stored looks are no longer kept. Who has which
-- badge stays in service_account_badges.
DROP TRIGGER service_badge_update_revision;
DROP TABLE service_badge_state;
DROP TABLE service_badges;
