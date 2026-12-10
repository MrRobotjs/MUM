-- A Radarr or Sonarr server serves either standard or 4K requests, and each
-- kind keeps one default of each. tag_requests adds a tag naming the
-- requester to every title MUM adds; link_url is the address people use to
-- open the server, when it differs from the one MUM connects to.
ALTER TABLE arr_servers ADD COLUMN is_4k INTEGER NOT NULL DEFAULT 0 CHECK(is_4k IN (0,1));
ALTER TABLE arr_servers ADD COLUMN tag_requests INTEGER NOT NULL DEFAULT 0 CHECK(tag_requests IN (0,1));
ALTER TABLE arr_servers ADD COLUMN link_url TEXT NOT NULL DEFAULT '' CHECK(length(link_url) <= 512);
DROP INDEX arr_servers_one_default;
CREATE UNIQUE INDEX arr_servers_one_default ON arr_servers(kind,is_4k) WHERE is_default=1;
