-- Request permissions: a role can let its members ask for movies, series or
-- both. Administrators and the owner hold them through full access.
INSERT INTO admin_permissions(id,name,description) VALUES
 ('request_movies','request_movies','Can request movies.'),
 ('request_series','request_series','Can request series.');
