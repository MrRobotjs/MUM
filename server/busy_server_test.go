package main

import (
	"math/rand/v2"
	"net/http"
	"slices"
	"testing"
	"time"
)

// Listing an account's permissions must agree with the one rule every single
// check uses, whatever was given to whom.
func TestHeldPermissionsAgreeWithTheRule(t *testing.T) {
	s, p := permissionPeople(t)
	random := rand.New(rand.NewPCG(1, 2))
	some := func(insert string, args ...any) {
		for _, entry := range permissionCatalogue {
			if random.IntN(6) == 0 {
				activityExec(t, s, insert, append([]any{entry.ID}, args...)...)
			}
		}
	}
	for round := range 40 {
		activityExec(t, s, "DELETE FROM everyone_password_grants")
		activityExec(t, s, "DELETE FROM everyone_permissions")
		activityExec(t, s, "DELETE FROM role_password_grants")
		activityExec(t, s, "DELETE FROM admin_role_permissions WHERE role_id IN (SELECT role_id FROM admin_privileges WHERE user_uuid=?)", p["manager"])
		some("INSERT INTO everyone_permissions(permission_id) SELECT ?1 WHERE ?1<>'admin'")
		some("INSERT INTO everyone_password_grants(permission_id) SELECT permission_id FROM everyone_permissions WHERE permission_id=?")
		some("INSERT INTO admin_role_permissions(role_id,permission_id) SELECT role_id,?1 FROM admin_privileges WHERE user_uuid=?2 AND ?1<>'admin'", p["manager"])
		some("INSERT INTO role_password_grants(role_id,permission_id) SELECT role_id,permission_id FROM admin_role_permissions WHERE permission_id=?1 AND role_id IN (SELECT role_id FROM admin_privileges WHERE user_uuid=?2)", p["manager"])
		password, active, expires := any("hash"), 1, any(nil)
		if round%3 == 1 {
			password = nil
		}
		if round%10 == 9 {
			active = 0
		}
		if round%10 == 8 {
			expires = "2020-01-01T00:00:00Z"
		}
		activityExec(t, s, "UPDATE user_accounts SET password_hash=?,is_active=?,access_expires_at=? WHERE kind<>'owner'", password, active, expires)
		for who, id := range p {
			want := []string{}
			for _, entry := range permissionCatalogue {
				if holds(t, s, id, entry.Name) {
					want = append(want, entry.Name)
				}
			}
			slices.Sort(want)
			got, err := heldPermissions(t.Context(), s.reader, id)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("round %d, %s: got %v, want %v (%v)", round, who, got, want, err)
			}
		}
	}
}

// When many people sign in at once, they wait for their turn.
func TestSignInWaitsWhilePasswordsAreChecked(t *testing.T) {
	a, _ := testApp(t)
	bootstrapOwner(t, a)
	for range cap(a.passwordSlots) {
		a.passwordSlots <- struct{}{}
	}
	time.AfterFunc(100*time.Millisecond, func() { <-a.passwordSlots })
	w := apiRequest(a, http.MethodPost, "/api/auth/login", "", map[string]any{"username": "owner", "password": "a-strong-new-password"}, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

// TMDB takes about 40 calls a second. A rush is spread out below that; only
// what can't be answered in time is refused.
func TestTMDBCallsWaitForTheirTurn(t *testing.T) {
	c := newTMDBClient("")
	start := time.Now()
	perSecond := map[int]int{}
	refused := 0
	for range 1000 {
		wait, ok := c.turn(start)
		if !ok {
			refused++
			continue
		}
		perSecond[int(wait/time.Second)]++
	}
	for second, calls := range perSecond {
		if calls > 40 {
			t.Fatal(calls, "calls in second", second)
		}
	}
	if perSecond[0] < 20 || perSecond[1] < 15 || refused == 0 || len(perSecond) > int(tmdbLongestWait/time.Second)+1 {
		t.Fatal(perSecond, refused)
	}
	if wait, ok := c.turn(start.Add(time.Minute)); !ok || wait != 0 {
		t.Fatal("a quiet minute later a call had to wait", wait, ok)
	}
}

// A sign-in that waits for the database, for example during a large library
// sync, must not keep the next password from being checked.
func TestSignInFreesItsPlaceBeforeSaving(t *testing.T) {
	a, s := testApp(t)
	bootstrapOwner(t, a)
	tx, err := s.writer.Begin()
	if err != nil {
		t.Fatal(err)
	}
	const people = 6
	codes := make(chan int, people)
	for range people {
		go func() {
			codes <- apiRequest(a, http.MethodPost, "/api/auth/login", "", map[string]any{"username": "owner", "password": "a-strong-new-password"}, nil).Code
		}()
	}
	deadline := time.Now().Add(5 * time.Second)
	// Six people wait to be saved, more than may check a password at once.
	for s.writer.Stats().WaitCount < people && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	waiting := s.writer.Stats().WaitCount
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	for range people {
		if code := <-codes; code != 200 {
			t.Fatal(code)
		}
	}
	if waiting < people {
		t.Fatal("only", waiting, "passwords were checked while the database was busy")
	}
}
