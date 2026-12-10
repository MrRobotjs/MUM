package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type queuedNotice struct {
	Trigger, Title, Description string
}

// queuedNotices reads and clears the waiting messages, oldest first.
func queuedNotices(t *testing.T, s *Store) []queuedNotice {
	t.Helper()
	rows, err := s.reader.Query("SELECT trigger,body FROM notification_deliveries ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []queuedNotice
	for rows.Next() {
		var trigger, body string
		if err := rows.Scan(&trigger, &body); err != nil {
			t.Fatal(err)
		}
		var message struct {
			Embeds []struct{ Title, Description string } `json:"embeds"`
		}
		if err := json.Unmarshal([]byte(body), &message); err != nil || len(message.Embeds) != 1 {
			t.Fatal(body, err)
		}
		out = append(out, queuedNotice{trigger, message.Embeds[0].Title, message.Embeds[0].Description})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "DELETE FROM notification_deliveries")
	return out
}

func noticeTriggers(list []queuedNotice) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = n.Trigger
	}
	return out
}

func TestPlaybackNoticesFollowWhatTheServerShows(t *testing.T) {
	f := activityReadFixture(t) // "session" is already playing
	playback := []map[string]any{{"trigger": triggerPlaybackStart}, {"trigger": triggerPlaybackStop}, {"trigger": triggerPlaybackPause}, {"trigger": triggerPlaybackResume}}
	createAgent(t, f.app, f.ownerToken, map[string]any{"name": "Playback", "triggers": playback})
	// An agent for episodes only never hears about a film.
	createAgent(t, f.app, f.ownerToken, map[string]any{"name": "Episodes", "triggers": playback,
		"conditions": []map[string]any{{"field": "media_type", "operator": "is", "value": "episode"}}})

	row := func(id string, paused bool) map[string]any {
		r := activityFixtureRow()
		r["Id"], r["UserId"] = id, f.service
		r["PlayState"].(map[string]any)["IsPaused"] = paused
		r["PlayState"].(map[string]any)["PlayMethod"] = "DirectPlay"
		return r
	}
	applyDeviceSnapshot(t, f, row("session", false))
	if got := queuedNotices(t, f.store); len(got) != 0 {
		t.Fatal("a play that carries on is not news", got)
	}
	applyDeviceSnapshot(t, f, row("session", true))
	got := queuedNotices(t, f.store)
	if !slices.Equal(noticeTriggers(got), []string{triggerPlaybackPause}) || got[0].Description == "" {
		t.Fatal("pause", got)
	}
	if want := "A film on "; len(got[0].Description) < len(want) || got[0].Description[:len(want)] != want {
		t.Fatal("pause text", got[0])
	}
	applyDeviceSnapshot(t, f, row("session", true))
	if got := queuedNotices(t, f.store); len(got) != 0 {
		t.Fatal("still paused is not news", got)
	}
	applyDeviceSnapshot(t, f, row("session", false))
	if got := queuedNotices(t, f.store); !slices.Equal(noticeTriggers(got), []string{triggerPlaybackResume}) {
		t.Fatal("resume", got)
	}
	// The play ends and another begins in the same read.
	applyDeviceSnapshot(t, f, row("second", false))
	got = queuedNotices(t, f.store)
	if !slices.Equal(noticeTriggers(got), []string{triggerPlaybackStop, triggerPlaybackStart}) {
		t.Fatal("stop and start", got)
	}
	if got[1].Description == "" || got[1].Title == "" {
		t.Fatal("start text", got[1])
	}
	applyDeviceSnapshot(t, f, []map[string]any{}...)
	if got := queuedNotices(t, f.store); !slices.Equal(noticeTriggers(got), []string{triggerPlaybackStop}) {
		t.Fatal("stop", got)
	}
}

func TestServerNoticesOnlyWhenReachabilityChanges(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, mode := providerFixture(t, "jellyfin")
	id := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	createAgent(t, a, token, map[string]any{"name": "Health", "triggers": []map[string]any{{"trigger": triggerServerDown}, {"trigger": triggerServerUp}}})
	activityExec(t, s, "UPDATE media_servers SET last_status=NULL WHERE id=?", id)
	check := func() {
		t.Helper()
		if written, _, err := a.checkServerHealth(t.Context(), id); err != nil || !written {
			t.Fatal(written, err)
		}
	}
	check()
	if got := queuedNotices(t, s); len(got) != 0 {
		t.Fatal("a server's first verdict is not a change", got)
	}
	mode.Store(4)
	check()
	got := queuedNotices(t, s)
	if !slices.Equal(noticeTriggers(got), []string{triggerServerDown}) || got[0].Title == "" || got[0].Title[0] == '{' {
		t.Fatal("down", got)
	}
	check()
	if got := queuedNotices(t, s); len(got) != 0 {
		t.Fatal("still down is not news", got)
	}
	// An activity read that works is the server coming back.
	if _, err := a.markServerReachable(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if got := queuedNotices(t, s); !slices.Equal(noticeTriggers(got), []string{triggerServerUp}) {
		t.Fatal("up", got)
	}
	mode.Store(0)
	check()
	if got := queuedNotices(t, s); len(got) != 0 {
		t.Fatal("still up is not news", got)
	}
}

func TestInvitationUsedNoticeNamesWhoJoinedAndWhere(t *testing.T) {
	a, s := testApp(t)
	admin, _ := bootstrapOwner(t, a)
	inviteID, token, _ := prepareInvitation(t, a, admin, newProvisioningFixture(t, ""))
	activityExec(t, s, "UPDATE invites SET custom_path='friends' WHERE id=?", inviteID)
	createAgent(t, a, admin, map[string]any{"name": "Joins", "triggers": []map[string]any{{"trigger": triggerInvitationUsed}}})
	if w := apiRequest(a, "POST", "/api/public/invitations/"+token+"/redeem", "", redeemBody("New Recipient", newUUID()), nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := queuedNotices(t, s)
	if !slices.Equal(noticeTriggers(got), []string{triggerInvitationUsed}) {
		t.Fatal(got)
	}
	if got[0].Title != "New Recipient joined" || !strings.Contains(got[0].Description, "friends") || !strings.Contains(got[0].Description, "Provision 0") {
		t.Fatal("text", got[0])
	}
}

func TestSavedConditionsNameThePersonAndServer(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	createAgent(t, a, token, map[string]any{"conditions": []map[string]any{
		{"field": "user", "operator": "is", "value": owner.UUID},
		{"field": "server", "operator": "is_not", "value": strconv.FormatInt(server, 10)},
		{"field": "user", "operator": "is", "value": "gone-account"},
	}})
	var nickname string
	if err := s.reader.QueryRow("SELECT server_nickname FROM media_servers WHERE id=?", server).Scan(&nickname); err != nil {
		t.Fatal(err)
	}
	conditions := agentList(t, a, token)[0].(map[string]any)["conditions"].([]any)
	labels := []any{}
	for _, c := range conditions {
		labels = append(labels, c.(map[string]any)["label"])
	}
	if !slices.Equal(labels, []any{"owner", nickname, nil}) {
		t.Fatal(labels)
	}
}
