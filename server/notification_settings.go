package main

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
)

// Everyone chooses, topic by topic, what the bell in MUM lists and what their
// phones and computers show. Notices are always written; the choices apply
// when they are read or sent, so a changed choice works at once.

// notificationTopic is one line of the notification settings: the notices it
// covers, its usual setting and who has it.
type notificationTopic struct {
	ID    string
	Group string
	// Shared topics are the notices administrators and reviewers see together;
	// the others are written for one person.
	Shared bool
	Kinds  []string
	// Usual settings. An AlwaysInMUM topic can't be hidden from the bell.
	InMUM, OnDevices, AlwaysInMUM bool
	// Permission is needed to have the topic.
	Permission string
	// Feature is what must be on: "discover" or "subscriptions".
	Feature string
}

const (
	topicGroupYours  = "yours"
	topicGroupReview = "review"
	topicGroupAdmin  = "administration"
)

// notificationTopics in the order the settings show them. Notices of other
// kinds always reach the bell and never a device.
var notificationTopics = []notificationTopic{
	{ID: "request_approved", Group: topicGroupYours, Kinds: []string{noticeRequestApproved}, InMUM: true, Feature: "discover"},
	{ID: "request_declined", Group: topicGroupYours, Kinds: []string{noticeRequestDeclined}, InMUM: true, OnDevices: true, Feature: "discover"},
	{ID: "request_available", Group: topicGroupYours, Kinds: []string{noticeRequestAvailable}, InMUM: true, OnDevices: true, Feature: "discover"},
	{ID: "issue_updates", Group: topicGroupYours, Kinds: []string{noticeIssueUpdated}, InMUM: true, OnDevices: true, Feature: "discover"},
	{ID: "your_plan", Group: topicGroupYours, Kinds: []string{noticeSubscriptionEnding, noticeSubscriptionDue, noticeSubscriptionEnded}, InMUM: true, OnDevices: true, AlwaysInMUM: true, Feature: "subscriptions"},
	{ID: "sign_in_security", Group: topicGroupYours, Kinds: []string{noticeAuthenticatorOn, noticeAuthenticatorOff, noticeAuthenticatorRemoved, noticeRecoveryCodeUsed, noticeRecoveryCodesMade, noticeWrongCodes}, InMUM: true, OnDevices: true, AlwaysInMUM: true},
	{ID: "request_pending", Group: topicGroupReview, Shared: true, Kinds: []string{noticeRequestPending}, InMUM: true, OnDevices: true, Permission: "review_requests", Feature: "discover"},
	{ID: "request_failed", Group: topicGroupReview, Shared: true, Kinds: []string{noticeRequestFailed}, InMUM: true, OnDevices: true, Permission: "review_requests", Feature: "discover"},
	{ID: "issue_opened", Group: topicGroupReview, Shared: true, Kinds: []string{noticeIssueOpened}, InMUM: true, OnDevices: true, Permission: "review_issues", Feature: "discover"},
	{ID: "issue_reply", Group: topicGroupReview, Shared: true, Kinds: []string{noticeIssueReply}, InMUM: true, Permission: "review_issues", Feature: "discover"},
	{ID: "plans", Group: topicGroupAdmin, Shared: true, Kinds: []string{noticeSubscriptionStarted, noticeSubscriptionDue, noticeSubscriptionEnded}, InMUM: true, Permission: "administrator", Feature: "subscriptions"},
	{ID: "payment_problems", Group: topicGroupAdmin, Shared: true, Kinds: []string{noticePaidWrong, noticeEndingsHeld}, InMUM: true, OnDevices: true, AlwaysInMUM: true, Permission: "administrator", Feature: "subscriptions"},
	// Only the owner is told about expired accounts.
	{ID: "expired_accounts", Group: topicGroupAdmin, Kinds: []string{"ACCOUNT_EXPIRED", "SERVICE_EXPIRED"}, InMUM: true, Permission: "owner"},
	// So is the owner alone about backups, which only they can restore.
	{ID: "backups", Group: topicGroupAdmin, Kinds: []string{noticeBackupFailed}, InMUM: true, OnDevices: true, AlwaysInMUM: true, Permission: "owner"},
	{ID: "server_status", Group: topicGroupAdmin, Shared: true, Kinds: []string{noticeServerDown, noticeServerUp}, OnDevices: true, Permission: "administrator"},
	{ID: "invitation_used", Group: topicGroupAdmin, Shared: true, Kinds: []string{noticeInvitationUsed}, Permission: "administrator"},
}

