package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type adminNotification struct {
	ID        int64  `json:"id"`
	Timestamp string `json:"timestamp"`
	Kind      string `json:"notification_type"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	Read      bool   `json:"read"`
	Resolved  bool   `json:"resolved"`
	// Link is the page a notice opens, for request notices.
	Link *string `json:"link,omitempty"`
}
type notificationSnapshot struct {
	Actor   string `json:"actor_uuid"`
	Content int64  `json:"content_revision"`
	Inbox   int64  `json:"inbox_revision"`
}
type notificationChange struct {
	Actor     string  `json:"expected_actor_uuid"`
	Content   int64   `json:"content_revision"`
	Inbox     int64   `json:"inbox_revision"`
	Operation string  `json:"operation"`
	IDs       []int64 `json:"notification_ids"`
}
type notificationChangeResult struct {
	notificationSnapshot
	Operation string  `json:"operation"`
	IDs       []int64 `json:"notification_ids"`
}

func notificationRevisions(ctx context.Context, tx *sql.Tx, actor string) (notificationSnapshot, error) {
	s := notificationSnapshot{Actor: actor}
	err := tx.QueryRowContext(ctx, `SELECT revision,coalesce((SELECT revision FROM admin_notification_inboxes WHERE user_uuid=?),1) FROM admin_notification_content WHERE singleton=1`, actor).Scan(&s.Content, &s.Inbox)
	return s, err
}

// notificationAuthority rechecks the session and administrator access.
func notificationAuthority(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	return requirePermission(ctx, tx, actor, "administrator")
}
func (a *App) notificationList(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	after := int64(9007199254740992)
	for key, values := range r.URL.Query() {
		if key != "after" || len(values) != 1 {
			fail(w, 400, "INVALID_NOTIFICATION_QUERY", "Use only an optional positive notification cursor")
			return
		}
		var err error
		after, err = strconv.ParseInt(values[0], 10, 64)
		if err != nil || after < 1 || after > 9007199254740991 || strconv.FormatInt(after, 10) != values[0] {
			fail(w, 400, "INVALID_NOTIFICATION_QUERY", "Use a canonical positive notification cursor")
			return
		}
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	viewer, err := loadNotificationViewer(r.Context(), tx, actor.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	snapshot, err := notificationRevisions(r.Context(), tx, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	var total, unread int
	err = tx.QueryRowContext(r.Context(), `SELECT count(*),coalesce(sum(CASE WHEN n.resolved=0 AND coalesce(r.is_read,0)=0 THEN 1 ELSE 0 END),0)`+notificationFrom, viewer.args()...).Scan(&total, &unread)
	if err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT n.id,n.occurred_at,n.notification_type,n.resolved,(n.resolved=1 OR coalesce(r.is_read,0)=1),coalesce((SELECT local_username FROM user_accounts WHERE uuid=n.subject_uuid),(SELECT external_username FROM service_accounts WHERE uuid=n.subject_uuid),'Account'),
 coalesce((SELECT group_concat(r.name,', ') FROM admin_privileges g JOIN admin_roles r ON r.id=g.role_id JOIN admin_role_permissions rp ON rp.role_id=r.id AND rp.permission_id='admin' WHERE g.user_uuid=n.subject_uuid),''),
 n.notification_type LIKE 'REQUEST_%',coalesce(t.media_type,''),coalesce(t.tmdb_id,0),coalesce(t.album_id,''),coalesce(t.artist,''),coalesce(t.title,''),t.year,CASE WHEN iss.anonymous AND NOT ? THEN ? ELSE coalesce(`+humanNameSQL("asker")+`,'Someone') END,coalesce(q.decline_reason,''),
 coalesce(n.issue_id,0),coalesce(iss.kind,''),CASE WHEN iss.state='open' THEN 'open' WHEN iss.closure_reason='done' THEN 'fixed' WHEN iss.closure_reason='not_planned' THEN 'not_planned' WHEN iss.closure_reason='duplicate' THEN 'duplicate' ELSE '' END,coalesce(iss.subject,''),iss.duplicate_of,coalesce(iss.reported_by=n.recipient_uuid,0),coalesce(iss.progress,''),coalesce((SELECT kind FROM media_issue_posts WHERE issue_id=iss.id AND (n.notification_type<>'ISSUE_OPENED' OR created_at=n.occurred_at) ORDER BY id DESC LIMIT 1),''),
 coalesce((SELECT CASE WHEN iss.anonymous AND p.author_uuid=iss.reported_by AND NOT ? THEN ? ELSE `+humanNameSQL("pu")+` END FROM media_issue_posts p JOIN user_accounts pu ON pu.uuid=p.author_uuid WHERE p.issue_id=iss.id AND p.kind='message'
  AND (p.author_uuid=iss.reported_by OR EXISTS(SELECT 1 FROM issue_subscriptions f WHERE f.issue_id=iss.id AND f.user_uuid=p.author_uuid)) ORDER BY p.id DESC LIMIT 1),''),
 coalesce(pl.name,sc.plan_name,''),CASE WHEN n.audience='administrators' THEN coalesce(`+humanNameSQL("mu")+`,(SELECT j.requested_username FROM provisioning_jobs j WHERE j.id=sc.job_id),'Someone') ELSE '' END,coalesce(pm.grace_ends_at,''),EXISTS(SELECT 1 FROM plan_access x WHERE x.member_id=pm.id AND x.state='attention'),coalesce(pm.trial,0),coalesce(pm.by_stripe,0),
 coalesce((SELECT p.name FROM plan_members next JOIN plans p ON p.id=next.plan_id WHERE next.user_uuid=pm.user_uuid AND next.id>pm.id AND next.started_at=pm.ended_at),''),
 sc.job_id IS NOT NULL AND sc.state='done',coalesce((SELECT j.status='failed' FROM provisioning_jobs j WHERE j.id=sc.job_id),0)`+
		strings.Replace(notificationFrom, " WHERE ", ` LEFT JOIN media_requests q ON q.id=n.request_id LEFT JOIN media_issues iss ON iss.id=n.issue_id
 LEFT JOIN request_titles t ON t.id=coalesce(q.title_id,iss.title_id) LEFT JOIN user_accounts asker ON asker.uuid=coalesce(q.requested_by,iss.reported_by)
 LEFT JOIN plan_members pm ON pm.id=n.member_id LEFT JOIN plans pl ON pl.id=pm.plan_id LEFT JOIN stripe_checkouts sc ON sc.id=n.checkout_id LEFT JOIN user_accounts mu ON mu.uuid=coalesce(pm.user_uuid,sc.user_uuid) WHERE `, 1)+
		` AND n.id<? ORDER BY n.id DESC LIMIT 101`, append([]any{viewer.Reveal, anonymousName, viewer.Reveal, anonymousName}, viewer.args(after)...)...)
	if err != nil {
		domainError(w, err)
		return
	}
	items := []adminNotification{}
	for rows.Next() {
		var item adminNotification
		var subject, roles string
		var request bool
		var mediaType, albumID, artist, title, asker, reason string
		var tmdb, issue int64
		var year *int64
		var problem, issueStatus, issueSubject, replier, issueProgress, issueLastKind string
		var duplicateOf *int64
		var yours bool
		var subscription subscriptionNotice
		if err = rows.Scan(&item.ID, &item.Timestamp, &item.Kind, &item.Resolved, &item.Read, &subject, &roles, &request, &mediaType, &tmdb, &albumID, &artist, &title, &year, &asker, &reason,
			&issue, &problem, &issueStatus, &issueSubject, &duplicateOf, &yours, &issueProgress, &issueLastKind, &replier,
			&subscription.Plan, &subscription.Who, &subscription.AccessEnds, &subscription.Left, &subscription.Trial, &subscription.ByStripe, &subscription.Next, &subscription.SignUp, &subscription.Review); err != nil {
			break
		}
		if issue != 0 {
			notice := issueNotice{Kind: item.Kind, Issue: issue, Title: title, Artist: artist, Year: year, Subject: issueSubject, Who: asker, Problem: problem, Status: issueStatus, Progress: issueProgress, LastKind: issueLastKind, DuplicateOf: duplicateOf, Yours: yours}
			if item.Kind == noticeIssueReply && replier != "" {
				notice.Who = replier
			}
			item.Title, item.Message = notice.text()
			link := "/issues/" + strconv.FormatInt(issue, 10)
			item.Link = &link
			items = append(items, item)
			continue
		}
		if request {
			item.Title, item.Message = requestNotice{Kind: item.Kind, MediaType: mediaType, Title: title, Artist: artist, Year: year, Who: asker, Reason: reason}.text()
			link := "/requests"
			if item.Kind != noticeRequestPending && item.Kind != noticeRequestFailed {
				link = "/discover/" + mediaType + "/" + strconv.FormatInt(tmdb, 10)
				if mediaType == "album" {
					link = "/discover/music/" + albumID
				}
			}
			item.Link = &link
			items = append(items, item)
			continue
		}
		if strings.HasPrefix(item.Kind, "SUBSCRIPTION_") {
			subscription.Kind, subscription.Resolved = item.Kind, item.Resolved
			item.Title, item.Message = subscription.text()
			link := "/account?tab=subscription"
			if subscription.Who != "" || item.Kind == noticeEndingsHeld {
				link = "/admin/subscriptions"
			}
			if subscription.SignUp {
				link = "/admin/invites"
			}
			item.Link = &link
			items = append(items, item)
			continue
		}
		item.Title = "Server synchronization"
		item.Message = "A server was added. Complete an initial users or libraries synchronization."
		if item.Resolved {
			item.Message = "A server completed an initial synchronization operation."
		}
		if item.Kind == "ADMIN_ACCESS_STARTED" {
			item.Title = "Administrator access started"
			item.Message = fmt.Sprintf("%q has a MUM password and an administrator role, so their administrator access now works: %s.", subject, roles)
			if roles == "" {
				item.Message = fmt.Sprintf("%q gained administrator access, but no longer holds an administrator role.", subject)
			}
		}
		if item.Kind == "ACCOUNT_EXPIRED" {
			item.Title = "Local account expiry"
			item.Message = fmt.Sprintf("Local MUM access expired for %q. Prior MUM sessions were revoked. Remote service access was not changed.", subject)
			if item.Resolved {
				item.Message = fmt.Sprintf("The expiry setting for %q changed. Previous MUM sessions remain revoked; remote service access was not changed.", subject)
			}
		}
		if item.Kind == "SERVICE_EXPIRED" {
			item.Title = "Service account expiry"
			item.Message = fmt.Sprintf("Local MUM visibility expired for service account %q. Remote service access was not changed.", subject)
			if item.Resolved {
				item.Message = fmt.Sprintf("The local expiry setting for service account %q changed. Remote service access was not changed.", subject)
			}
		}
		items = append(items, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	var next *int64
	if len(items) > 100 {
		items = items[:100]
		last := items[99].ID
		next = &last
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, struct {
		notificationSnapshot
		Notifications []adminNotification `json:"notifications"`
		Total         int                 `json:"total"`
		Unread        int                 `json:"unread_count"`
		Next          *int64              `json:"next_after"`
	}{snapshot, items, total, unread, next})
}
func validNotificationChange(p notificationChange) bool {
	if !validAdminMemberCursor(p.Actor) || p.Content < 1 || p.Inbox < 1 {
		return false
	}
	if p.Operation != "read" && p.Operation != "read_all" && p.Operation != "dismiss" {
		return false
	}
	if p.Operation == "read_all" {
		return len(p.IDs) == 0
	}
	if len(p.IDs) < 1 || len(p.IDs) > 100 {
		return false
	}
	seen := map[int64]bool{}
	for _, id := range p.IDs {
		if id < 1 || id > 9007199254740991 || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func commitNotificationChange(ctx context.Context, tx *sql.Tx, p notificationChange, access string) (notificationChangeResult, error) {
	result := notificationChangeResult{Operation: p.Operation, IDs: []int64{}}
	if !validNotificationChange(p) {
		return result, ErrConflict
	}
	viewer, err := loadNotificationViewer(ctx, tx, p.Actor, access)
	if err != nil {
		return result, err
	}
	before, err := notificationRevisions(ctx, tx, p.Actor)
	if err != nil {
		return result, err
	}
	if before.Content != p.Content || before.Inbox != p.Inbox {
		return result, ErrConflict
	}
	ids := append([]int64{}, p.IDs...)
	if p.Operation == "read_all" {
		rows, err := tx.QueryContext(ctx, `SELECT n.id`+notificationFrom+` AND n.resolved=0 AND coalesce(r.is_read,0)=0 ORDER BY n.id LIMIT 10001`, viewer.args()...)
		if err != nil {
			return result, err
		}
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				break
			}
			ids = append(ids, id)
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return result, err
		}
	}
	if len(ids) == 0 || len(ids) > 10000 {
		return result, ErrConflict
	}
	for _, id := range ids {
		var read bool
		if err := tx.QueryRowContext(ctx, `SELECT (n.resolved=1 OR coalesce(r.is_read,0)=1)`+notificationFrom+` AND n.id=?`, viewer.args(id)...).Scan(&read); err != nil {
			// Someone who isn't an administrator is refused rather than told
			// whether another notice exists.
			if errors.Is(err, sql.ErrNoRows) && !viewer.Admin {
				return result, ErrForbidden
			}
			return result, err
		}
		if p.Operation != "dismiss" && read {
			return result, ErrConflict
		}
	}
	for _, id := range ids {
		if p.Operation == "dismiss" {
			_, err = tx.ExecContext(ctx, `INSERT INTO admin_notification_receipts(user_uuid,notification_id,dismissed) VALUES(?,?,1) ON CONFLICT(user_uuid,notification_id) DO UPDATE SET dismissed=1`, p.Actor, id)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO admin_notification_receipts(user_uuid,notification_id,is_read) VALUES(?,?,1) ON CONFLICT(user_uuid,notification_id) DO UPDATE SET is_read=1`, p.Actor, id)
		}
		if err != nil {
			return result, err
		}
	}
	result.notificationSnapshot, err = notificationRevisions(ctx, tx, p.Actor)
	if err != nil {
		return result, err
	}
	result.IDs = ids
	details, err := json.Marshal(struct {
		Before notificationSnapshot `json:"before"`
		After  notificationSnapshot `json:"after"`
		IDs    []int64              `json:"notification_ids"`
	}{before, result.notificationSnapshot, ids})
	if err != nil {
		return result, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,?,?,?)`, p.Actor, "notifications."+p.Operation, string(details), utcTimestamp(time.Now()))
	return result, err
}
func (a *App) notificationState(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var p notificationChange
	if !decodeStrictBody(w, r, &p) {
		return
	}
	if p.Actor != actor.UUID {
		domainError(w, ErrForbidden)
		return
	}
	valid := len(r.URL.Query()) == 0 && validNotificationChange(p)
	if !valid {
		fail(w, 400, "INVALID_NOTIFICATION_CHANGE", "Use current revisions and distinct notification IDs for a supported action")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var result notificationChangeResult
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		var err error
		result, err = commitNotificationChange(ctx, tx, p, bearer(r))
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, result)
}
