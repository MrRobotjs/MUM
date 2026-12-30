package main

import (
	"encoding/json"
	"testing"
)

func TestDeletePendingPlexAccountAfterDeclinedShare(t *testing.T) {
	const sent = "https://plex.tv/api/invites/requested"
	const shares = "https://plex.tv/api/servers/machine-A/shared_servers"
	const friendOnly = `<MediaContainer size="1"><Invite id="42" friend="1" home="0" server="0"/></MediaContainer>`
	const pendingShare = `<MediaContainer size="1"><Invite id="42" friend="1" home="0" server="1"><Server name="Family" numLibraries="6"/></Invite></MediaContainer>`
	// The fixture rejects every write to Plex, including cancelling a friend request.
	var responses map[string]string
	p, _ := plexShareFixture(t, func(m map[string]string) {
		responses = m
		m["https://plex.tv/api/users/"] = `<MediaContainer size="0"/>`
		m[shares] = `<MediaContainer size="0"/>`
		m[sent] = friendOnly
	})
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	a.ProviderHTTP = p.client
	server := seedServer(t, s)
	activityExec(t, s, "UPDATE media_servers SET service_type='plex',url='http://fixture.invalid',api_key='fixture-secret' WHERE id=?", server)
	activityExec(t, s, "UPDATE provider_settings SET enabled=1 WHERE provider_id='plex'")
	id := seedService(t, s, server)
	activityExec(t, s, `UPDATE service_accounts SET external_user_id='42',external_username='Reader',is_active=0,service_settings='{"invitation_pending":true}' WHERE uuid=?`, id)
	w := apiRequest(a, "POST", "/api/users/edit/prepare", token, map[string]any{"request_id": newUUID(), "user_uuids": []string{id}, "operation": map[string]any{"action": "delete_users"}}, nil)
	var prepared struct{ Data editReceipt }
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &prepared) != nil || prepared.Data.Summary["pending"] != 1 {
		t.Fatalf("prepare %d %s", w.Code, w.Body.String())
	}
	w = apiRequest(a, "POST", "/api/edit-operations/"+prepared.Data.ID+"/execute", token, map[string]any{"revision": prepared.Data.Revision, "acknowledge_effects": true}, nil)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	receipt := waitEdit(t, a, token, prepared.Data.ID)
	if receipt.Summary["deleted"] != 1 || countRows(t, s, "SELECT count(*) FROM service_accounts") != 0 {
		t.Fatal(receipt)
	}

	req := editProviderRequest{Action: "delete_users", ID: "42", Name: "Reader"}
	snapshot, err := p.prepareEditUser(t.Context(), req)
	if err != nil || !snapshot.Absent {
		t.Fatal("expected confirmed absence", err)
	}
	for _, invite := range []string{
		pendingShare,
		`<MediaContainer size="1"><Invite id="42" friend="1" home="1" server="0"/></MediaContainer>`,
		`<MediaContainer size="1"><Invite id="42" friend="0" home="0" server="0"/></MediaContainer>`,
		`<MediaContainer size="2"><Invite id="42" friend="1" home="0" server="0"/></MediaContainer>`,
	} {
		responses[sent] = invite
		if _, err := p.prepareEditUser(t.Context(), req); err == nil {
			t.Fatal("unexpected confirmation of absence", invite)
		}
	}
	responses[sent] = friendOnly
	responses[shares] = `<MediaContainer size="1"><SharedServer id="700" userID="42"/></MediaContainer>`
	if result, err := p.executeEditUser(t.Context(), req, snapshot, nil); err == nil || result.Outcome == "deleted" {
		t.Fatal("new share must block removal", result)
	}
}
