-- Who disconnected a Plex link: the person themselves (NULL) or an
-- administrator. Signing in through a Plex share never links an account again
-- after an administrator disconnected it.
ALTER TABLE plex_connections ADD COLUMN revoked_by TEXT REFERENCES user_accounts(uuid);
