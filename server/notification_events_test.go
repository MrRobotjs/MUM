package main

import (
	"database/sql"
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
	createDestination(t, f.app, f.ownerToken, map[string]any{"name": "Playback", "triggers": playback})
	// An destination for episodes only never hears about a film.
	createDestination(t, f.app, f.ownerToken, map[string]any{"name": "Episodes", "triggers": playback,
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
	createDestination(t, a, token, map[string]any{"name": "Health", "triggers": []map[string]any{{"trigger": triggerServerDown}, {"trigger": triggerServerUp}}})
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
	createDestination(t, a, admin, map[string]any{"name": "Joins", "triggers": []map[string]any{{"trigger": triggerInvitationUsed}}})
	if w := apiRequest(a, "POST", "/api/public/invitations/"+token+"/redeem", "", redeemBody("New Recipient", newUUID()), nil); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := queuedNotices(t, s)
	if code := choose(a, admin, "invitation_used", true, false); code != 200 {
		t.Fatal(code)
	}
	if listed := notices(t, a, admin, noticeInvitationUsed); len(listed) != 1 || listed[0]["title"] != "Invitation used" || listed[0]["link"] != "/admin/invites" || !strings.Contains(listed[0]["message"].(string), " joined with invitation ") {
		t.Fatal(listed)
	}
	if !slices.Equal(noticeTriggers(got), []string{triggerInvitationUsed}) {
		t.Fatal(got)
	}
	if got[0].Title != "New Recipient joined" || !strings.Contains(got[0].Description, "friends") || !strings.Contains(got[0].Description, "Provision 0") {
		t.Fatal("text", got[0])
	}
}

func TestSavedConditionsNameThePerson(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	createDestination(t, a, token, map[string]any{"conditions": []map[string]any{
		{"field": "user", "operator": "is", "value": owner.UUID},
		{"field": "user", "operator": "is", "value": "gone-account"},
	}})
	conditions := destinationList(t, a, token)[0].(map[string]any)["conditions"].([]any)
	labels := []any{}
	for _, c := range conditions {
		labels = append(labels, c.(map[string]any)["label"])
	}
	if !slices.Equal(labels, []any{"owner", nil}) {
		t.Fatal(labels)
	}
}

func TestDestinationsOnlyHearFromTheirServers(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	first, firstMode := providerFixture(t, "jellyfin")
	second, secondMode := providerFixture(t, "jellyfin")
	one := createManagedServer(t, a, token, "jellyfin", first.URL)
	w := apiRequest(a, "POST", "/api/servers", token, map[string]any{"server_nickname": "Second jellyfin", "service_type": "jellyfin", "url": second.URL, "api_key": "fixture-secret"}, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	two := int64(responseData(t, w)["id"].(float64))
	triggers := []map[string]any{{"trigger": triggerServerDown}}
	createDestination(t, a, token, map[string]any{"name": "Second only", "triggers": triggers, "all_servers": false, "servers": []int64{two}})
	createDestination(t, a, token, map[string]any{"name": "Every server", "triggers": triggers})
	for _, id := range []int64{one, two} {
		if _, _, err := a.checkServerHealth(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	queuedNotices(t, s)
	destinationOf := func() []string {
		rows, err := s.reader.Query("SELECT a.name FROM notification_deliveries d JOIN notification_destinations a ON a.id=d.destination_id ORDER BY d.id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			out = append(out, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		activityExec(t, s, "DELETE FROM notification_deliveries")
		return out
	}
	firstMode.Store(4)
	if _, _, err := a.checkServerHealth(t.Context(), one); err != nil {
		t.Fatal(err)
	}
	if got := destinationOf(); !slices.Equal(got, []string{"Every server"}) {
		t.Fatal("the first server going down", got)
	}
	secondMode.Store(4)
	if _, _, err := a.checkServerHealth(t.Context(), two); err != nil {
		t.Fatal(err)
	}
	if got := destinationOf(); !slices.Equal(got, []string{"Second only", "Every server"}) {
		t.Fatal("the second server going down", got)
	}
	// A deleted server leaves the list; the destination then hears from no server.
	activityExec(t, s, "DELETE FROM notification_destination_servers WHERE server_id=?", two)
	secondMode.Store(0)
	if _, err := a.markServerReachable(t.Context(), two); err != nil {
		t.Fatal(err)
	}
	if got := destinationOf(); len(got) != 0 {
		t.Fatal("no Server Back Up trigger on either destination", got)
	}
}

func TestDestinationServersAreCheckedAndListed(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	server := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	activityExec(t, s, `INSERT INTO media_servers(id,server_nickname,service_type,url) VALUES(50,'Comics','kavita','http://comics.invalid')`)
	w := apiRequest(a, "GET", "/api/settings/destinations", token, nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	listed := map[float64]map[string]any{}
	for _, row := range responseData(t, w)["servers"].([]any) {
		listed[row.(map[string]any)["id"].(float64)] = row.(map[string]any)
	}
	if got := listed[float64(server)]; got == nil || got["service_type"] != "jellyfin" || got["playback"] != true || got["name"] == "" {
		t.Fatal("a server that reports playback", listed)
	}
	if got := listed[50]; got == nil || got["playback"] != false || got["name"] != "Comics" {
		t.Fatal("a server without playback", listed)
	}
	for name, changes := range map[string]map[string]any{
		"no servers":       {"all_servers": false, "servers": []int64{}},
		"unknown server":   {"all_servers": false, "servers": []int64{999}},
		"repeated server":  {"all_servers": false, "servers": []int64{server, server}},
		"server condition": {"conditions": []map[string]any{{"field": "server", "operator": "is", "value": strconv.FormatInt(server, 10)}}},
	} {
		if w := apiRequest(a, "POST", "/api/settings/destinations", token, destinationBody(changes), nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	first := createDestination(t, a, token, map[string]any{"all_servers": false, "servers": []int64{50, server}})
	destination := destinationList(t, a, token)[0].(map[string]any)
	if destination["all_servers"] != false || len(destination["servers"].([]any)) != 2 {
		t.Fatal("servers saved", destination)
	}
	// Duplicate: a new destination takes another destination's saved webhook.
	copied := createDestination(t, a, token, map[string]any{"name": "Copy", "webhook_url": "", "webhook_from": first})
	var sameHook bool
	if err := s.reader.QueryRow("SELECT (SELECT webhook_id||webhook_token FROM notification_destinations WHERE id=?)=(SELECT webhook_id||webhook_token FROM notification_destinations WHERE id=?)", first, copied).Scan(&sameHook); err != nil || !sameHook {
		t.Fatal("the webhook was copied", err)
	}
	if w := apiRequest(a, "POST", "/api/settings/destinations", token, destinationBody(map[string]any{"webhook_url": "", "webhook_from": 999}), nil); w.Code != 400 {
		t.Fatal("copying from a missing destination", w.Code, w.Body.String())
	}
}

func TestDestinationsHearFromWholeTypesAndSingleServers(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	upstream, _ := providerFixture(t, "jellyfin")
	jellyfin := createManagedServer(t, a, token, "jellyfin", upstream.URL)
	activityExec(t, s, `INSERT INTO media_servers(id,server_nickname,service_type,url,color) VALUES(50,'Comics','kavita','http://comics.invalid','#22AA88'),(51,'More comics','kavita','http://more.invalid','')`)
	for name, changes := range map[string]map[string]any{
		"unknown type":   {"all_servers": false, "service_types": []string{"nope"}},
		"repeated type":  {"all_servers": false, "service_types": []string{"kavita", "kavita"}},
		"nothing chosen": {"all_servers": false, "service_types": []string{}, "servers": []int64{}},
	} {
		if w := apiRequest(a, "POST", "/api/settings/destinations", token, destinationBody(changes), nil); w.Code != 400 {
			t.Fatal(name, w.Code, w.Body.String())
		}
	}
	down := []map[string]any{{"trigger": triggerServerDown}}
	createDestination(t, a, token, map[string]any{"name": "Every Kavita", "all_servers": false, "service_types": []string{"kavita"}, "triggers": down})
	createDestination(t, a, token, map[string]any{"name": "Jellyfin and one Kavita", "all_servers": false, "servers": []int64{jellyfin, 51}, "triggers": down})
	createDestination(t, a, token, map[string]any{"name": "Kavita, and Jellyfin twice", "all_servers": false, "service_types": []string{"kavita", "jellyfin"}, "servers": []int64{jellyfin}, "triggers": down})
	destinations := destinationList(t, a, token)
	if got := destinations[2].(map[string]any); len(got["service_types"].([]any)) != 2 || len(got["servers"].([]any)) != 0 {
		t.Fatal("a server of a whole type is not kept as well", got)
	}
	w := apiRequest(a, "GET", "/api/settings/destinations", token, nil, nil)
	colours := map[float64]any{}
	for _, row := range responseData(t, w)["servers"].([]any) {
		colours[row.(map[string]any)["id"].(float64)] = row.(map[string]any)["color"]
	}
	if colours[50] != "#22AA88" || colours[51] != "" {
		t.Fatal("server colours are listed", colours)
	}
	heard := func(server int64) []string {
		t.Helper()
		if err := s.write(t.Context(), func(tx *sql.Tx) error { return queueServerNotice(t.Context(), tx, server, false) }); err != nil {
			t.Fatal(err)
		}
		var out []string
		rows, err := s.reader.Query("SELECT a.name FROM notification_deliveries d JOIN notification_destinations a ON a.id=d.destination_id ORDER BY a.id")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			out = append(out, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		activityExec(t, s, "DELETE FROM notification_deliveries")
		return out
	}
	if got := heard(50); !slices.Equal(got, []string{"Every Kavita", "Kavita, and Jellyfin twice"}) {
		t.Fatal("the first Kavita server", got)
	}
	if got := heard(51); !slices.Equal(got, []string{"Every Kavita", "Jellyfin and one Kavita", "Kavita, and Jellyfin twice"}) {
		t.Fatal("the second Kavita server", got)
	}
	if got := heard(jellyfin); !slices.Equal(got, []string{"Jellyfin and one Kavita", "Kavita, and Jellyfin twice"}) {
		t.Fatal("the Jellyfin server", got)
	}
}
