package main

import (
	"slices"
	"testing"
)

func TestNotificationDestinationsPreserveSettingsAndQueuedDeliveries(t *testing.T) {
	s := storeBefore(t, "069", `
INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(7,'Plex','plex','http://plex.invalid');
INSERT INTO notification_agents(id,type,name,enabled,all_servers,webhook_id,webhook_token,revision,created_at,updated_at)
 VALUES(12,'discord','Playback',1,0,'`+webhookID+`','`+webhookToken+`',4,'2026-12-14','2026-12-14');
INSERT INTO notification_agent_triggers(agent_id,trigger,title,message) VALUES(12,'PLAYBACK_START','Now playing','{title}');
INSERT INTO notification_agent_conditions(agent_id,position,field,operator,value) VALUES(12,0,'library','contains','Films');
INSERT INTO notification_agent_types(agent_id,service_type) VALUES(12,'jellyfin');
INSERT INTO notification_agent_servers(agent_id,server_id) VALUES(12,7);
INSERT INTO notification_deliveries(id,agent_id,trigger,body,attempts,next_attempt_at,created_at)
 VALUES(21,12,'PLAYBACK_START','{"content":"queued"}',2,'2099-01-01','2026-12-14');`)
	destination, err := readNotificationDestination(t.Context(), s.reader, 12)
	if err != nil {
		t.Fatal(err)
	}
	if destination.Name != "Playback" || !destination.Enabled || destination.AllServers || destination.Revision != 4 ||
		destination.WebhookID != webhookID || destination.Token != webhookToken || destination.Queued != 1 ||
		!slices.Equal(destination.Servers, []int64{7}) || !slices.Equal(destination.ServiceTypes, []string{"jellyfin"}) ||
		len(destination.Triggers) != 1 || destination.Triggers[0].Title == nil || *destination.Triggers[0].Title != "Now playing" ||
		len(destination.Conditions) != 1 || destination.Conditions[0].Value != "Films" {
		t.Fatal("destination settings changed during migration")
	}
	if n := countRows(t, s, "SELECT count(*) FROM notification_deliveries WHERE id=21 AND destination_id=12 AND attempts=2 AND json_extract(body,'$.content')='queued'"); n != 1 {
		t.Fatal("queued delivery changed during migration")
	}
	activityExec(t, s, "DELETE FROM notification_destinations WHERE id=12")
	if countRows(t, s, "SELECT count(*) FROM notification_deliveries WHERE id=21") != 0 {
		t.Fatal("deleting the destination no longer clears its queue")
	}
}

func TestDiscordSettingsBecomeTheFirstDestination(t *testing.T) {
	s := storeBefore(t, "037", `UPDATE discord_notifications SET enabled=1,webhook_id='`+webhookID+`',webhook_token='`+webhookToken+`',username='MUM Bot',events='["REQUEST_PENDING","REQUEST_FAILED"]' WHERE singleton=1;`)
	destinations, err := readNotificationDestinations(t.Context(), s.reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(destinations) != 1 {
		t.Fatal("one destination", destinations)
	}
	got := destinations[0]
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

func TestUnsetDiscordLeavesNoDestination(t *testing.T) {
	s := storeBefore(t, "037", ``)
	destinations, err := readNotificationDestinations(t.Context(), s.reader)
	if err != nil || len(destinations) != 0 {
		t.Fatal(destinations, err)
	}
}

func TestServerConditionsBecomeTheDestinationsServers(t *testing.T) {
	s := storeBefore(t, "038", `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(7,'Plex 4K','plex','http://plex.invalid'),(8,'Kavita','kavita','http://kavita.invalid');
INSERT INTO notification_agents(id,type,name,enabled,created_at,updated_at) VALUES(1,'discord','Picked',0,'2026-12-10T00:00:00Z','2026-12-10T00:00:00Z'),(2,'discord','Everything',0,'2026-12-10T00:00:00Z','2026-12-10T00:00:00Z');
INSERT INTO notification_agent_conditions(agent_id,position,field,operator,value) VALUES(1,0,'server','is','7'),(1,1,'server','is','99'),(1,2,'library','contains','kids'),(2,0,'server','is_not','8');`)
	destinations, err := readNotificationDestinations(t.Context(), s.reader)
	if err != nil || len(destinations) != 2 {
		t.Fatal(destinations, err)
	}
	picked, everything := destinations[0], destinations[1]
	if picked.AllServers || len(picked.Servers) != 1 || picked.Servers[0] != 7 {
		t.Fatalf("a server picked by a condition becomes the destination's server: %+v", picked)
	}
	if !everything.AllServers || len(everything.Servers) != 0 {
		t.Fatalf("an destination without picked servers keeps all servers: %+v", everything)
	}
	for _, destination := range destinations {
		for _, c := range destination.Conditions {
			if c.Field == "server" {
				t.Fatal("server conditions are gone", destination.Conditions)
			}
		}
	}
	if len(picked.Conditions) != 1 || picked.Conditions[0].Field != "library" {
		t.Fatal("other conditions stay", picked.Conditions)
	}
}

func TestDestinationsForOneTypeHearTheWholeType(t *testing.T) {
	s := storeBefore(t, "040", `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(7,'Plex 4K','plex','http://plex.invalid');
INSERT INTO notification_agents(id,type,name,enabled,all_servers,service_type,created_at,updated_at) VALUES
 (1,'discord','Every Plex',0,1,'plex','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z'),
 (2,'discord','One Plex',0,0,'plex','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z'),
 (3,'discord','Everything',0,1,'','2026-12-10T00:00:00Z','2026-12-10T00:00:00Z');
INSERT INTO notification_agent_servers(agent_id,server_id) VALUES(2,7);`)
	destinations, err := readNotificationDestinations(t.Context(), s.reader)
	if err != nil || len(destinations) != 3 {
		t.Fatal(destinations, err)
	}
	if a := destinations[0]; a.AllServers || !slices.Equal(a.ServiceTypes, []string{"plex"}) || len(a.Servers) != 0 {
		t.Fatalf("an destination for every server of a type keeps the whole type: %+v", a)
	}
	if a := destinations[1]; a.AllServers || len(a.ServiceTypes) != 0 || !slices.Equal(a.Servers, []int64{7}) {
		t.Fatalf("an destination for chosen servers keeps them: %+v", a)
	}
	if a := destinations[2]; !a.AllServers || len(a.ServiceTypes) != 0 {
		t.Fatalf("an destination for every server stays so: %+v", a)
	}
}

func TestSavedTriggersStayOnBesideSavedTexts(t *testing.T) {
	s := storeBefore(t, "094", `INSERT INTO notification_destinations(id,type,name,enabled,created_at,updated_at) VALUES(3,'discord','Old',0,'2026','2026');
INSERT INTO notification_destination_triggers(destination_id,trigger,title,message) VALUES(3,'REQUEST_PENDING',NULL,'{title}');`)
	destination, err := readNotificationDestination(t.Context(), s.reader, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(destination.Triggers) != 1 || *destination.Triggers[0].Message != "{title}" || len(destination.SavedTexts) != 0 {
		t.Fatalf("%+v %+v", destination.Triggers, destination.SavedTexts)
	}
}
