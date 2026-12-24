package main

import (
	"context"
	"testing"
)

// These look at the database for one connection, as its live updates do.

func activityTick(t *testing.T, a *App, c *liveClient, all bool, last *activityRealtimeCursor) bool {
	t.Helper()
	view, err := a.hub.openView(t.Context(), c)
	if err != nil {
		return false
	}
	defer view.tx.Rollback()
	return a.hub.activityUpdate(t.Context(), view, c, all, last)
}

func notificationTick(t *testing.T, a *App, c *liveClient, last *notificationSignal, generation *uint64) bool {
	t.Helper()
	view, err := a.hub.openView(t.Context(), c)
	if err != nil {
		return false
	}
	defer view.tx.Rollback()
	return a.hub.notificationUpdate(t.Context(), view, c, last, generation)
}

func liveSignal(t *testing.T, a *App, user, token string, all bool, read func(*realtimeHub, context.Context, liveView, bool) ([32]byte, error)) ([32]byte, error) {
	t.Helper()
	view, err := a.hub.openView(t.Context(), &liveClient{owner: user, token: token})
	if err != nil {
		return [32]byte{}, err
	}
	defer view.tx.Rollback()
	return read(a.hub, t.Context(), view, all)
}

// A connection is looked at only for the account it was opened by, and only
// administrators follow everyone's activity and history.
func TestLiveViewKeepsToItsAccount(t *testing.T) {
	a, s := testApp(t)
	token, _ := bootstrapOwner(t, a)
	memberToken, member := requestMember(t, a, s, token, "member")
	if _, err := a.hub.openView(t.Context(), &liveClient{owner: member, token: token}); err == nil {
		t.Fatal("another account's sign-in was accepted")
	}
	for _, read := range []func(*realtimeHub, context.Context, liveView, bool) ([32]byte, error){(*realtimeHub).activitySignal, (*realtimeHub).historySignal} {
		if _, err := liveSignal(t, a, member, memberToken, true, read); err == nil {
			t.Fatal("a member followed everyone")
		}
		if _, err := liveSignal(t, a, member, memberToken, false, read); err != nil {
			t.Fatal(err)
		}
	}
	if s.reader.Stats().InUse != 0 {
		t.Fatal("a look at the database was left open")
	}
}
