package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"slices"
)

// Request notices are written in the same transaction as the change they
// report. Administrators get one shared notice when a request is made and when
// it fails; the person who asked and everyone following it get their
// own notice when it is approved, declined or available. Accounts that turned
// request notices off get none.

const (
	noticeRequestPending   = "REQUEST_PENDING"
	noticeRequestFailed    = "REQUEST_FAILED"
	noticeRequestApproved  = "REQUEST_APPROVED"
	noticeRequestDeclined  = "REQUEST_DECLINED"
	noticeRequestAvailable = "REQUEST_AVAILABLE"
)

// notifyAdministrators adds a fresh shared notice. An earlier one of the same
// kind for the request is replaced, so a request that fails again is unread
// again.
func notifyAdministrators(ctx context.Context, tx *sql.Tx, request int64, kind string) error {
	if feature, err := readDiscoverSettings(ctx, tx); err != nil || !feature.Enabled {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_notifications WHERE request_id=? AND notification_type=? AND audience='administrators'", request, kind); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,request_id) VALUES(?,'administrators',?)", kind, request); err != nil {
		return err
	}
	return queueChannelNotice(ctx, tx, request, kind)
}

// notifyRequesters tells the person who asked and every follower. The
// channel message goes out whatever their own settings.
func notifyRequesters(ctx context.Context, tx *sql.Tx, request int64, kind string) error {
	if feature, err := readDiscoverSettings(ctx, tx); err != nil || !feature.Enabled {
		return err
	}
	if err := queueChannelNotice(ctx, tx, request, kind); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO admin_notifications(notification_type,audience,recipient_uuid,request_id)
	 SELECT ?,'recipient',u.uuid,? FROM user_accounts u WHERE u.request_notifications=1 AND u.deleted_at IS NULL AND u.uuid IN (
	  SELECT requested_by FROM media_requests WHERE id=? UNION SELECT user_uuid FROM media_request_followers WHERE request_id=?)
	 ON CONFLICT DO NOTHING`, kind, request, request, request)
	return err
}

// resolveRequestNotices marks a request's shared notices handled, for example
// the pending notice once someone decides.
func resolveRequestNotices(ctx context.Context, tx *sql.Tx, request int64, kinds ...string) error {
	for _, kind := range kinds {
		if _, err := tx.ExecContext(ctx, "UPDATE admin_notifications SET resolved=1 WHERE request_id=? AND notification_type=? AND audience='administrators' AND resolved=0", request, kind); err != nil {
			return err
		}
	}
	return nil
}

// notificationViewer is who reads the inbox: administrators see the shared
// notices and their own; Review Requests and Review Issues holders see the
// shared request or issue notices too; everyone else sees only their own.
// Notices about someone's own plan always reach them.
type notificationViewer struct {
	UUID       string
	Admin      bool
	Reviewer   bool // reviews requests
	Moderator  bool // manages issues
	Requests   bool // request and issue notices are on
	ViewIssues bool
	Reveal     bool
}

// notificationScope limits notices to the viewer's, dismissed or not; use it
// with viewer.args(). It leaves out notices past the 30 days, except that
// plan endings are waiting, which lasts until someone checks them.
const notificationScope = ` FROM admin_notifications n LEFT JOIN admin_notification_receipts r ON r.notification_id=n.id AND r.user_uuid=?
 WHERE (n.audience='administrators' AND (? OR ? AND n.request_id IS NOT NULL OR ? AND n.issue_id IS NOT NULL) OR n.recipient_uuid=?) AND (? OR n.request_id IS NOT NULL OR n.issue_id IS NOT NULL OR n.member_id IS NOT NULL)
 AND ((n.request_id IS NULL AND n.issue_id IS NULL) OR ?)
 AND (n.occurred_at>=` + notificationCutoffSQL + ` OR n.notification_type='SUBSCRIPTION_ENDINGS_HELD' AND n.resolved=0)
 AND (n.issue_id IS NULL OR n.audience='administrators' OR EXISTS (
  SELECT 1 FROM media_issues i WHERE i.id=n.issue_id AND (i.reported_by=n.recipient_uuid OR (i.visibility='public' AND ? AND EXISTS (
   SELECT 1 FROM issue_subscriptions f WHERE f.issue_id=i.id AND f.user_uuid=n.recipient_uuid
  )))
 ))`

// notificationFrom also leaves out what the viewer dismissed.
const notificationFrom = notificationScope + ` AND coalesce(r.dismissed,0)=0`

func (v notificationViewer) args(extra ...any) []any {
	return append([]any{v.UUID, v.Admin, v.Reviewer, v.Moderator, v.UUID, v.Admin, v.Requests, v.ViewIssues}, extra...)
}

// loadNotificationViewer checks the session and reads what the account may see.
func loadNotificationViewer(ctx context.Context, tx *sql.Tx, actor, access string) (notificationViewer, error) {
	v := notificationViewer{UUID: actor}
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return v, err
	}
	held, err := heldPermissions(ctx, tx, actor)
	if err != nil {
		return v, err
	}
	v.Admin, v.Reviewer, v.Moderator = slices.Contains(held, "administrator"), slices.Contains(held, "review_requests"), slices.Contains(held, "review_issues")
	v.Reveal = slices.Contains(held, "reveal_anonymous_reporters")
	v.ViewIssues = slices.Contains(held, "view_issues")
	err = tx.QueryRowContext(ctx, "SELECT request_notifications FROM user_accounts WHERE uuid=?", actor).Scan(&v.Requests)
	return v, err
}

// requestNotice is what a notice about a request says. Who is the requester's
// name, shown only on administrators' notices.
type requestNotice struct {
	Kind, MediaType string
	Title, Artist   string
	Year            *int64
	Who, Reason     string
}

// noticeTitle names a title in a notice: "The Matrix" (1999), or "Blonde" by
// Frank Ocean (2016).
func noticeTitle(title, artist string, year *int64) string {
	name := fmt.Sprintf("%q", title)
	if artist != "" {
		name += " by " + artist
	}
	if year != nil {
		name += fmt.Sprintf(" (%d)", *year)
	}
	return name
}

func (n requestNotice) text() (title, message string) {
	name := noticeTitle(n.Title, n.Artist, n.Year)
	switch n.Kind {
	case noticeRequestPending:
		return "New request", fmt.Sprintf("%s asked for %s.", n.Who, name)
	case noticeRequestFailed:
		return "Request failed", fmt.Sprintf("%s ran into a problem with its Arr app. Retry or decline it on Requests.", name)
	case noticeRequestApproved:
		return "Request approved", fmt.Sprintf("%s was approved and is on its way.", name)
	case noticeRequestDeclined:
		if n.Reason != "" {
			return "Request declined", fmt.Sprintf("%s was declined: %s", name, n.Reason)
		}
		return "Request declined", fmt.Sprintf("%s was declined.", name)
	}
	if n.MediaType == "album" {
		return "Now available", fmt.Sprintf("%s is ready to listen to.", name)
	}
	return "Now available", fmt.Sprintf("%s is ready to watch.", name)
}

// requestNotificationSetting serves GET and PUT /api/account/request-notifications:
// whether the signed-in account gets request notices. A change applies at once.
func (a *App) requestNotificationSetting(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok || !a.discoverAvailable(w, r) {
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if r.Method == http.MethodPut {
		if !decodeStrictBody(w, r, &input) {
			return
		}
		if input.Enabled == nil {
			fail(w, 400, "INVALID_SETTING", "Say whether request notifications are on")
			return
		}
	}
	var enabled bool
	read := func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		if input.Enabled != nil {
			if _, err := tx.ExecContext(r.Context(), "UPDATE user_accounts SET request_notifications=? WHERE uuid=?", *input.Enabled, actor.UUID); err != nil {
				return err
			}
			if err := auditDetails(r.Context(), tx, actor.UUID, "account.request_notifications", map[string]any{"enabled": *input.Enabled}); err != nil {
				return err
			}
		}
		return tx.QueryRowContext(r.Context(), "SELECT request_notifications FROM user_accounts WHERE uuid=?", actor.UUID).Scan(&enabled)
	}
	var err error
	if input.Enabled != nil {
		err = a.store.write(r.Context(), read)
	} else {
		var tx *sql.Tx
		if tx, err = a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true}); err == nil {
			err = read(tx)
			tx.Rollback()
		}
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"enabled": enabled})
}
