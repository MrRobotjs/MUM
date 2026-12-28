package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Request limits: how many movies, seasons and albums a person may request in a
// number of days. Settings → Discover holds the default; a person's own
// limits replace it, and so do those of the plan they are on when they have
// none of their own. Administrators have no limit. Requests that were
// declined don't count, and following someone else's request costs nothing.
// A request made for someone counts against that person's limit; only an
// administrator can let it past.

type requestLimits struct {
	MovieLimit  *int `json:"movie_limit"`
	MovieDays   int  `json:"movie_days"`
	SeasonLimit *int `json:"season_limit"`
	SeasonDays  int  `json:"season_days"`
	AlbumLimit  *int `json:"album_limit"`
	AlbumDays   int  `json:"album_days"`
}

func (l requestLimits) valid() bool {
	limit := func(n *int) bool { return n == nil || *n >= 1 && *n <= 1000 }
	days := func(n int) bool { return n >= 1 && n <= 365 }
	return limit(l.MovieLimit) && limit(l.SeasonLimit) && limit(l.AlbumLimit) && days(l.MovieDays) && days(l.SeasonDays) && days(l.AlbumDays)
}

const requestLimitColumns = "movie_limit,movie_days,season_limit,season_days,album_limit,album_days"

func scanRequestLimits(row *sql.Row, extra ...any) (requestLimits, error) {
	var l requestLimits
	err := row.Scan(append([]any{&l.MovieLimit, &l.MovieDays, &l.SeasonLimit, &l.SeasonDays, &l.AlbumLimit, &l.AlbumDays}, extra...)...)
	return l, err
}

func readDefaultLimits(ctx context.Context, q queryRower) (requestLimits, int64, error) {
	var revision int64
	l, err := scanRequestLimits(q.QueryRowContext(ctx, "SELECT "+requestLimitColumns+",revision FROM request_limit_defaults WHERE singleton=1"), &revision)
	return l, revision, err
}

// readUserLimits returns a person's own limits; custom is false when they
// have none and the default applies.
func readUserLimits(ctx context.Context, q queryRower, user string) (l requestLimits, revision int64, custom bool, err error) {
	l, err = scanRequestLimits(q.QueryRowContext(ctx, "SELECT "+requestLimitColumns+",revision FROM user_request_limits WHERE user_uuid=?", user), &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return requestLimits{}, 0, false, nil
	}
	return l, revision, err == nil, err
}

func effectiveLimits(ctx context.Context, q queryRower, user string) (requestLimits, error) {
	l, _, custom, err := readUserLimits(ctx, q, user)
	if err != nil || custom {
		return l, err
	}
	if _, l, on, err := readPlanLimits(ctx, q, user); err != nil || on {
		return l, err
	}
	l, _, err = readDefaultLimits(ctx, q)
	return l, err
}

// requestUse is how much of each kind a person requested.
type requestUse struct {
	Movies  int `json:"movies"`
	Seasons int `json:"seasons"`
	Albums  int `json:"albums"`
}

// requestUsage counts what a person requested within each limit's days that
// wasn't declined.
func requestUsage(ctx context.Context, q queryRower, user string, l requestLimits, now time.Time) (requestUse, error) {
	var used requestUse
	since := func(days int) string { return utcTimestamp(now.Add(-time.Duration(days) * 24 * time.Hour)) }
	err := q.QueryRowContext(ctx, `SELECT
	 (SELECT count(*) FROM media_requests WHERE requested_by=?1 AND media_type='movie' AND status<>'declined' AND created_at>?2),
	 (SELECT count(*) FROM media_request_seasons s JOIN media_requests r ON r.id=s.request_id WHERE r.requested_by=?1 AND r.media_type='tv' AND r.status<>'declined' AND r.created_at>?3),
	 (SELECT count(*) FROM media_requests WHERE requested_by=?1 AND media_type='album' AND status<>'declined' AND created_at>?4)`,
		user, since(l.MovieDays), since(l.SeasonDays), since(l.AlbumDays)).Scan(&used.Movies, &used.Seasons, &used.Albums)
	return used, err
}

// errRequestLimit says which allowance a request would go past.
type errRequestLimit struct{ message string }

func (e errRequestLimit) Error() string { return e.message }

// checkRequestLimit refuses a new request of count movies, seasons or albums that
// would take the person past their allowance.
func checkRequestLimit(ctx context.Context, q queryRower, user, kind string, count int, now time.Time) error {
	if count == 0 {
		return nil
	}
	l, err := effectiveLimits(ctx, q, user)
	if err != nil {
		return err
	}
	use, err := requestUsage(ctx, q, user, l, now)
	if err != nil {
		return err
	}
	limit, days, used, word := l.MovieLimit, l.MovieDays, use.Movies, "movie"
	switch kind {
	case "tv":
		limit, days, used, word = l.SeasonLimit, l.SeasonDays, use.Seasons, "season"
	case "album":
		limit, days, used, word = l.AlbumLimit, l.AlbumDays, use.Albums, "album"
	}
	if limit == nil {
		return nil
	}
	if used+count <= *limit {
		return nil
	}
	left := max(*limit-used, 0)
	return errRequestLimit{fmt.Sprintf("Requests are limited to %s every %s; %s left", plural(*limit, word, word+"s"), plural(days, "day", "days"), plural(left, word, word+"s"))}
}

type allowanceView struct {
	Limit int `json:"limit"`
	Days  int `json:"days"`
	Used  int `json:"used"`
}

