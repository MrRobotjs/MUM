-- Each notification agent posts playback and server events from all servers
-- or from the servers it lists. A listed server that is deleted drops out of
-- the list. Server conditions are replaced by the list: servers picked with
-- "is" become the agent's servers, and every server condition is removed.
ALTER TABLE notification_agents ADD COLUMN all_servers INTEGER NOT NULL DEFAULT 1 CHECK(all_servers IN (0,1));

CREATE TABLE notification_agent_servers (
 agent_id INTEGER NOT NULL REFERENCES notification_agents(id) ON DELETE CASCADE,
 server_id INTEGER NOT NULL REFERENCES media_servers(id) ON DELETE CASCADE,
 PRIMARY KEY(agent_id, server_id)
) WITHOUT ROWID;
CREATE INDEX notification_agent_servers_server ON notification_agent_servers(server_id);

INSERT OR IGNORE INTO notification_agent_servers(agent_id, server_id)
 SELECT c.agent_id, s.id FROM notification_agent_conditions c JOIN media_servers s ON s.id = CAST(c.value AS INTEGER)
 WHERE c.field = 'server' AND c.operator = 'is';
UPDATE notification_agents SET all_servers = 0 WHERE id IN (SELECT agent_id FROM notification_agent_servers);
DELETE FROM notification_agent_conditions WHERE field = 'server';
