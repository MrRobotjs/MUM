package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

type issueServer struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ServiceType string `json:"service_type"`
}

// issueServers lists the servers an issue can name: every active server for
// Review Issues holders, otherwise the active servers the person has an account on.
func issueServers(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, actor string, moderator bool) ([]issueServer, error) {
	query, args := "SELECT id,server_nickname,service_type FROM media_servers WHERE is_active=1 ORDER BY server_nickname,id", []any{}
	if !moderator {
		query = `SELECT DISTINCT s.id,s.server_nickname,s.service_type FROM service_links l JOIN service_accounts a ON a.uuid=l.service_uuid JOIN media_servers s ON s.id=a.server_id
		 WHERE l.user_uuid=? AND l.link_kind='owner' AND a.removed_at IS NULL AND s.is_active=1 ORDER BY s.server_nickname,s.id`
		args = append(args, actor)
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []issueServer{}
	for rows.Next() {
		var s issueServer
		if err := rows.Scan(&s.ID, &s.Name, &s.ServiceType); err != nil {
			return nil, err
		}
		servers = append(servers, s)
	}
	return servers, rows.Err()
}

// listIssueServers serves GET /api/issues/servers for the report form.
func (a *App) listIssueServers(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var servers []issueServer
	err := a.readOnly(r.Context(), func(tx *sql.Tx) error {
		viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		servers, err = issueServers(r.Context(), tx, actor.UUID, viewer.Moderator)
		return err
	})
	if err != nil {
		issueError(w, err)
		return
	}
	respond(w, 200, map[string]any{"servers": servers})
}

func issueRateLimited(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	fail(w, 429, "ISSUE_RATE_LIMITED", "Too many reports and replies this hour; try again later")
}

// createIssue serves POST /api/issues.
func (a *App) createIssue(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in issueInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !in.normalize() {
		fail(w, 400, "INVALID_ISSUE", "Give a subject of up to 120 characters, choose a kind of problem and describe it in up to 2,000 characters; an episode needs its season and a track its disc")
		return
	}
	if err := requirePermission(r.Context(), a.store.reader, actor.UUID, "report_issues"); err != nil {
		if errors.Is(err, ErrForbidden) {
			fail(w, 403, "ISSUE_NOT_ALLOWED", "You can't report issues")
		} else {
			domainError(w, err)
		}
		return
	}
	if !a.issueLimits.allow(actor.UUID, time.Now()) {
		issueRateLimited(w)
		return
	}
	var reported requestTitle
	if in.MediaType != "" {
		var ok bool
		reported, ok = a.resolveIssueTitle(w, r, actor, in.titleRef, in.TVDBID)
		if !ok {
			return
		}
	}
	message := strings.TrimSpace(in.Message)
	var id int64
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		viewer, err := issueViewerFor(r.Context(), tx, actor.UUID, bearer(r))
		if err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, actor.UUID, "report_issues"); err != nil {
			return err
		}
		if in.ServerID != nil {
			servers, err := issueServers(r.Context(), tx, actor.UUID, viewer.Moderator)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(servers, func(s issueServer) bool { return s.ID == *in.ServerID }) {
				return errIssueServer
			}
		}
		now := utcTimestamp(time.Now())
		var title any
		if in.MediaType != "" {
			if title, err = saveRequestTitle(r.Context(), tx, reported, now); err != nil {
				return err
			}
		}
		if err := tx.QueryRowContext(r.Context(), "UPDATE issue_number_sequence SET last_number=max(last_number,(SELECT coalesce(max(id),0) FROM media_issues))+1 WHERE id=1 RETURNING last_number").Scan(&id); err != nil {
			return err
		}
		if err := tx.QueryRowContext(r.Context(), `INSERT INTO media_issues(id,subject,title_id,server_id,reported_by,kind,visibility,anonymous,season_number,episode_number,disc_number,track_number,created_at,updated_at)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?) RETURNING id`, id, in.Subject, title, in.ServerID, actor.UUID, in.Kind, in.Visibility, in.Anonymous, in.Season, in.Episode, in.Disc, in.Track, now, now).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "INSERT INTO media_issue_posts(issue_id,author_uuid,kind,body,created_at) VALUES(?,?,'message',?,?)", id, actor.UUID, message, now); err != nil {
			return err
		}
		if err := notifyIssueModerators(r.Context(), tx, id, noticeIssueOpened, now); err != nil {
			return err
		}
		if err := queueIssueChannelNotice(r.Context(), tx, id); err != nil {
			return err
		}
		audit := map[string]any{"issue_id": id, "kind": in.Kind, "visibility": in.Visibility, "anonymous": in.Anonymous,
			"server_id": in.ServerID, "season": in.Season, "episode": in.Episode, "disc": in.Disc, "track": in.Track}
		if in.MediaType != "" {
			reported.describe(audit)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "issue.create", audit)
	})
	if err != nil {
		if errors.Is(err, ErrForbidden) {
			fail(w, 403, "ISSUE_NOT_ALLOWED", "You can't report issues")
			return
		}
		issueError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}
