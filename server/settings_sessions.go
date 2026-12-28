package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// How long sign-ins last (sessions.go), set under Users, General. Where MUM
// is reached and how its cookies are marked is on the Network page.

func (a *App) sessionSettings(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "system_settings"); !ok {
		return
	}
	idle, max := sessionLimits(r.Context(), a.store.reader)
	respond(w, 200, map[string]any{"session_idle_days": int(idle / (24 * time.Hour)), "session_max_days": int(max / (24 * time.Hour))})
}

func (a *App) saveSessionSettings(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "system_settings")
	if !ok {
		return
	}
	var input struct {
		IdleDay *int `json:"session_idle_days"`
		MaxDay  *int `json:"session_max_days"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.IdleDay == nil || input.MaxDay == nil {
		fail(w, 400, "INVALID_SETTINGS", "Send session_idle_days and session_max_days")
		return
	}
	idleDays, maxDays := *input.IdleDay, *input.MaxDay
	if idleDays < 1 || idleDays > maxSessionIdleDays || maxDays < 1 || maxDays > maxSessionMaxDays || idleDays > maxDays {
		fail(w, 400, "INVALID_SESSION_LENGTH", "Use 1 to 90 days without use and 1 to 365 days in all, with the first no longer than the second")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "system_settings"); err != nil {
			return err
		}
		for key, value := range map[string]string{"SESSION_IDLE_DAYS": strconv.Itoa(idleDays), "SESSION_MAX_DAYS": strconv.Itoa(maxDays)} {
			if err := putSetting(r.Context(), tx, key, value); err != nil {
				return err
			}
		}
		// Apply the new limits to existing sessions inside the same transaction.
		rows, err := tx.QueryContext(r.Context(), "SELECT id,created_at,coalesce(last_used_at,created_at),refresh_expires_at FROM app_sessions")
		if err != nil {
			return err
		}
		type expiryUpdate struct {
			id, expires string
			expired     bool
		}
		var updates []expiryUpdate
		now := time.Now()
		for rows.Next() {
			var id, created, used, old string
			if err := rows.Scan(&id, &created, &used, &old); err != nil {
				rows.Close()
				return err
			}
			createdAt, e1 := time.Parse(time.RFC3339Nano, created)
			usedAt, e2 := time.Parse(time.RFC3339Nano, used)
			oldExpiry, e3 := time.Parse(time.RFC3339Nano, old)
			expires := sessionExpiry(createdAt, usedAt, time.Duration(idleDays)*24*time.Hour, time.Duration(maxDays)*24*time.Hour)
			updates = append(updates, expiryUpdate{id: id, expires: utcTimestamp(expires), expired: e1 != nil || e2 != nil || e3 != nil || !oldExpiry.After(now) || !expires.After(now)})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, update := range updates {
			if update.expired {
				if _, err := tx.ExecContext(r.Context(), "DELETE FROM app_sessions WHERE id=?", update.id); err != nil {
					return err
				}
			} else {
				if _, err := tx.ExecContext(r.Context(), "UPDATE app_sessions SET refresh_expires_at=? WHERE id=?", update.expires, update.id); err != nil {
					return err
				}
			}
		}
		details, _ := json.Marshal(map[string]any{"session_idle_days": idleDays, "session_max_days": maxDays})
		_, err = tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'settings.sessions.save',?,?)", p.UUID, string(details), utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"session_idle_days": idleDays, "session_max_days": maxDays})
}
