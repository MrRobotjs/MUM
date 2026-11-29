-- Reading activity a server reports for each library across all its users:
-- how many reads it has counted, and the day of the latest one. Null when the
-- server does not report reading.
ALTER TABLE media_libraries ADD COLUMN server_reads INTEGER CHECK(server_reads IS NULL OR server_reads>=0);
ALTER TABLE media_libraries ADD COLUMN server_last_read_on TEXT CHECK(server_last_read_on IS NULL OR server_last_read_on GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]');
