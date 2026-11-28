-- A server account given every library on a server that has no all-libraries
-- setting of its own (Kavita stores only a list per account). New libraries on
-- that server are added to these accounts when a library refresh finds them.
ALTER TABLE service_accounts ADD COLUMN keeps_all_libraries INTEGER NOT NULL DEFAULT 0 CHECK(keeps_all_libraries IN (0,1));
