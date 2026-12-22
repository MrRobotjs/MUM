-- Stuck downloads and removals keep a short note on why, as Radarr or Sonarr
-- gave it with the queue: the import messages, else the download client's.
ALTER TABLE arr_stuck_items ADD COLUMN note TEXT CHECK(note IS NULL OR length(note) BETWEEN 1 AND 300);
ALTER TABLE arr_stuck_removals ADD COLUMN note TEXT CHECK(note IS NULL OR length(note) BETWEEN 1 AND 300);
