package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// auditEventMessages maps recorded actions to fixed text. Audit details can
// carry reasons, usernames and other private values, so they are never exposed.
var auditEventMessages = map[string]string{
	"server.save": "A media server was saved", "server.delete": "A media server was deleted", "server.sign_in.allow": "Sign-in with a media server was allowed", "server.play_history_import": "Importing a server's play history was started", "server.tautulli_import": "Importing play history from Tautulli was started", "request.seerr_import": "An import from Seerr was started", "server.sync": "A media server was synchronized",
	"invitation.create": "An invitation was created", "invitation.update": "An invitation was updated", "invitation.reserve": "An invitation was redeemed",
	"settings.discord.save": "Discord settings were updated", "settings.discord_bot.save": "The Discord bot's settings were updated", "settings.general.save": "General settings were updated", "settings.sign_in.save": "Sign-in settings were updated", "settings.sessions.save": "How long sign-ins last was changed", "settings.network.save": "Network settings were updated", "settings.log_level.save": "The log level was changed", "settings.backups.save": "The backup settings were changed", "backup.make": "A backup was started", "backup.download": "The owner downloaded a backup", "backup.delete": "The owner deleted a backup", "backup.restore": "The owner chose a backup to restore", "backup.restore.cancel": "The owner cancelled a restore", "backup.restored": "A backup was restored", "settings.home_message.save": "The Home page message was saved", "settings.profiles.save": "The profiles setting was changed", "account.profile.save": "Someone changed their profile settings", "settings.home_message.remove": "The Home page message was removed", "service.expiry.change": "A service account expiry changed",
	"service.remote_access.disable": "Remote access was disabled", "service.remote_access.enable": "Remote access was re-enabled",
	"service.remote_access.delete": "A remote account was deleted", "account.expiry.reconcile": "A local account expired",
	"account.authenticator.on": "Someone turned on their authenticator app", "account.authenticator.off": "Someone turned off their authenticator app", "account.authenticator.remove": "The owner turned off someone's authenticator app", "account.recovery_codes.new": "Someone made new recovery codes", "account.sign_in.approve": "Someone approved a sign-in on their phone", "account.sign_in.stop": "Someone stopped a sign-in on their phone",
	"service.expiry.reconcile": "A service account expired",
}

func auditEventMessage(action string) string {
	if message, ok := auditEventMessages[action]; ok {
		return message
	}
	switch {
	case strings.HasPrefix(action, "provisioning."):
		return "A provisioning job changed"
	case strings.HasPrefix(action, "activity."):
		return "Activity monitoring recorded an update"
	}
	return "An administrative action was recorded"
}

// recentAuditEvents lists the newest audit events as action, time and a fixed
// message only, for the dashboard's recent-activity card.
func (a *App) recentAuditEvents(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "view_logs")
	if !ok {
		return
	}
	limit := 5
	for key, values := range r.URL.Query() {
		value, err := strconv.Atoi(values[0])
		if key != "limit" || len(values) != 1 || err != nil || value < 1 || value > 50 {
			fail(w, 400, "INVALID_AUDIT_QUERY", "Use only limit=1–50")
			return
		}
		limit = value
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err = sessionPermission(r.Context(), tx, p.UUID, bearer(r), "view_logs"); err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), "SELECT id,occurred_at,action FROM audit_events ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		domainError(w, err)
		return
	}
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var occurred, action string
		if err = rows.Scan(&id, &occurred, &action); err != nil {
			break
		}
		items = append(items, map[string]any{"id": id, "timestamp": occurred, "event_type": action, "message": auditEventMessage(action)})
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, items)
}
