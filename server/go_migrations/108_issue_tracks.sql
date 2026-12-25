-- An issue about an album can name one of its tracks, by disc and number.
ALTER TABLE media_issues ADD COLUMN disc_number INTEGER CHECK(disc_number IS NULL OR (title_id IS NOT NULL AND season_number IS NULL AND disc_number BETWEEN 1 AND 1000));
ALTER TABLE media_issues ADD COLUMN track_number INTEGER CHECK((track_number IS NULL)=(disc_number IS NULL) AND (track_number IS NULL OR track_number BETWEEN 1 AND 10000));
