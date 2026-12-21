package main

import (
	"slices"
	"testing"
)

// issueCan returns the actions the thread says the account may take.
func issueCan(t *testing.T, a *App, token string, id int64) map[string]any {
	t.Helper()
	can, ok := issueOf(t, a, token, id)["can"].(map[string]any)
	if !ok {
		t.Fatalf("thread has no can flags: %v", issueOf(t, a, token, id))
	}
	return can
}

func canStatuses(can map[string]any) []string {
	var statuses []string
	for _, status := range can["statuses"].([]any) {
		statuses = append(statuses, status.(string))
	}
	return statuses
}

func TestIssueThreadSaysWhatEachAccountMayDo(t *testing.T) {
	a, s, owner, reporter, id := issueSetup(t)
	moderator, _ := requestMember(t, a, s, owner, "moderator", "manage_issues")
	reader, _ := requestMember(t, a, s, owner, "reader")

	can := issueCan(t, a, reporter, id)
	if got := canStatuses(can); !slices.Equal(got, []string{"fixed"}) {
		t.Fatalf("reporter statuses: %v", got)
	}
	for flag, want := range map[string]bool{"edit": true, "change_visibility": true, "close_as_duplicate": false, "change_progress": false, "lock": false, "delete": false, "see_anonymous_reporter": true} {
		if can[flag] != want {
			t.Fatalf("reporter %s: %v", flag, can[flag])
		}
	}
	can = issueCan(t, a, reader, id)
	if got := canStatuses(can); len(got) != 0 {
		t.Fatalf("reader statuses: %v", got)
	}
	for _, flag := range []string{"edit", "change_visibility", "close_as_duplicate", "change_progress", "lock", "delete", "see_anonymous_reporter"} {
		if can[flag] != false {
			t.Fatalf("reader %s: %v", flag, can[flag])
		}
	}
	can = issueCan(t, a, moderator, id)
	if got := canStatuses(can); !slices.Equal(got, []string{"fixed", "not_planned", "duplicate"}) {
		t.Fatalf("moderator statuses: %v", got)
	}
	for _, flag := range []string{"edit", "change_visibility", "close_as_duplicate", "change_progress", "lock", "delete", "see_anonymous_reporter"} {
		if can[flag] != true {
			t.Fatalf("moderator %s: %v", flag, can[flag])
		}
	}

	if got := setIssueStatus(a, reporter, id, "fixed", 1); got != 200 {
		t.Fatalf("reporter close: %d", got)
	}
	if got := canStatuses(issueCan(t, a, reporter, id)); !slices.Equal(got, []string{"open"}) {
		t.Fatalf("reporter statuses after closing: %v", got)
	}
	if got := canStatuses(issueCan(t, a, moderator, id)); !slices.Equal(got, []string{"open", "not_planned", "duplicate"}) {
		t.Fatalf("moderator statuses on a fixed issue: %v", got)
	}
	if got := setIssueStatus(a, moderator, id, "not_planned", 2); got != 200 {
		t.Fatalf("moderator closure: %d", got)
	}
	if got := canStatuses(issueCan(t, a, reporter, id)); len(got) != 0 {
		t.Fatalf("reporter statuses after a moderator closed it: %v", got)
	}
}

func TestDuplicateIssueCanBeRetargeted(t *testing.T) {
	a, s, owner, reporter, id := issueSetup(t)
	moderator, _ := requestMember(t, a, s, owner, "moderator", "manage_issues")
	other := newIssue(t, a, reporter, audioIssue)
	if got := closeAsDuplicate(a, moderator, other, id, 1); got != 200 {
		t.Fatalf("close as duplicate: %d", got)
	}
	can := issueCan(t, a, moderator, other)
	if got := canStatuses(can); !slices.Equal(got, []string{"open", "fixed", "not_planned", "duplicate"}) || can["close_as_duplicate"] != true {
		t.Fatalf("duplicate statuses: %v", can)
	}
}

func TestOwnerFollowsTheIssueTheirReportDuplicates(t *testing.T) {
	a, s, owner, reporter, id := issueSetup(t)
	duplicate := newIssue(t, a, owner, audioIssue)
	if got := closeAsDuplicate(a, owner, duplicate, id, 1); got != 200 {
		t.Fatalf("close as duplicate: %d", got)
	}
	if n := countRows(t, s, "SELECT count(*) FROM issue_subscriptions f JOIN user_accounts u ON u.uuid=f.user_uuid WHERE f.issue_id=? AND u.kind='owner'", id); n != 1 {
		t.Fatalf("owner follows the original: %d", n)
	}
	if issueOf(t, a, reporter, id)["followers"] != float64(1) {
		t.Fatal("the original does not count the owner as a follower")
	}
}
