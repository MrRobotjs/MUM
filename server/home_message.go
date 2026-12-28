package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The message shown on everyone's Home page. It is only given to people who are
// signed in, so it isn't part of the general settings, which the sign-in page
// reads too.

const (
	homeMessageSetting  = "HOME_MESSAGE"
	homeMessageTitleMax = 100
	homeMessageTextMax  = 1000
)

type homeMessage struct {
	// Title can be empty.
	Title string `json:"title"`
	Text  string `json:"text"`
}

func validHomeMessage(m homeMessage) bool {
	return utf8.RuneCountInString(m.Title) <= homeMessageTitleMax && !strings.ContainsFunc(m.Title, unicode.IsControl) &&
		utf8.RuneCountInString(m.Text) <= homeMessageTextMax && !strings.ContainsFunc(m.Text, func(c rune) bool { return unicode.IsControl(c) && c != '\n' }) &&
		(m.Text != "" || m.Title == "")
}

// readHomeMessage is the message, or nil when there is none.
func readHomeMessage(ctx context.Context, tx *sql.Tx) (*homeMessage, error) {
	var saved string
	err := tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", homeMessageSetting).Scan(&saved)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m homeMessage
	if err := json.Unmarshal([]byte(saved), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// saveHomeMessage serves PUT /api/settings/home-message. An empty text removes
// the message.
func (a *App) saveHomeMessage(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "general_settings")
	if !ok {
		return
	}
	var input struct {
		Title *string `json:"title"`
		Text  *string `json:"text"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	var m homeMessage
	if input.Title != nil && input.Text != nil {
		m = homeMessage{Title: strings.TrimSpace(*input.Title), Text: strings.TrimSpace(strings.ReplaceAll(*input.Text, "\r\n", "\n"))}
	}
	if input.Title == nil || input.Text == nil || !validHomeMessage(m) {
		fail(w, 400, "INVALID_MESSAGE", "Write a message of up to 1000 characters, with a title of up to 100")
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "general_settings"); err != nil {
			return err
		}
		action := "settings.home_message.save"
		if m.Text == "" {
			action = "settings.home_message.remove"
			if _, err := tx.ExecContext(r.Context(), "DELETE FROM settings WHERE key=?", homeMessageSetting); err != nil {
				return err
			}
		} else {
			saved, err := json.Marshal(m)
			if err != nil {
				return err
			}
			if err := putSetting(r.Context(), tx, homeMessageSetting, string(saved)); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(r.Context(), "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,?,'{}',?)", p.UUID, action, utcTimestamp(time.Now()))
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	var saved *homeMessage
	if m.Text != "" {
		saved = &m
	}
	respond(w, 200, map[string]any{"message": saved})
}
