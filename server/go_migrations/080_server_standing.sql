-- How a server account stands on its server, as sync last read it: the
-- server's owner, the account MUM's key belongs to, an administrator, or
-- nothing known (NULL). The MUM owner is asked whether these accounts are
-- theirs.
ALTER TABLE service_accounts ADD COLUMN server_standing TEXT CHECK(server_standing IN ('owner','key','admin'));
