package main

import (
	"maps"
	"testing"
)

func TestIssueServerColorIsVisibleInListAndThread(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	member, memberUUID := requestMember(t, a, s, owner, "member")
	catalogueTitle(t, s, "movie", 603, nil)
	home := serverID(t, s, "Plex Home")
	linkServer(t, s, memberUUID, home)
	activityExec(t, s, "UPDATE media_servers SET color='#123456' WHERE id=?", home)
	body := maps.Clone(connectionIssue)
	body["server_id"] = home
	id := newIssue(t, a, member, body)
	thread := issueThread(t, a, member, id)["issue"].(map[string]any)
	if thread["server_color"] != "#123456" {
		t.Fatal(thread)
	}
	list := issueList(t, a, member, "")
	if len(list) != 1 || list[0].(map[string]any)["server_color"] != "#123456" {
		t.Fatal(list)
	}
	activityExec(t, s, "UPDATE media_servers SET color='' WHERE id=?", home)
	thread = issueThread(t, a, member, id)["issue"].(map[string]any)
	if thread["server_color"] != nil {
		t.Fatal(thread)
	}
}
