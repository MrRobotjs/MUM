-- What a server reports about each library besides its item count: the
-- books its series hold (comic servers), and when the server itself last
-- scanned the library. Both are null when the server does not say.
ALTER TABLE media_libraries ADD COLUMN child_item_count INTEGER CHECK(child_item_count IS NULL OR child_item_count>=0);
ALTER TABLE media_libraries ADD COLUMN server_scanned_at TEXT;
