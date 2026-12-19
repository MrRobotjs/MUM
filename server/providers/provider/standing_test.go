package provider

import "testing"

// The key holder is marked unless they own the server; an unknown key holder
// marks no one.
func TestMarkKeyHolder(t *testing.T) {
	users := []User{{ID: "1", Standing: StandingOwner}, {ID: "2", Standing: StandingAdministrator}, {ID: "3"}}
	MarkKeyHolder(users, "")
	MarkKeyHolder(users, "1")
	MarkKeyHolder(users, "2")
	if users[0].Standing != StandingOwner || users[1].Standing != StandingKeyHolder || users[2].Standing != "" {
		t.Fatal(users)
	}
}
