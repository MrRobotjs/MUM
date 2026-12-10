package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Request limits: how many movies and seasons a person may request in a
// number of days. Settings → Discover holds the default; a person's own
// limits replace it. Administrators have no limit. Requests that were
// declined don't count, and following someone else's request costs nothing.
// A request an administrator makes for someone isn't refused, but counts
// toward that person's allowance.

type requestLimits struct {
	MovieLimit  *int `json:"movie_limit"`
	MovieDays   int  `json:"movie_days"`
	SeasonLimit *int `json:"season_limit"`
	SeasonDays  int  `json:"season_days"`
}

func (l requestLimits) valid() bool {
	limit := func(n *int) bool { return n == nil || *n >= 1 && *n <= 1000 }
	return limit(l.MovieLimit) && limit(l.SeasonLimit) && l.MovieDays >= 1 && l.MovieDays <= 365 && l.SeasonDays >= 1 && l.SeasonDays <= 365
}

const requestLimitColumns = "movie_limit,movie_days,season_limit,season_days"

func scanRequestLimits(row *sql.Row, extra ...any) (requestLimits, error) {
	var l requestLimits
	var movie, season sql.NullInt64
	err := row.Scan(append([]any{&movie, &l.MovieDays, &season, &l.SeasonDays}, extra...)...)
	if movie.Valid {
		n := int(movie.Int64)
		l.MovieLimit = &n
	}
	if season.Valid {
		n := int(season.Int64)
		l.SeasonLimit = &n
	}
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
	l, _, err = readDefaultLimits(ctx, q)
	return l, err
}

// staffAccount is true for the owner and administrators: they have no request
// limits and look after issue reports.
func staffAccount(ctx context.Context, q queryRower, user string) (bool, error) {
	var exempt bool
	err := q.QueryRowContext(ctx, "SELECT u.kind='owner' OR "+administratorAccountSQL("u.uuid")+" FROM user_accounts u WHERE u.uuid=?", user).Scan(&exempt)
	return exempt, err
}

// requestUsage counts a person's movies and seasons requested within the
// given days that weren't declined.
func requestUsage(ctx context.Context, q queryRower, user string, l requestLimits, now time.Time) (movies, seasons int, err error) {
	since := func(days int) string { return utcTimestamp(now.Add(-time.Duration(days) * 24 * time.Hour)) }
	if err = q.QueryRowContext(ctx, "SELECT count(*) FROM media_requests WHERE requested_by=? AND media_type='movie' AND status<>'declined' AND created_at>?", user, since(l.MovieDays)).Scan(&movies); err != nil {
		return
	}
	err = q.QueryRowContext(ctx, `SELECT count(*) FROM media_request_seasons s JOIN media_requests r ON r.id=s.request_id
	 WHERE r.requested_by=? AND r.media_type='tv' AND r.status<>'declined' AND r.created_at>?`, user, since(l.SeasonDays)).Scan(&seasons)
	return
}

// errRequestLimit says which allowance a request would go past.
type errRequestLimit struct{ message string }

func (e errRequestLimit) Error() string { return e.message }

