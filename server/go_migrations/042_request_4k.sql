-- 4K requests: a movie or show can be requested in 4K as well as in standard
-- quality. Each quality has its own open request, and the 4K permissions let
-- a role's members ask for 4K. An approval may choose the server's quality
-- profile, root folder and tags for one request; NULL keeps the server's own.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('request_4k_movies','request_4k_movies','Can request movies in 4K.'),
 ('request_4k_series','request_4k_series','Can request series in 4K.');
ALTER TABLE media_requests ADD COLUMN is_4k INTEGER NOT NULL DEFAULT 0 CHECK(is_4k IN (0,1));
DROP INDEX media_requests_one_open_movie;
CREATE UNIQUE INDEX media_requests_one_open_movie ON media_requests(title_id,is_4k) WHERE media_type='movie' AND status IN ('pending','approved','processing');
ALTER TABLE request_handoffs ADD COLUMN quality_profile_id INTEGER CHECK(quality_profile_id IS NULL OR quality_profile_id > 0);
ALTER TABLE request_handoffs ADD COLUMN root_folder TEXT CHECK(root_folder IS NULL OR length(root_folder) BETWEEN 1 AND 1024);
ALTER TABLE request_handoffs ADD COLUMN tags TEXT CHECK(tags IS NULL OR (json_valid(tags) AND json_type(tags)='array' AND json_array_length(tags) <= 20));
