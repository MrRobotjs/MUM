package main

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// Request notices are written in the same transaction as the change they
// report. Administrators get one shared notice when a request is made and when
// it fails; the person who asked and everyone following it get their
// own notice when it is approved, declined or available.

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
	 SELECT ?,'recipient',u.uuid,? FROM user_accounts u WHERE u.deleted_at IS NULL AND u.uuid IN (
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
type notificationViewer struct {
	UUID       string
	Admin      bool
	Reviewer   bool // reviews requests
	Moderator  bool // manages issues
	ViewIssues bool
	Reveal     bool
	Hidden     string // kinds of notices they chose not to have here
}

// notificationScope limits notices to the viewer's, dismissed or not; use it
// with viewer.args(). It leaves out notices past the 30 days, except that
// plan endings are waiting, which lasts until someone checks them.
const notificationScope = ` FROM admin_notifications n LEFT JOIN admin_notification_receipts r ON r.notification_id=n.id AND r.user_uuid=?
 WHERE (n.audience='administrators' AND (? OR ? AND n.request_id IS NOT NULL OR ? AND n.issue_id IS NOT NULL) OR n.recipient_uuid=?) AND (? OR n.request_id IS NOT NULL OR n.issue_id IS NOT NULL OR n.member_id IS NOT NULL OR n.notification_type IN (` + authenticatorNoticesSQL + `))
 AND n.audience||':'||n.notification_type NOT IN (SELECT value FROM json_each(?))
 AND (n.occurred_at>=` + notificationCutoffSQL + ` OR n.notification_type='SUBSCRIPTION_ENDINGS_HELD' AND n.resolved=0)
 AND (n.issue_id IS NULL OR n.audience='administrators' OR EXISTS (
  SELECT 1 FROM media_issues i WHERE i.id=n.issue_id AND (i.reported_by=n.recipient_uuid OR (i.visibility='public' AND ? AND EXISTS (
   SELECT 1 FROM issue_subscriptions f WHERE f.issue_id=i.id AND f.user_uuid=n.recipient_uuid
  )))
 ))`

// notificationFrom also leaves out what the viewer dismissed.
const notificationFrom = notificationScope + ` AND coalesce(r.dismissed,0)=0`

func (v notificationViewer) args(extra ...any) []any {
	return append([]any{v.UUID, v.Admin, v.Reviewer, v.Moderator, v.UUID, v.Admin, v.Hidden, v.ViewIssues}, extra...)
}

// loadNotificationViewer checks the session and reads what the account may see.
func loadNotificationViewer(ctx context.Context, tx *sql.Tx, actor, access string) (notificationViewer, error) {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return notificationViewer{UUID: actor}, err
	}
	return readNotificationViewer(ctx, tx, actor, false)
}

// readNotificationViewer reads what the account may see, and what it wants in
// MUM or, for devices, on its phones and computers.
func readNotificationViewer(ctx context.Context, tx *sql.Tx, actor string, devices bool) (notificationViewer, error) {
	v := notificationViewer{UUID: actor}
	held, err := heldPermissions(ctx, tx, actor)
	if err != nil {
		return v, err
	}
	v.Admin, v.Reviewer, v.Moderator = slices.Contains(held, "administrator"), slices.Contains(held, "review_requests"), slices.Contains(held, "review_issues")
	v.Reveal = slices.Contains(held, "reveal_anonymous_reporters")
	v.ViewIssues = slices.Contains(held, "view_issues")
	choices, err := readNotificationChoices(ctx, tx, actor)
	if err != nil {
		return v, err
	}
	v.Hidden = hiddenNotices(choices, devices)
	return v, nil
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
