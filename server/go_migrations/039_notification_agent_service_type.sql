-- A notification agent can be for one service type: with all servers on it
-- hears from every server of that type, including ones added later; with a
-- list, the listed servers are all of that type. An empty type means any.
-- Agents whose listed servers share one type take that type.
ALTER TABLE notification_agents ADD COLUMN service_type TEXT NOT NULL DEFAULT '' CHECK(length(service_type) <= 40);

UPDATE notification_agents SET service_type = (
 SELECT min(s.service_type) FROM notification_agent_servers n JOIN media_servers s ON s.id = n.server_id WHERE n.agent_id = notification_agents.id)
WHERE all_servers = 0 AND (
 SELECT count(DISTINCT s.service_type) FROM notification_agent_servers n JOIN media_servers s ON s.id = n.server_id WHERE n.agent_id = notification_agents.id) = 1;