// requestAllowance serves GET /api/requests/allowance: the caller's limits
// and what they've used; null for no limit.
func (a *App) requestAllowance(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := a.discoverPrincipal(w, r)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	out, err := readAllowance(r.Context(), tx, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}

type limitsInput struct {
	Revision int64 `json:"revision"`
	Custom   *bool `json:"custom"`
	requestLimits
}

func badLimits(w http.ResponseWriter) {
	fail(w, 400, "INVALID_REQUEST_LIMITS", "Limits are 1 to 1,000 (or none) every 1 to 365 days")
}

// defaultLimitsView serves GET /api/settings/request-limits.
func (a *App) defaultLimitsView(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "discover_settings")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "discover_settings"); err != nil {
		domainError(w, err)
		return
	}
	l, revision, err := readDefaultLimits(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, struct {
		Revision int64 `json:"revision"`
		requestLimits
	}{revision, l})
}

// saveDefaultLimits serves PUT /api/settings/request-limits.
func (a *App) saveDefaultLimits(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "discover_settings")
	if !ok {
		return
	}
	var in limitsInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Custom != nil || in.Revision < 1 || !in.requestLimits.valid() {
		badLimits(w)
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "discover_settings"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE request_limit_defaults SET movie_limit=?,movie_days=?,season_limit=?,season_days=?,album_limit=?,album_days=?,revision=revision+1,updated_at=? WHERE singleton=1 AND revision=?",
			in.MovieLimit, in.MovieDays, in.SeasonLimit, in.SeasonDays, in.AlbumLimit, in.AlbumDays, utcTimestamp(time.Now()), in.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "settings.request_limits", map[string]any{"limits": in.requestLimits})
	})
	limitsSaved(w, err)
}

func limitsSaved(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConflict):
		fail(w, 409, "REQUEST_LIMITS_CHANGED", "These limits changed since you opened them; reload and try again")
	case errors.Is(err, errNoRequestAccount):
		requestAccountError(w, err)
	case err != nil:
		domainError(w, err)
	default:
		respond(w, 200, map[string]any{"saved": true})
	}
}

// userLimitsView serves GET /api/users/{user}/request-limits: the person's
// own limits, the default, and what they've used.
func (a *App) userLimitsView(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_users")
	if !ok {
		return
	}
	user := r.PathValue("user")
	if !uuidPattern.MatchString(user) {
		fail(w, 404, "USER_NOT_FOUND", "That account doesn't exist")
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	var exists bool
	if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE uuid=?)", user).Scan(&exists); err != nil || !exists {
		requestAccountError(w, errors.Join(err, errNoRequestAccount))
		return
	}
	own, revision, custom, err := readUserLimits(r.Context(), tx, user)
	if err != nil {
		domainError(w, err)
		return
	}
	defaults, _, err := readDefaultLimits(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	planName, planLimits, onPlan, err := readPlanLimits(r.Context(), tx, user)
	if err != nil {
		domainError(w, err)
		return
	}
	effective := defaults
	var plan any
	if onPlan {
		effective, plan = planLimits, map[string]any{"name": planName, "limits": planLimits}
	}
	if custom {
		effective = own
	}
	exempt, err := hasPermission(r.Context(), tx, user, "administrator")
	if err != nil {
		domainError(w, err)
		return
	}
	used, err := requestUsage(r.Context(), tx, user, effective, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	var limits any
	if custom {
		limits = own
	}
	respond(w, 200, map[string]any{"custom": custom, "revision": revision, "limits": limits, "plan": plan, "defaults": defaults, "exempt": exempt,
		"used": used})
}

// saveUserLimits serves PUT /api/users/{user}/request-limits. Custom false
// removes the person's own limits so the default applies. Revision is 0
// while they have none.
func (a *App) saveUserLimits(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "edit_users")
	if !ok {
		return
	}
	user := r.PathValue("user")
	var in limitsInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !uuidPattern.MatchString(user) || in.Custom == nil || in.Revision < 0 || *in.Custom && !in.requestLimits.valid() {
		badLimits(w)
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		authority, err := readAdminRoleHierarchyActor(r.Context(), tx, actor.UUID, "edit_users")
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE uuid=?)", user).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return errNoRequestAccount
		}
		if !authority.Owner {
			if err := checkAdminRoleHierarchyTarget(r.Context(), tx, authority, user); err != nil {
				return err
			}
		}
		_, revision, _, err := readUserLimits(r.Context(), tx, user)
		if err != nil {
			return err
		}
		if revision != in.Revision {
			return ErrConflict
		}
		details := map[string]any{"user_uuid": user, "custom": *in.Custom}
		if !*in.Custom {
			_, err = tx.ExecContext(r.Context(), "DELETE FROM user_request_limits WHERE user_uuid=?", user)
		} else {
			details["limits"] = in.requestLimits
			_, err = tx.ExecContext(r.Context(), `INSERT INTO user_request_limits(user_uuid,movie_limit,movie_days,season_limit,season_days,album_limit,album_days,revision,updated_at) VALUES(?,?,?,?,?,?,?,1,?)
			 ON CONFLICT(user_uuid) DO UPDATE SET movie_limit=excluded.movie_limit,movie_days=excluded.movie_days,season_limit=excluded.season_limit,
			 season_days=excluded.season_days,album_limit=excluded.album_limit,album_days=excluded.album_days,revision=user_request_limits.revision+1,updated_at=excluded.updated_at`,
				user, in.MovieLimit, in.MovieDays, in.SeasonLimit, in.SeasonDays, in.AlbumLimit, in.AlbumDays, utcTimestamp(time.Now()))
		}
		if err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "user.request_limits", details)
	})
	limitsSaved(w, err)
}
