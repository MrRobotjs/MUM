-- Overseerr is no longer connected to servers or accounts.
DROP TRIGGER overseerr_config_change;
DROP TRIGGER overseerr_state_insert;
DROP TABLE overseerr_links;
DROP TABLE overseerr_state;
DROP TABLE overseerr_user_links;
ALTER TABLE media_servers DROP COLUMN overseerr_enabled;
ALTER TABLE media_servers DROP COLUMN overseerr_url;
ALTER TABLE media_servers DROP COLUMN overseerr_api_key;
ALTER TABLE service_accounts DROP COLUMN overseerr_user_id;
