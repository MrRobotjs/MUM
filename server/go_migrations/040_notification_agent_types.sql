-- A notification agent can hear from every server of some service types,
-- including servers added later, as well as from single servers of any type.
-- Agents that were for every server of one type keep that whole type.
CREATE TABLE notification_agent_types (
 agent_id INTEGER NOT NULL REFERENCES notification_agents(id) ON DELETE CASCADE,
 service_type TEXT NOT NULL CHECK(length(service_type) BETWEEN 1 AND 40),
 PRIMARY KEY(agent_id, service_type)
) WITHOUT ROWID;

INSERT INTO notification_agent_types(agent_id, service_type)
 SELECT id, service_type FROM notification_agents WHERE service_type <> '' AND all_servers = 1;
UPDATE notification_agents SET all_servers = 0 WHERE service_type <> '' AND all_servers = 1;
ALTER TABLE notification_agents DROP COLUMN service_type;
