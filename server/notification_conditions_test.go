package main

import "testing"

func TestConditionsMatchAllOrAny(t *testing.T) {
	ev := notificationEvent{Trigger: triggerPlaybackStart, Person: "p1", Account: "a1", ServerID: 3, MediaType: "movie", Library: "Kids Movies", PlayMethod: "transcode"}
	movie := agentCondition{Field: "media_type", Operator: "is", Value: "movie"}
	episode := agentCondition{Field: "media_type", Operator: "is", Value: "episode"}
	if !conditionsMatch(nil, true, ev) {
		t.Fatal("no conditions send everything")
	}
	if !conditionsMatch([]agentCondition{movie}, true, ev) || conditionsMatch([]agentCondition{movie, episode}, true, ev) {
		t.Fatal("all must match")
	}
	if !conditionsMatch([]agentCondition{movie, episode}, false, ev) || conditionsMatch([]agentCondition{episode}, false, ev) {
		t.Fatal("any one is enough")
	}
}

func TestConditionOperators(t *testing.T) {
	ev := notificationEvent{Trigger: triggerPlaybackStart, Person: "p1", Account: "a1", ServerID: 3, Library: "Kids Movies", PlayMethod: "direct_play"}
	for _, c := range []struct {
		cond agentCondition
		want bool
	}{
		{agentCondition{"library", "contains", "kids", nil}, true},
		{agentCondition{"library", "is", "kids movies", nil}, true},
		{agentCondition{"library", "is_not", "Kids Movies", nil}, false},
		{agentCondition{"user", "is", "p1", nil}, true},
		{agentCondition{"user", "is", "a1", nil}, true},
		{agentCondition{"user", "is_not", "p2", nil}, true},
		{agentCondition{"play_method", "is_not", "transcode", nil}, true},
	} {
		if got := conditionsMatch([]agentCondition{c.cond}, true, ev); got != c.want {
			t.Fatal(c.cond, got)
		}
	}
}

func TestConditionsOnDetailsAnEventLacksAreSkipped(t *testing.T) {
	down := notificationEvent{Trigger: triggerServerDown, ServerID: 3}
	if !conditionsMatch([]agentCondition{{"media_type", "is", "movie", nil}}, true, down) {
		t.Fatal("a server going down has no media type")
	}
	if !conditionsMatch([]agentCondition{{"user", "is", "p2", nil}, {"library", "is", "x", nil}}, true, down) {
		t.Fatal("a server going down has no person or library either")
	}
}

func TestConditionsAreChecked(t *testing.T) {
	for name, conds := range map[string][]agentCondition{
		"unknown field":      {{"colour", "is", "red", nil}},
		"contains on a pick": {{"media_type", "contains", "mov", nil}},
		"empty value":        {{"library", "is", "", nil}},
		"unknown media type": {{"media_type", "is", "hologram", nil}},
		"server condition":   {{"server", "is", "4", nil}},
	} {
		if validateConditions(conds) == nil {
			t.Fatal(name)
		}
	}
	many := make([]agentCondition, 21)
	for i := range many {
		many[i] = agentCondition{"library", "contains", "a", nil}
	}
	if validateConditions(many) == nil || validateConditions(many[:20]) != nil {
		t.Fatal("at most 20")
	}
}
