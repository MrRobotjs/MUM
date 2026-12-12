package main

import "time"

type arrSearchScheduleRule struct {
	Minute int    `json:"minute"`
	Action string `json:"action"`
	Limit  int    `json:"limit"`
}

func scheduledArrValues(rules []arrSearchScheduleRule, now time.Time, enabled bool, limit int) (bool, int) {
	minute := now.Hour()*60 + now.Minute()
	enableDistance, limitDistance := 1441, 1441
	for _, rule := range rules {
		distance := (minute - rule.Minute + 1440) % 1440
		switch rule.Action {
		case "enable", "disable":
			if distance < enableDistance {
				enabled, enableDistance = rule.Action == "enable", distance
			}
		case "limit":
			if distance < limitDistance {
				limit, limitDistance = rule.Limit, distance
			}
		}
	}
	return enabled, limit
}