// notificationTopicIDs lists every topic, for the API documentation.
func notificationTopicIDs() []string {
	ids := make([]string, len(notificationTopics))
	for i, t := range notificationTopics {
		ids[i] = t.ID
	}
	return ids
}

// notificationChoice is what someone wants for one topic.
type notificationChoice struct {
	ID        string `json:"id"`
	InMUM     bool   `json:"in_mum"`
	OnDevices bool   `json:"on_devices"`
}

func readNotificationChoices(ctx context.Context, tx *sql.Tx, user string) (map[string]notificationChoice, error) {
	choices := make(map[string]notificationChoice, len(notificationTopics))
	for _, t := range notificationTopics {
		choices[t.ID] = notificationChoice{t.ID, t.InMUM, t.OnDevices}
	}
	rows, err := tx.QueryContext(ctx, "SELECT topic,in_mum,on_devices FROM notification_choices WHERE user_uuid=?", user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c notificationChoice
		if err := rows.Scan(&c.ID, &c.InMUM, &c.OnDevices); err != nil {
			return nil, err
		}
		choices[c.ID] = c
	}
	return choices, rows.Err()
}

// hiddenNotices lists, as JSON for notificationScope, the kinds of notices the
// choices leave out of the bell, or off the person's devices.
func hiddenNotices(choices map[string]notificationChoice, devices bool) string {
	hidden := []string{}
	if devices {
		hidden = append(hidden, "administrators:SERVER_NOT_SYNCED", "recipient:ADMIN_ACCESS_STARTED")
	}
	for _, t := range notificationTopics {
		c := choices[t.ID]
		if devices && c.OnDevices || !devices && (c.InMUM || t.AlwaysInMUM) {
			continue
		}
		audience := "recipient:"
		if t.Shared {
			audience = "administrators:"
		}
		for _, kind := range t.Kinds {
			hidden = append(hidden, audience+kind)
		}
	}
	encoded, _ := json.Marshal(hidden)
	return string(encoded)
}

type notificationTopicView struct {
	notificationChoice
	Group       string `json:"group"`
	AlwaysInMUM bool   `json:"always_in_mum"`
}

type notificationSettingsView struct {
	Topics      []notificationTopicView  `json:"topics"`
	HideDetails bool                     `json:"hide_details"`
	Devices     []notificationDeviceView `json:"devices"`
	// DeviceKey is what a browser needs to turn notifications on for this MUM.
	DeviceKey string `json:"device_key"`
}

// notificationTopicsFor lists the topics an account has now.
func notificationTopicsFor(ctx context.Context, tx *sql.Tx, p Principal) ([]notificationTopic, error) {
	discover, err := readDiscoverSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	subscriptions, err := readSubscriptionSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	topics := []notificationTopic{}
	for _, t := range notificationTopics {
		switch {
		case t.Feature == "discover" && !discover.Enabled, t.Feature == "subscriptions" && !subscriptions.Enabled:
		case t.Permission == "owner" && p.Kind != "owner":
		case t.Permission != "" && t.Permission != "owner" && !p.can(t.Permission):
		default:
			topics = append(topics, t)
		}
	}
	return topics, nil
}

