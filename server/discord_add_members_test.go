package main

import (
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// addingApp is discordInvitationApp with the bot saved for the same
// application and the switch that adds people turned on.
func addingApp(t *testing.T) (*App, *Store, string, *discordOAuthFixture, string) {
	t.Helper()
	a, s, admin, f, create := discordInvitationApp(t)
	f.permissions, f.scope = "1", "identify guilds.join"
	sealed, err := s.sealSecret(discordBotSecret, botFixtureToken)
	if err != nil {
		t.Fatal(err)
	}
	activityExec(t, s, "UPDATE discord_bot_settings SET enabled=1,token=?,application_id=?,bot_name='Home bot' WHERE singleton=1", sealed, discordFixtureClient)
	w := apiRequest(a, "PATCH", "/api/settings/discord", admin, discordBody(2, map[string]any{"enable_oauth": true, "client_id": discordFixtureClient, "guild_id": botGuild, "server_invite_url": "https://discord.gg/fixture", "add_members": true}), nil)
	if w.Code != 200 || responseData(t, w)["add_members"] != true {
		t.Fatal(w.Code, w.Body.String())
	}
	_, token := create(true)
	return a, s, admin, f, token
}

func addsMembers(t *testing.T, a *App, token string) bool {
	t.Helper()
	w := apiRequest(a, "GET", "/api/public/invitations/"+token, "", nil, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)["discord"].(map[string]any)["adds_members"].(bool)
}

// connectDiscord signs in with the given choices and answers the scope asked
// for, where the person ends up, and the browser's cookie.
func connectDiscord(t *testing.T, a *App, token string, choices map[string]any) (scope, landed string, cookie *http.Cookie) {
	t.Helper()
	body := map[string]any{"invitation_revision": 1}
	maps.Copy(body, choices)
	w := apiRequest(a, "POST", "/api/public/invitations/"+token+"/discord-authorizations", "", body, nil)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == discordInviteCookie {
			cookie = c
		}
	}
	link, err := url.Parse(responseData(t, w)["redirect_url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	callback := apiRequest(a, "GET", discordCallbackPath+"?state="+url.QueryEscape(link.Query().Get("state"))+"&code=good-code", "", nil, cookie)
	return link.Query().Get("scope"), callback.Header().Get("Location"), cookie
}

func discordProof(t *testing.T, a *App, token string, cookie *http.Cookie) map[string]any {
	t.Helper()
	w := apiRequest(a, "GET", "/api/public/invitations/"+token+"/discord-authorization", "", nil, cookie)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return responseData(t, w)
}

func TestConnectingDiscordAddsThePersonToTheServer(t *testing.T) {
	a, _, _, f, token := addingApp(t)
	if !addsMembers(t, a, token) {
		t.Fatal("the invite should say that it adds people")
	}
	scope, landed, cookie := connectDiscord(t, a, token, map[string]any{"window": true})
	if scope != "identify guilds.join" || landed != "/sign-in-window?invite="+token+"&result=connected&service=discord" {
		t.Fatal(scope, landed)
	}
	if len(f.added) != 1 || f.added[0] != f.user {
		t.Fatal(f.added)
	}
	proof := discordProof(t, a, token, cookie)
	if proof["status"] != "verified" || proof["guild_verified"] != true {
		t.Fatal(proof)
	}
	if w := redeemWithDiscord(a, token, proof["authorization_id"].(string), cookie, "added"); w.Code != 202 && w.Code != 201 && w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestAFailedAddFallsBackToTheInviteLink(t *testing.T) {
	a, _, _, f, token := addingApp(t)

	// Someone Discord refuses for their own sake changes nothing for others.
	f.refuse = 40007
	_, landed, cookie := connectDiscord(t, a, token, nil)
	if landed != "/invite/"+token+"?discord=failed" || discordProof(t, a, token, cookie)["error_code"] != "DISCORD_JOIN_FAILED" {
		t.Fatal(landed)
	}
	if !addsMembers(t, a, token) {
		t.Fatal("one refused person must not stop the others")
	}

	// They join with the link and are checked instead.
	f.scope = "identify guilds"
	scope, landed, cookie := connectDiscord(t, a, token, map[string]any{"joined_already": true})
	if scope != "identify guilds" || !strings.HasSuffix(landed, "?discord=connected") || discordProof(t, a, token, cookie)["guild_verified"] != true || len(f.added) != 0 {
		t.Fatal(scope, landed, f.added)
	}

	// A bot that isn't allowed to do it stops it for everyone for a while.
	f.scope, f.refuse = "identify guilds.join", 50013
	connectDiscord(t, a, token, nil)
	if addsMembers(t, a, token) {
		t.Fatal("invites should go through the link after the bot was refused")
	}
	f.scope = "identify guilds"
	if scope, _, _ = connectDiscord(t, a, token, nil); scope != "identify guilds" {
		t.Fatal(scope)
	}
}

func TestAddingPeopleNeedsAWorkingBot(t *testing.T) {
	a, s, admin, f, token := addingApp(t)
	check := func(problem any, link string) {
		t.Helper()
		w := apiRequest(a, "GET", "/api/settings/discord/add-members", admin, nil, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		data := responseData(t, w)
		got, _ := data["invite_url"].(string)
		if data["problem"] != problem || link == "" && got != "" || link != "" && !strings.Contains(got, link) {
			t.Fatal(w.Body.String())
		}
	}
	check(nil, "")
	f.permissions = "8"
	check(nil, "")
	f.permissions = "1024"
	check("no_permission", "guild_id="+botGuild)
	f.permissions = ""
	check("not_in_server", "permissions=19457")

	f.permissions = "1"
	a.discordBot.pauseAdding()
	check(nil, "")
	if !addsMembers(t, a, token) {
		t.Fatal("a good check should let invites add people again")
	}

	activityExec(t, s, "UPDATE discord_bot_settings SET application_id='523456789012345678' WHERE singleton=1")
	check("other_app", "")
	if addsMembers(t, a, token) {
		t.Fatal("a bot of another application can't add people")
	}
	activityExec(t, s, "UPDATE discord_bot_settings SET application_id=?,enabled=0 WHERE singleton=1", discordFixtureClient)
	check("no_bot", "")
	if addsMembers(t, a, token) {
		t.Fatal("a bot that is off can't add people")
	}

	if w := apiRequest(a, "PATCH", "/api/settings/discord", admin, discordBody(3, map[string]any{"enable_oauth": true, "client_id": discordFixtureClient, "guild_id": "", "server_invite_url": "", "add_members": true}), nil); w.Code != 400 || !strings.Contains(w.Body.String(), "DISCORD_GUILD_REQUIRED") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := apiRequest(a, "GET", "/api/settings/discord/add-members", "", nil, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
}
