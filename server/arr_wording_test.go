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
	_, message := requestNoticeText(noticeRequestFailed, "Dune", nil, "", "")
	for _, text := range []string{trigger.Message, message} {
		if strings.Contains(text, "Radarr or Sonarr") || !strings.Contains(text, "Arr app") {
			t.Fatal(text)
		}
	}
}
