-- Requests can carry the Radarr or Sonarr server, quality profile, root folder
-- and tags chosen by someone with Request Advanced; approving starts from
-- them. Auto-Approve lets a person's own requests skip review, per kind and
-- quality. Administrator includes all of these; @everyone never holds them.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('request_advanced','request_advanced','Can choose the server, quality profile, root folder and tags when requesting.'),
 ('auto_approve_movies','auto_approve_movies','Movie requests they make are approved straight away.'),
 ('auto_approve_series','auto_approve_series','Series requests they make are approved straight away.'),
 ('auto_approve_4k_movies','auto_approve_4k_movies','4K movie requests they make are approved straight away.'),
 ('auto_approve_4k_series','auto_approve_4k_series','4K series requests they make are approved straight away.');

-- A deleted server takes the request's choice with it; the hand-off then uses
-- the default server's settings.
ALTER TABLE media_requests ADD COLUMN server_id INTEGER REFERENCES arr_servers(id) ON DELETE SET NULL;
ALTER TABLE media_requests ADD COLUMN quality_profile_id INTEGER CHECK(quality_profile_id IS NULL OR quality_profile_id > 0);
ALTER TABLE media_requests ADD COLUMN root_folder TEXT CHECK(root_folder IS NULL OR length(root_folder) BETWEEN 1 AND 1024);
ALTER TABLE media_requests ADD COLUMN tags TEXT CHECK(tags IS NULL OR (json_valid(tags) AND json_type(tags)='array' AND json_array_length(tags) <= 20));
