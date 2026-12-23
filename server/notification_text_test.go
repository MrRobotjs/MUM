package main

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNotificationTextFillsParameters(t *testing.T) {
	got := renderNotificationText("{user} started {full_title} on {server}", map[string]string{"user": "Sam", "full_title": "Dune (2021)", "server": "Plex"}, 256)
	if got != "Sam started Dune (2021) on Plex" {
		t.Fatal(got)
	}
	if got := renderNotificationText("{user} and {missing}", map[string]string{"user": "Sam"}, 256); got != "Sam and" {
		t.Fatal("a parameter without a value is empty", got)
	}
}

func TestNotificationValuesRenderLiterally(t *testing.T) {
	got := renderNotificationText("{title}", map[string]string{"title": "**Bold** _x_ `code` {user} @everyone"}, 256)
	if strings.Contains(got, "**Bold**") || strings.Contains(got, "`code`") || !strings.Contains(got, `\*\*Bold\*\*`) {
		t.Fatal("markdown in a value is escaped", got)
	}
	if !strings.Contains(got, "{user}") {
		t.Fatal("a parameter inside a value is not filled again", got)
	}
	// Mentions are switched off in the message body; the text itself may say @everyone.
	if !strings.Contains(got, "everyone") {
		t.Fatal(got)
	}
}

func TestNotificationTextIsCut(t *testing.T) {
	got := renderNotificationText("{title}", map[string]string{"title": strings.Repeat("é", 300)}, 256)
	if utf8.RuneCountInString(got) > 256 || !strings.HasSuffix(got, "…") {
		t.Fatal(utf8.RuneCountInString(got))
	}
}

func TestUnknownParametersAreReported(t *testing.T) {
	if got := templateParameterErrors("PLAYBACK_START", "{user} watched {titel} on {server} {usr}"); !slices.Equal(got, []string{"titel", "usr"}) {
		t.Fatal(got)
	}
	if got := templateParameterErrors("SERVER_DOWN", "{server} is down {user}"); !slices.Equal(got, []string{"user"}) {
		t.Fatal("parameters belong to their trigger", got)
	}
	if got := templateParameterErrors("REQUEST_PENDING", "Literal {braces with spaces} are fine {requester}"); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestEveryTriggerHasDefaultsThatUseItsOwnParameters(t *testing.T) {
	seen := map[string]bool{}
	for _, trigger := range notificationTriggers {
		if seen[trigger.ID] || trigger.Label == "" || trigger.Group == "" || trigger.Title == "" || trigger.Message == "" {
			t.Fatal("complete and unique", trigger.ID)
		}
		seen[trigger.ID] = true
		if bad := templateParameterErrors(trigger.ID, trigger.Title+" "+trigger.Message); len(bad) > 0 {
			t.Fatal(trigger.ID, bad)
		}
		for _, field := range trigger.Fields {
			if !slices.ContainsFunc(conditionFields, func(f conditionField) bool { return f.ID == field }) {
				t.Fatal(trigger.ID, "unknown condition field", field)
			}
		}
	}
	for _, kind := range channelEvents {
		if !seen[kind] {
			t.Fatal("every request notice is a trigger", kind)
		}
	}
}

func TestEveryParameterIsDescribed(t *testing.T) {
	described := map[string]bool{}
	for _, p := range notificationParameters {
		if described[p.Name] || p.Group == "" || p.Description == "" {
			t.Fatal("complete and unique", p)
		}
		described[p.Name] = true
		if _, ok := sampleValues[p.Name]; !ok && p.Name != "datetime" {
			t.Fatal("no sample value", p.Name)
		}
	}
	for _, trigger := range notificationTriggers {
		for _, name := range trigger.Parameters {
			if !described[name] {
				t.Fatal(trigger.ID, "has an undescribed parameter", name)
			}
		}
	}
}
