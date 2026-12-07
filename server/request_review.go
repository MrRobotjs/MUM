package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// requestPerson names an account on the admin Requests page.
type requestPerson struct {
	UUID      string  `json:"uuid"`
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatar_url"`
}

// reviewRequestView is a request as administrators see it: who asked and who
// decided, which members never see.
type reviewRequestView struct {
	mediaRequestView
	RequestedBy requestPerson  `json:"requested_by"`
	DecidedBy   *requestPerson `json:"decided_by"`
	DecidedAt   *string        `json:"decided_at"`
}

var reviewStatuses = map[string]string{
	"pending": "r.status='pending'", "approved": "r.status='approved'", "declined": "r.status='declined'",
	"processing": "r.status='processing'", "failed": "r.status='failed'", "completed": "r.status='completed'", "all": "1=1",
}

// requestReviewAuthority rechecks, inside a transaction, that the session is
// current and its account is still an administrator.
func requestReviewAuthority(ctx context.Context, tx *sql.Tx, actor, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	p, err := loadPrincipal(ctx, tx, actor)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !p.Admin {
		return ErrForbidden
	}
	return err
}

// reviewRequests serves GET /api/admin-requests?status=&before= to
// administrators, newest first, 25 a page.
func (a *App) reviewRequests(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	session, err := a.sessionID(r)
	if err != nil {
		fail(w, 401, "UNAUTHENTICATED", "Sign in required")
		return
	}
	query := r.URL.Query()
	status := query.Get("status")
	if status == "" {
		status = "pending"
	}
	filter, known := reviewStatuses[status]
	if !known {
		fail(w, 400, "INVALID_STATUS", "Unknown request status")
		return
	}
	before := int64(1 << 62)
	if raw := query.Get("before"); raw != "" {
		if before, err = strconv.ParseInt(raw, 10, 64); err != nil || before < 1 {
			fail(w, 400, "INVALID_CURSOR", "Invalid page")
			return
		}
	}
	const page = 25
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	views, err := a.readRequests(r.Context(), tx, actor.UUID, session, page+1, "r.id<? AND "+filter, before)
	if err != nil {
		domainError(w, err)
		return
	}
	var next any
	if len(views) > page {
		views = views[:page]
		next = views[page-1].ID
	}
	out := make([]reviewRequestView, len(views))
	avatars := map[string]*string{}
	now := time.Now()
	person := func(uuid, name string) (requestPerson, error) {
		if _, seen := avatars[uuid]; !seen {
			link, err := a.activityUserAvatar(r.Context(), tx, uuid, session, now)
			if err != nil {
				return requestPerson{}, err
			}
			avatars[uuid] = nil
			if link != "" {
				avatars[uuid] = &link
			}
		}
		return requestPerson{UUID: uuid, Name: name, AvatarURL: avatars[uuid]}, nil
	}
	for i, v := range views {
		out[i].mediaRequestView = v
		var requester, requesterName string
		var decider, deciderName, decidedAt sql.NullString
		err := tx.QueryRowContext(r.Context(), `SELECT r.requested_by,coalesce(`+humanNameSQL("u")+`,''),r.decided_by,`+humanNameSQL("d")+`,r.decided_at
		 FROM media_requests r JOIN user_accounts u ON u.uuid=r.requested_by LEFT JOIN user_accounts d ON d.uuid=r.decided_by WHERE r.id=?`, v.ID).
			Scan(&requester, &requesterName, &decider, &deciderName, &decidedAt)
		if err != nil {
			domainError(w, err)
			return
		}
		if out[i].RequestedBy, err = person(requester, requesterName); err != nil {
			domainError(w, err)
			return
		}
		if decider.Valid {
			p, err := person(decider.String, deciderName.String)
			if err != nil {
				domainError(w, err)
				return
			}
			out[i].DecidedBy = &p
		}
		if decidedAt.Valid {
			out[i].DecidedAt = &decidedAt.String
		}
	}
	respond(w, 200, map[string]any{"requests": out, "next_before": next})
}

// requestReviewSummary serves GET /api/admin-requests/summary: the pending
// count for the sidebar.
func (a *App) requestReviewSummary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.principal(w, r, true); !ok {
		return
	}
	var pending int
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT count(*) FROM media_requests WHERE status='pending'").Scan(&pending); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"pending": pending})
}

// decideRequest serves POST /api/admin-requests/{request}/approve and
// /decline. Only a pending request at the revision the administrator saw
// can be decided; a decline may carry a reason shown to the requester.
func (a *App) decideRequest(decision string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := a.principal(w, r, true)
		if !ok {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("request"), 10, 64)
		if err != nil || id < 1 {
			fail(w, 404, "NOT_FOUND", "No such request")
			return
		}
		var input struct {
			Revision int64   `json:"revision"`
			Reason   *string `json:"reason"`
		}
		if !decodeStrictBody(w, r, &input) {
			return
		}
		var reason any
		if input.Reason != nil {
			text := strings.TrimSpace(*input.Reason)
			if decision != "declined" || len([]rune(text)) > 500 {
				fail(w, 400, "INVALID_DECISION", "Only a decline takes a reason, of at most 500 characters")
				return
			}
			if text != "" {
				reason = text
			}
		}
		if input.Revision < 1 {
			fail(w, 400, "INVALID_DECISION", "Give the request's revision")
			return
		}
		err = a.store.write(r.Context(), func(tx *sql.Tx) error {
			if err := requestReviewAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
				return err
			}
			var status string
			var revision int64
			if err := tx.QueryRowContext(r.Context(), "SELECT status,revision FROM media_requests WHERE id=?", id).Scan(&status, &revision); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if revision != input.Revision {
				return errRequestChanged
			}
			if status != "pending" {
				return ErrConflict
			}
			now := utcTimestamp(time.Now())
			if _, err := tx.ExecContext(r.Context(), `UPDATE media_requests SET status=?,decided_by=?,decided_at=?,decline_reason=?,revision=revision+1,updated_at=? WHERE id=?`,
				decision, actor.UUID, now, reason, now, id); err != nil {
				return err
			}
			details := map[string]any{"request_id": id}
			if reason != nil {
				details["reason"] = reason
			}
			return auditDetails(r.Context(), tx, actor.UUID, "request."+strings.TrimSuffix(decision, "d"), details)
		})
		switch {
		case errors.Is(err, ErrNotFound):
			fail(w, 404, "NOT_FOUND", "No such request")
		case errors.Is(err, errRequestChanged):
			fail(w, 409, "REQUEST_CHANGED", "This request changed since you opened it; reload and try again")
		case errors.Is(err, ErrConflict):
			fail(w, 409, "REQUEST_NOT_PENDING", "Only a pending request can be approved or declined")
		case err != nil:
			domainError(w, err)
		default:
			respond(w, 200, map[string]any{"id": id, "status": decision})
		}
	}
}

var errRequestChanged = errors.New("request changed")