// checkRequestLimit refuses a new request of count movies or seasons that
// would take the person past their allowance.
func checkRequestLimit(ctx context.Context, q queryRower, user, kind string, count int, now time.Time) error {
	if count == 0 {
		return nil
	}
	l, err := effectiveLimits(ctx, q, user)
	if err != nil {
		return err
	}
	limit, days, word := l.MovieLimit, l.MovieDays, "movie"
	if kind == "tv" {
		limit, days, word = l.SeasonLimit, l.SeasonDays, "season"
	}
	if limit == nil {
		return nil
	}
	movies, seasons, err := requestUsage(ctx, q, user, l, now)
	if err != nil {
		return err
	}
	used := movies
	if kind == "tv" {
		used = seasons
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
	exempt, err := staffAccount(r.Context(), tx, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	out := map[string]any{"exempt": exempt, "movies": nil, "seasons": nil}
	if exempt {
		respond(w, 200, out)
		return
	}
	l, err := effectiveLimits(r.Context(), tx, actor.UUID)
	if err != nil {
		domainError(w, err)
		return
	}
	movies, seasons, err := requestUsage(r.Context(), tx, actor.UUID, l, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	if l.MovieLimit != nil {
		out["movies"] = allowanceView{*l.MovieLimit, l.MovieDays, movies}
	}
	if l.SeasonLimit != nil {
		out["seasons"] = allowanceView{*l.SeasonLimit, l.SeasonDays, seasons}
	}
	respond(w, 200, out)
}

type limitsInput struct {
	Revision    int64 `json:"revision"`
	Custom      *bool `json:"custom"`
	MovieLimit  *int  `json:"movie_limit"`
	MovieDays   int   `json:"movie_days"`
	SeasonLimit *int  `json:"season_limit"`
	SeasonDays  int   `json:"season_days"`
}

func (in limitsInput) limits() requestLimits {
	return requestLimits{MovieLimit: in.MovieLimit, MovieDays: in.MovieDays, SeasonLimit: in.SeasonLimit, SeasonDays: in.SeasonDays}
}

func badLimits(w http.ResponseWriter) {
	fail(w, 400, "INVALID_REQUEST_LIMITS", "Limits are 1 to 1,000 (or none) every 1 to 365 days")
}

// defaultLimitsView serves GET /api/settings/request-limits.
func (a *App) defaultLimitsView(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	l, revision, err := readDefaultLimits(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"revision": revision, "movie_limit": l.MovieLimit, "movie_days": l.MovieDays, "season_limit": l.SeasonLimit, "season_days": l.SeasonDays})
}

// saveDefaultLimits serves PUT /api/settings/request-limits.
func (a *App) saveDefaultLimits(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	var in limitsInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Custom != nil || in.Revision < 1 || !in.limits().valid() {
		badLimits(w)
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), "UPDATE request_limit_defaults SET movie_limit=?,movie_days=?,season_limit=?,season_days=?,revision=revision+1,updated_at=? WHERE singleton=1 AND revision=?",
			in.MovieLimit, in.MovieDays, in.SeasonLimit, in.SeasonDays, utcTimestamp(time.Now()), in.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "settings.request_limits", map[string]any{"limits": in.limits()})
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
	actor, ok := a.principal(w, r, true)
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
	if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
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
	effective := defaults
	if custom {
		effective = own
	}
	exempt, err := staffAccount(r.Context(), tx, user)
	if err != nil {
		domainError(w, err)
		return
	}
	movies, seasons, err := requestUsage(r.Context(), tx, user, effective, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	var limits any
	if custom {
		limits = own
	}
	respond(w, 200, map[string]any{"custom": custom, "revision": revision, "limits": limits, "defaults": defaults, "exempt": exempt,
		"used": map[string]int{"movies": movies, "seasons": seasons}})
}

// saveUserLimits serves PUT /api/users/{user}/request-limits. Custom false
// removes the person's own limits so the default applies. Revision is 0
// while they have none.
func (a *App) saveUserLimits(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r, true)
	if !ok {
		return
	}
	user := r.PathValue("user")
	var in limitsInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if !uuidPattern.MatchString(user) || in.Custom == nil || in.Revision < 0 || *in.Custom && !in.limits().valid() {
		badLimits(w)
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := notificationAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM user_accounts WHERE uuid=?)", user).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return errNoRequestAccount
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
			details["limits"] = in.limits()
			_, err = tx.ExecContext(r.Context(), `INSERT INTO user_request_limits(user_uuid,movie_limit,movie_days,season_limit,season_days,revision,updated_at) VALUES(?,?,?,?,?,1,?)
			 ON CONFLICT(user_uuid) DO UPDATE SET movie_limit=excluded.movie_limit,movie_days=excluded.movie_days,season_limit=excluded.season_limit,
			 season_days=excluded.season_days,revision=user_request_limits.revision+1,updated_at=excluded.updated_at`,
				user, in.MovieLimit, in.MovieDays, in.SeasonLimit, in.SeasonDays, utcTimestamp(time.Now()))
		}
		if err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "user.request_limits", details)
	})
	limitsSaved(w, err)
}
