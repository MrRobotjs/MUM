package main

import "testing"

func TestAccountAvatar(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	owner, _ := s.Authenticate(t.Context(), token)
	user, err := s.CreateAccount(t.Context(), owner.UUID, "avatar-reader", "fixture-hash", false)
	if err != nil {
		t.Fatal(err)
	}
	session, err := s.issueSession(t.Context(), user, false)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/api/account/avatar"
	read := func() map[string]any { return responseData(t, apiRequest(a, "GET", path, session.Access, nil, nil)) }
	if p := read(); p["avatar_character"] != float64(0) || p["avatar_color"] != "" || p["avatar_revision"] != float64(1) {
		t.Fatal(p)
	}
	body := map[string]any{"expected_user_uuid": user, "avatar_revision": 1, "avatar_character": 80, "avatar_color": "#aa11bB"}
	save := func(want int) {
		t.Helper()
		if w := apiRequest(a, "PUT", path, session.Access, body, nil); w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if w := apiRequest(a, "PUT", path, "", body, nil); w.Code != 401 {
		t.Fatal(w.Code)
	}
	body["expected_user_uuid"] = owner.UUID
	save(403)
	body["expected_user_uuid"] = user
	for _, v := range []any{-1, 81, 0, 1.5, nil} {
		body["avatar_character"] = v
		save(400)
	}
	body["avatar_character"] = 80
	for _, v := range []any{"#123", "url(https://example.invalid)", "#FFFFFF00", "#000000\n", nil} {
		body["avatar_color"] = v
		save(400)
	}
	body["avatar_color"] = "#aa11bB"
	body["avatar_url"] = "https://example.invalid"
	save(400)
	delete(body, "avatar_url")
	save(200)
	save(409)
	if p := read(); p["avatar_character"] != float64(80) || p["avatar_color"] != "#AA11BB" || p["avatar_revision"] != float64(2) {
		t.Fatal(p)
	}
	if p := responseData(t, apiRequest(a, "GET", "/api/users/"+user, token, nil, nil)); p["avatar_character"] != float64(80) || p["avatar_color"] != "#AA11BB" {
		t.Fatal(p)
	}
	body["avatar_revision"], body["avatar_character"], body["avatar_color"] = 2, 0, ""
	save(200)
	if p := read(); p["avatar_character"] != float64(0) || p["avatar_color"] != "" || p["avatar_revision"] != float64(3) {
		t.Fatal(p)
	}
}
