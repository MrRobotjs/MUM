package main

import (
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