func readNotificationSettings(ctx context.Context, tx *sql.Tx, user, session string) (notificationSettingsView, error) {
	v := notificationSettingsView{Topics: []notificationTopicView{}}
	p, err := loadPrincipal(ctx, tx, user)
	if err != nil {
		return v, err
	}
	topics, err := notificationTopicsFor(ctx, tx, p)
	if err != nil {
		return v, err
	}
	choices, err := readNotificationChoices(ctx, tx, user)
	if err != nil {
		return v, err
	}
	for _, t := range topics {
		v.Topics = append(v.Topics, notificationTopicView{choices[t.ID], t.Group, t.AlwaysInMUM})
	}
	if err := tx.QueryRowContext(ctx, "SELECT hide_notification_details FROM user_accounts WHERE uuid=?", user).Scan(&v.HideDetails); err != nil {
		return v, err
	}
	v.Devices, err = readNotificationDevices(ctx, tx, user, session)
	return v, err
}

// notificationSettings serves GET and PUT /api/account/notification-settings.
// A change applies at once and only touches what it names.
func (a *App) notificationSettings(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Topics      []notificationChoice `json:"topics"`
		HideDetails *bool                `json:"hide_details"`
	}
	if r.Method == http.MethodPut {
		if !decodeStrictBody(w, r, &in) {
			return
		}
		if len(in.Topics) == 0 && in.HideDetails == nil || len(in.Topics) > len(notificationTopics) {
			fail(w, 400, "INVALID_SETTING", "Say which notifications to change")
			return
		}
	}
	key, err := a.deviceMessageKey(r.Context())
	if err != nil {
		domainError(w, err)
		return
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		domainError(w, err)
		return
	}
	var view notificationSettingsView
	unknown := false
	work := func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		session, err := currentSessionID(r.Context(), tx, bearer(r))
		if err != nil {
			return err
		}
		if r.Method == http.MethodPut {
			if unknown, err = saveNotificationChoices(r.Context(), tx, actor.UUID, in.Topics, in.HideDetails); err != nil || unknown {
				return err
			}
		}
		view, err = readNotificationSettings(r.Context(), tx, actor.UUID, session)
		return err
	}
	if r.Method == http.MethodPut {
		err = a.store.write(r.Context(), work)
	} else {
		var tx *sql.Tx
		if tx, err = a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true}); err == nil {
			err = work(tx)
			tx.Rollback()
		}
	}
	if err != nil {
		domainError(w, err)
		return
	}
	if unknown {
		fail(w, 400, "INVALID_SETTING", "You don't have one of these notifications, or it can't be turned off in MUM")
		return
	}
	view.DeviceKey = base64.RawURLEncoding.EncodeToString(public)
	respond(w, 200, view)
}

// saveNotificationChoices changes the named topics. It changes nothing and
// says so when one isn't the account's, is named twice or can't be hidden.
func saveNotificationChoices(ctx context.Context, tx *sql.Tx, user string, choices []notificationChoice, hideDetails *bool) (unknown bool, err error) {
	p, err := loadPrincipal(ctx, tx, user)
	if err != nil {
		return false, err
	}
	topics, err := notificationTopicsFor(ctx, tx, p)
	if err != nil {
		return false, err
	}
	seen := map[string]bool{}
	for _, c := range choices {
		at := slices.IndexFunc(topics, func(t notificationTopic) bool { return t.ID == c.ID })
		if at < 0 || seen[c.ID] || topics[at].AlwaysInMUM && !c.InMUM {
			return true, nil
		}
		seen[c.ID] = true
	}
	for _, c := range choices {
		if _, err := tx.ExecContext(ctx, `INSERT INTO notification_choices(user_uuid,topic,in_mum,on_devices) VALUES(?,?,?,?)
		 ON CONFLICT(user_uuid,topic) DO UPDATE SET in_mum=excluded.in_mum,on_devices=excluded.on_devices`, user, c.ID, c.InMUM, c.OnDevices); err != nil {
			return false, err
		}
	}
	details := map[string]any{"topics": choices}
	if hideDetails != nil {
		if _, err := tx.ExecContext(ctx, "UPDATE user_accounts SET hide_notification_details=? WHERE uuid=?", *hideDetails, user); err != nil {
			return false, err
		}
		details["hide_details"] = *hideDetails
	}
	return false, auditDetails(ctx, tx, user, "account.notification_settings", details)
}
