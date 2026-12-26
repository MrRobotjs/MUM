-- Whether a title is marked explicit on its server, or null when the server
-- doesn't say.
ALTER TABLE media_items ADD COLUMN explicit INTEGER CHECK(explicit IS NULL OR explicit IN (0,1));
-- The newest titles of a library.
CREATE INDEX media_items_newest ON media_items(library_id,added_at) WHERE parent_id IS NULL;
