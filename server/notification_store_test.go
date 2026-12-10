package main

import (
	"slices"
	"testing"
)

func TestDiscordSettingsBecomeTheFirstAgent(t *testing.T) {
	s := storeBefore(t, "037", `UPDATE discord_notifications SET enabled=1,webhook_id='`+webhookID+`',webhook_token='`+webhookToken+`',username='MUM Bot',events='["REQUEST_PENDING","REQUEST_FAILED"]' WHERE singleton=1;`)
	agents, err := readNotificationAgents(t.Context(), s.reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(agents) != 1 {
		t.Fatal("one agent", agents)
	}
	got := agents[0]
	if got.Name != "Discord" || !got.Enabled || got.WebhookID != webhookID || got.Token != webhookToken || got.Username == nil || *got.Username != "MUM Bot" || !got.MatchAll {
		t.Fatalf("settings carried over: %+v", got)
	}
	if len(got.Triggers) != 2 || got.Triggers[0].Trigger != "REQUEST_PENDING" || got.Triggers[1].Trigger != "REQUEST_FAILED" || got.Triggers[0].Title != nil {
		t.Fatalf("events became triggers with default text: %+v", got.Triggers)
	}
	if countRows(t, s, "SELECT count(*) FROM sqlite_master WHERE name='discord_notifications'") != 0 {
		t.Fatal("the old table is gone")
	}
}

func TestUnsetDiscordLeavesNoAgent(t *testing.T) {
	s := storeBefore(t, "037", ``)
	agents, err := readNotificationAgents(t.Context(), s.reader)
	if err != nil || len(agents) != 0 {
		t.Fatal(agents, err)
	}
}

func TestServerConditionsBecomeTheAgentsServers(t *testing.T) {
	s := storeBefore(t, "038", `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(7,'Plex 4K','plex','http://plex.invalid'),(8,'Kavita','kavita','http://kavita.invalid');
INSERT INTO notification_agents(id,type,name,enabled,created_at,updated_at) VALUES(1,'discord','Picked',0,'2026-12-10T00:00:00Z','2026-12-10T00:00:00Z'),(2,'discord','Everything',0,'2026-12-10T00:00:00Z','2026-12-10T00:00:00Z');
INSERT INTO notification_agent_conditions(agent_id,position,field,operator,value) VALUES(1,0,'server','is','7'),(1,1,'server','is','99'),(1,2,'library','contains','kids'),(2,0,'server','is_not','8');`)
	agents, err := readNotificationAgents(t.Context(), s.reader)
	if err != nil || len(agents) != 2 {
		t.Fatal(agents, err)
	}
	picked, everything := agents[0], agents[1]
	if picked.AllServers || len(picked.Servers) != 1 || picked.Servers[0] != 7 {
		t.Fatalf("a server picked by a condition becomes the agent's server: %+v", picked)
	}
	if !everything.AllServers || len(everything.Servers) != 0 {
		t.Fatalf("an agent without picked servers keeps all servers: %+v", everything)
	}
	for _, agent := range agents {
		for _, c := range agent.Conditions {
			if c.Field == "server" {
				t.Fatal("server conditions are gone", agent.Conditions)
			}
		}
	}
	if len(picked.Conditions) != 1 || picked.Conditions[0].Field != "library" {
		t.Fatal("other conditions stay", picked.Conditions)
	}
}

func TestAgentsForOneTypeHearTheWholeType(t *testing.T) {
	s := storeBefore(t, "040", `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(7,'Plex 4K','plex','http://plex.invalid');
INSERT INTO notification_agents(id,type,name,enabled,all_servers,service_type,created_at,updated_at) VALUES
 (1,'discord','Every Plex',0,1,'plex','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z'),
 (2,'discord','One Plex',0,0,'plex','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z'),
 (3,'discord','Everything',0,1,'','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z');
INSERT INTO notification_agent_servers(agent_id,server_id) VALUES(2,7);`)
	agents, err := readNotificationAgents(t.Context(), s.reader)
	if err != nil || len(agents) != 3 {
		t.Fatal(agents, err)
	}
	if a := agents[0]; a.AllServers || !slices.Equal(a.ServiceTypes, []string{"plex"}) || len(a.Servers) != 0 {
		t.Fatalf("an agent for every server of a type keeps the whole type: %+v", a)
	}
	if a := agents[1]; a.AllServers || len(a.ServiceTypes) != 0 || !slices.Equal(a.Servers, []int64{7}) {
		t.Fatalf("an agent for chosen servers keeps them: %+v", a)
	}
	if a := agents[2]; !a.AllServers || len(a.ServiceTypes) != 0 {
		t.Fatalf("an agent for every server stays so: %+v", a)
	}
}
