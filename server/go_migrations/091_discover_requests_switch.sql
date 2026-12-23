-- Requests have their own switch inside Discover. Off, people can still
-- browse but can't make new requests; requests made earlier are kept.
-- Installs that already take requests keep doing so.
ALTER TABLE discover_settings ADD COLUMN requests_enabled INTEGER NOT NULL DEFAULT 1 CHECK(requests_enabled IN (0,1));
