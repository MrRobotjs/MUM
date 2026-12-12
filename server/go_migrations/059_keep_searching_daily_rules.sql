ALTER TABLE arr_search_settings ADD COLUMN schedule TEXT NOT NULL DEFAULT '[]' CHECK(json_valid(schedule) AND json_type(schedule)='array' AND json_array_length(schedule)<=24);
