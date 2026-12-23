package main

import (
	"strings"
	"testing"
)

// Messages about requests going out speak of Arr apps, so they stay right as
// more kinds of app are added.
func TestRequestMessagesSpeakOfArrApps(t *testing.T) {
	trigger, ok := findTrigger(noticeRequestFailed)
	if !ok {
		t.Fatal("no request failed notice")
	}
	_, message := requestNotice{Kind: noticeRequestFailed, MediaType: "movie", Title: "Dune"}.text()
	for _, text := range []string{trigger.Message, message} {
		if strings.Contains(text, "Radarr or Sonarr") || !strings.Contains(text, "Arr app") {
			t.Fatal(text)
		}
	}
}
