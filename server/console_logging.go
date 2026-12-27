package main

import (
	"app/server/providers/provider"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
)

// Never log raw upstream errors: they may contain URLs or credentials.
func imageFailureDetails(err error) (string, int) {
	var status *provider.HTTPError
	switch {
	case errors.Is(err, provider.ErrUnsupportedType):
		return "UNSUPPORTED_IMAGE_TYPE", 0
	case errors.Is(err, provider.ErrUnreadableBody):
		return "INVALID_IMAGE_BODY", 0
	case errors.Is(err, provider.ErrRequestFailed):
		return "UPSTREAM_UNREACHABLE", 0
	case errors.As(err, &status):
		return "UPSTREAM_HTTP_ERROR", status.StatusCode
	default:
		return "IMAGE_FETCH_FAILED", 0
	}
}

// The level can change while MUM runs.
func newConsoleLogger(out io.Writer, level *slog.LevelVar) *slog.Logger {
	return slog.New(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level}))
}

func parseLogLevel(level string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	}
	return slog.LevelInfo, errors.New("log level must be debug, info, warn or error")
}

// Allowlisted codes only: errors can contain credential-bearing URLs, SQL,
// upstream response bodies or personal data. Never print their raw text here.
func consoleErrorCode(err error) string {
	var upstream *providerHTTPError
	// These are fixed adapter errors; never print arbitrary provider error text.
	if err != nil {
		switch err.Error() {
		case "Tofa library count mismatch":
			return "TOFA_LIBRARY_COUNT_MISMATCH"
		case "invalid Tofa media page":
			return "TOFA_INVALID_MEDIA_PAGE"
		case "incomplete Tofa catalogue page":
			return "TOFA_INCOMPLETE_CATALOGUE_PAGE"
		case "Tofa catalogue changed during synchronization":
			return "TOFA_CATALOGUE_CHANGED"
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT"
	case errors.Is(err, context.Canceled):
		return "CANCELLED"
	case errors.Is(err, ErrForbidden):
		return "AUTHORITY_REJECTED"
	case errors.Is(err, ErrConflict):
		return "REVISION_OR_AUTHORITY_CHANGED"
	case errors.Is(err, errActivitySnapshot):
		return "INVALID_ACTIVITY_SNAPSHOT"
	case errors.As(err, &upstream):
		if upstream.StatusCode == 401 || upstream.StatusCode == 403 {
			return "UPSTREAM_AUTH_REJECTED"
		}
		return "UPSTREAM_HTTP_ERROR"
	default:
		return "OPERATION_FAILED"
	}
}

func (a *App) logActivityMonitorInventory(ctx context.Context) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT q.server_id,s.service_type,q.enabled,
	(s.is_active=1 AND p.enabled=1 AND q.configured_server_revision=s.config_revision AND EXISTS(
	SELECT 1 FROM user_accounts u WHERE u.uuid=q.authorized_by AND u.kind='owner' AND u.is_active=1
	AND (u.access_expires_at IS NULL OR julianday(u.access_expires_at)>julianday('now')))),q.interval_seconds
	FROM activity_monitor_schedules q JOIN media_servers s ON s.id=q.server_id
	JOIN provider_settings p ON p.provider_id=s.service_type ORDER BY q.server_id LIMIT 1000`)
	if err != nil {
		a.logger.Warn("Monitoring inventory unavailable", "code", consoleErrorCode(err))
		return
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id int64
		var provider string
		var enabled, eligible bool
		var interval int
		if err := rows.Scan(&id, &provider, &enabled, &eligible, &interval); err != nil {
			a.logger.Warn("Monitoring inventory unavailable", "code", consoleErrorCode(err))
			return
		}
		state := "disabled"
		if enabled {
			state = "enabled"
			if !eligible {
				state = "paused_requires_review"
			}
		}
		a.logger.Info("Activity monitoring configuration", "server_id", id, "provider", provider, "state", state, "interval_seconds", interval)
		count++
	}
	if err := rows.Err(); err != nil {
		a.logger.Warn("Monitoring inventory unavailable", "code", consoleErrorCode(err))
		return
	}
	if count == 0 {
		a.logger.Info("No activity monitoring sources configured")
	}
	// This is guidance only; it never changes owner consent or enables polling.
	a.logger.Info("Manage monitoring in Streams > Streaming Settings > Activity monitoring")
}
