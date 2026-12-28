package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A plan is what an administrator offers: the servers and libraries its
// members get, what they may request, and what it costs. Plans are archived
// and never deleted, so what someone had can always be told.

type planPrice struct {
	// Amount is in the currency's smallest unit, such as cents.
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Every    string `json:"every"`
}

type planServer struct {
	ServerID         int64    `json:"server_id"`
	AllLibraries     bool     `json:"all_libraries"`
	LibraryIDs       []string `json:"library_ids"`
	AllowDownloads   bool     `json:"allow_downloads"`
	Allow4KTranscode bool     `json:"allow_4k_transcode"`
	AllowLiveTV      bool     `json:"allow_live_tv"`
}

func (s planServer) grant() InvitationGrant {
	return InvitationGrant{ServerID: s.ServerID, AllLibraries: s.AllLibraries, LibraryIDs: s.LibraryIDs, AllowDownloads: s.AllowDownloads,
		Allow4KTranscode: &s.Allow4KTranscode, AllowLiveTV: &s.AllowLiveTV}
}

func (s planServer) same(o planServer) bool {
	return s.ServerID == o.ServerID && s.AllLibraries == o.AllLibraries && slices.Equal(s.LibraryIDs, o.LibraryIDs) && s.AllowDownloads == o.AllowDownloads &&
		s.Allow4KTranscode == o.Allow4KTranscode && s.AllowLiveTV == o.AllowLiveTV
}

type plan struct {
	ID          int64      `json:"id"`
	Revision    int64      `json:"revision"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Shown       bool       `json:"shown"`
	Price       *planPrice `json:"price"`
	// YearAmount is what a plan paid every month costs when paid every year.
	YearAmount          *int64        `json:"year_amount"`
	LengthDays          *int          `json:"length_days"`
	TrialDays           *int          `json:"trial_days"`
	MaxMembers          *int          `json:"max_members"`
	Servers             []planServer  `json:"servers"`
	RequestPermissions  []string      `json:"request_permissions"`
	RequestLimits       requestLimits `json:"request_limits"`
	PlexTermsAcceptedAt *string       `json:"plex_terms_accepted_at"`
	CreatedAt           string        `json:"created_at"`
	UpdatedAt           string        `json:"updated_at"`
	ArchivedAt          *string       `json:"archived_at"`
}

// planCurrencies are the currencies a plan can be priced in.
var planCurrencies = []string{"AUD", "BRL", "CAD", "CHF", "CZK", "DKK", "EUR", "GBP", "HKD", "INR", "JPY", "MXN", "NOK", "NZD", "PLN", "SEK", "SGD", "USD", "ZAR"}

// planRequestPermissions are the only permissions a plan can give: what
// members may request, and which of those are approved automatically. The
// second is empty for the permission to request itself.
var planRequestPermissions = map[string]string{
	"request_movies": "", "request_series": "", "request_music": "", "request_4k_movies": "", "request_4k_series": "",
	"auto_approve_movies": "request_movies", "auto_approve_series": "request_series", "auto_approve_music": "request_music",
	"auto_approve_4k_movies": "request_4k_movies", "auto_approve_4k_series": "request_4k_series",
}

// planPermissionNamesSQL lists them for SQL, built once.
var planPermissionNamesSQL = "'" + strings.Join(slices.Sorted(maps.Keys(planRequestPermissions)), "','") + "'"

const (
	planNameMax        = 40
	planDescriptionMax = 300
	planServersMax     = 20
)

var (
	errPlanArchived  = errors.New("the plan is archived")
	errPlanNameTaken = errors.New("another plan has this name")
	errPlanServer    = errors.New("a server or library of the plan is unavailable")
	errPlexTerms     = errors.New("the warning about charging for Plex wasn't accepted")
)

type planInput struct {
	Revision           int64          `json:"revision"`
	Name               string         `json:"name"`
	Description        string         `json:"description"`
	Shown              *bool          `json:"shown"`
	Price              *planPrice     `json:"price"`
	YearAmount         *int64         `json:"year_amount"`
	LengthDays         *int           `json:"length_days"`
	TrialDays          *int           `json:"trial_days"`
	MaxMembers         *int           `json:"max_members"`
	Servers            []planServer   `json:"servers"`
	RequestPermissions []string       `json:"request_permissions"`
	RequestLimits      *requestLimits `json:"request_limits"`
	AcceptPlexTerms    bool           `json:"accept_plex_terms"`
}

// problem says what is wrong with the values themselves, or nothing.
func (in planInput) problem() string {
	within := func(n *int, most int) bool { return n == nil || *n >= 1 && *n <= most }
	text := func(s string, most int) bool { return utf8.ValidString(s) && utf8.RuneCountInString(s) <= most }
	switch {
	case in.Name == "" || !text(in.Name, planNameMax) || strings.ContainsFunc(in.Name, unicode.IsControl):
		return "Give the plan a name of up to 40 characters"
	case !text(in.Description, planDescriptionMax) || strings.ContainsFunc(in.Description, func(c rune) bool { return unicode.IsControl(c) && c != '\n' }):
		return "The description can have up to 300 characters"
	case in.Shown == nil:
		return "Say whether the plan is shown"
	case in.Price != nil && (in.Price.Amount < 1 || in.Price.Amount > 99999999 || !slices.Contains(planCurrencies, in.Price.Currency) || in.Price.Every != "month" && in.Price.Every != "year"):
		return "Give an amount, a supported currency and whether it is paid every month or year"
	case in.YearAmount != nil && (in.Price == nil || in.Price.Every != "month" || *in.YearAmount < 1 || *in.YearAmount > 99999999):
		return "Only a plan paid every month can also have a price per year"
	case in.Price != nil && in.LengthDays != nil:
		return "A plan with a price renews, so it can't have a length"
	case in.Price == nil && in.TrialDays != nil:
		return "Only a plan with a price can start with a free trial"
	case !within(in.LengthDays, 3650):
		return "A plan lasts 1 to 3,650 days"
	case !within(in.TrialDays, 90):
		return "A free trial lasts 1 to 90 days"
	case !within(in.MaxMembers, 100000):
		return "A plan has 1 to 100,000 places"
	case len(in.Servers) == 0 || len(in.Servers) > planServersMax:
		return "Choose 1 to 20 servers"
	case in.RequestLimits == nil || !in.RequestLimits.valid():
		return "Limits are 1 to 1,000 (or none) every 1 to 365 days"
	}
	for i, name := range in.RequestPermissions {
		needs, known := planRequestPermissions[name]
		if !known || slices.Contains(in.RequestPermissions[:i], name) {
			return "A plan can only give permissions to request, each once"
		}
		if needs != "" && !slices.Contains(in.RequestPermissions, needs) {
			return "Requests can only be approved automatically for types the plan lets people request"
		}
	}
	return ""
}

const planColumns = "id,revision,name,description,shown,price_amount,price_currency,price_every,year_amount,length_days,trial_days,max_members,request_permissions," +
	requestLimitColumns + ",plex_terms_accepted_at,created_at,updated_at,archived_at"

func scanPlan(row rowScanner) (plan, error) {
	p := plan{Servers: []planServer{}}
	var amount sql.NullInt64
	var currency, every sql.NullString
	var permissions string
	l := &p.RequestLimits
	if err := row.Scan(&p.ID, &p.Revision, &p.Name, &p.Description, &p.Shown, &amount, &currency, &every, &p.YearAmount, &p.LengthDays, &p.TrialDays, &p.MaxMembers, &permissions,
		&l.MovieLimit, &l.MovieDays, &l.SeasonLimit, &l.SeasonDays, &l.AlbumLimit, &l.AlbumDays, &p.PlexTermsAcceptedAt, &p.CreatedAt, &p.UpdatedAt, &p.ArchivedAt); err != nil {
		return p, err
	}
	if amount.Valid {
		p.Price = &planPrice{amount.Int64, currency.String, every.String}
	}
	return p, json.Unmarshal([]byte(permissions), &p.RequestPermissions)
}

// readPlans returns the plans, the cheapest first and archived ones last; id
// 0 is all of them.
func readPlans(ctx context.Context, tx *sql.Tx, id int64) ([]plan, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+planColumns+" FROM plans WHERE ?1=0 OR id=?1 ORDER BY archived_at IS NOT NULL,coalesce(price_amount,0),id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	plans := []plan{}
	at := map[int64]int{}
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		at[p.ID] = len(plans)
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	servers, err := tx.QueryContext(ctx, "SELECT plan_id,server_id,all_libraries,library_ids,allow_downloads,allow_4k_transcode,allow_live_tv FROM plan_servers WHERE ?1=0 OR plan_id=?1 ORDER BY plan_id,server_id", id)
	if err != nil {
		return nil, err
	}
	defer servers.Close()
	for servers.Next() {
		var owner int64
		var s planServer
		var libraries string
		if err := servers.Scan(&owner, &s.ServerID, &s.AllLibraries, &libraries, &s.AllowDownloads, &s.Allow4KTranscode, &s.AllowLiveTV); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(libraries), &s.LibraryIDs); err != nil {
			return nil, err
		}
		if i, ok := at[owner]; ok {
			plans[i].Servers = append(plans[i].Servers, s)
		}
	}
	return plans, servers.Err()
}

func readPlan(ctx context.Context, tx *sql.Tx, id int64) (plan, error) {
	plans, err := readPlans(ctx, tx, id)
	if err != nil {
		return plan{}, err
	}
	if len(plans) != 1 {
		return plan{}, ErrNotFound
	}
	return plans[0], nil
}

// checkPlanServers checks each server the way an invite's are checked, and
// reports whether one of them is a Plex server. A server the plan already
// has and that isn't changed stays, even while it is turned off.
func checkPlanServers(ctx context.Context, tx *sql.Tx, servers, saved []planServer) (plex bool, err error) {
	for i, s := range servers {
		if slices.ContainsFunc(servers[:i], func(o planServer) bool { return o.ServerID == s.ServerID }) {
			return false, errPlanServer
		}
		if !slices.ContainsFunc(saved, s.same) {
			_, err := validateInvitationGrant(ctx, tx, s.grant())
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) {
				return false, errPlanServer
			}
			if err != nil {
				return false, err
			}
		}
		var kind string
		if err := tx.QueryRowContext(ctx, "SELECT service_type FROM media_servers WHERE id=?", s.ServerID).Scan(&kind); err != nil {
			return false, err
		}
		plex = plex || kind == "plex"
	}
	return plex, nil
}

func planNameTaken(ctx context.Context, tx *sql.Tx, name string, except int64) error {
	var taken bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM plans WHERE name=? COLLATE NOCASE AND archived_at IS NULL AND id<>?)", name, except).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return errPlanNameTaken
	}
	return nil
}

func planError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConflict):
		fail(w, 409, "PLAN_CHANGED", "This plan changed since you opened it; reload and try again")
	case errors.Is(err, errPlanArchived):
		fail(w, 409, "PLAN_ARCHIVED", "This plan is archived; restore it to change it")
	case errors.Is(err, errPlanNameTaken):
		fail(w, 409, "PLAN_NAME_TAKEN", "Another plan already has this name")
	case errors.Is(err, errPlanServer):
		fail(w, 409, "PLAN_SERVER_UNAVAILABLE", "A server is turned off, or can't give what the plan asks of it; check its libraries")
	case errors.Is(err, errPlexTerms):
		fail(w, 409, "PLEX_TERMS_NOT_ACCEPTED", "Accept the warning about charging for Plex first")
	default:
		domainError(w, err)
	}
}

// plansView serves GET /api/plans.
func (a *App) plansView(w http.ResponseWriter, r *http.Request) {
	tx, ok := a.permittedRead(w, r, "view_subscriptions")
	if !ok {
		return
	}
	defer tx.Rollback()
	plans, err := readPlans(r.Context(), tx, 0)
	if err != nil {
		domainError(w, err)
		return
	}
	payments, err := paymentsOpen(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	payFirst, err := plansPaidFirst(r.Context(), tx, plans)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"plans": plans, "currencies": planCurrencies, "payments": payments, "pay_first": payFirst})
}

// plansPaidFirst lists the plans someone invited pays for before joining.
func plansPaidFirst(ctx context.Context, tx *sql.Tx, plans []plan) ([]int64, error) {
	ids := []int64{}
	for _, p := range plans {
		first, err := paysWithInvitation(ctx, tx, p)
		if err != nil {
			return nil, err
		}
		if first {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

// planView serves GET /api/plans/{plan}.
func (a *App) planView(w http.ResponseWriter, r *http.Request) {
	tx, ok := a.permittedRead(w, r, "view_subscriptions")
	if !ok {
		return
	}
	defer tx.Rollback()
	id, ok := pathID(w, r, "plan")
	if !ok {
		return
	}
	p, err := readPlan(r.Context(), tx, id)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, p)
}

// createPlan serves POST /api/plans.
func (a *App) createPlan(w http.ResponseWriter, r *http.Request) { a.savePlan(w, r, true) }

// updatePlan serves PUT /api/plans/{plan}.
func (a *App) updatePlan(w http.ResponseWriter, r *http.Request) { a.savePlan(w, r, false) }

func (a *App) savePlan(w http.ResponseWriter, r *http.Request, create bool) {
	actor, ok := a.require(w, r, "edit_plans")
	if !ok {
		return
	}
	var id int64
	if !create {
		if id, ok = pathID(w, r, "plan"); !ok {
			return
		}
	}
	var in planInput
	if !decodeStrictBody(w, r, &in) {
		return
	}
	in.Name, in.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	problem := in.problem()
	if problem == "" && create != (in.Revision == 0) {
		problem = "Give the plan's revision when changing it, and none for a new plan"
	}
	if problem != "" {
		fail(w, 400, "INVALID_PLAN", problem)
		return
	}
	slices.Sort(in.RequestPermissions)
	var out plan
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		reach, err := readAdminRoleHierarchyActor(ctx, tx, actor.UUID, "edit_plans")
		if err != nil {
			return err
		}
		var saved plan
		if !create {
			if saved, err = readPlan(ctx, tx, id); err != nil {
				return err
			}
			if saved.Revision != in.Revision {
				return ErrConflict
			}
			if saved.ArchivedAt != nil {
				return errPlanArchived
			}
		}
		// The names of permissions to request are their IDs too.
		if err := checkPermissionChange(reach, saved.RequestPermissions, in.RequestPermissions); err != nil {
			return err
		}
		if err := planNameTaken(ctx, tx, in.Name, id); err != nil {
			return err
		}
		plex, err := checkPlanServers(ctx, tx, in.Servers, saved.Servers)
		if err != nil {
			return err
		}
		accepting := plex && in.Price != nil && saved.PlexTermsAcceptedAt == nil
		if accepting && !in.AcceptPlexTerms {
			return errPlexTerms
		}
		now := utcTimestamp(time.Now())
		if create {
			if id, err = insertPlan(ctx, tx, in, now); err != nil {
				return err
			}
		} else if err := updatePlanRow(ctx, tx, id, in, now); err != nil {
			return err
		}
		if accepting {
			if _, err := tx.ExecContext(ctx, "UPDATE plans SET plex_terms_accepted_by=?,plex_terms_accepted_at=? WHERE id=?", actor.UUID, now, id); err != nil {
				return err
			}
		}
		if err := writePlanServers(ctx, tx, id, in.Servers); err != nil {
			return err
		}
		if out, err = readPlan(ctx, tx, id); err != nil {
			return err
		}
		if !create && !slices.EqualFunc(out.Servers, saved.Servers, planServer.same) {
			if err := updatePlanInvitations(ctx, tx, out); err != nil {
				return err
			}
		}
		action := "plan.update"
		if create {
			action = "plan.create"
		}
		return auditDetails(ctx, tx, actor.UUID, action, map[string]any{"plan": out, "accepted_plex_terms": accepting})
	})
	if err != nil {
		planError(w, err)
		return
	}
	status := 200
	if create {
		status = 201
	}
	respond(w, status, out)
}

// planValues are the values of the columns both writes set, in their order.
func planValues(in planInput) ([]any, error) {
	permissions, err := json.Marshal(append([]string{}, in.RequestPermissions...))
	if err != nil {
		return nil, err
	}
	var amount, currency, every any
	if in.Price != nil {
		amount, currency, every = in.Price.Amount, in.Price.Currency, in.Price.Every
	}
	l := in.RequestLimits
	return []any{in.Name, in.Description, *in.Shown, amount, currency, every, in.YearAmount, in.LengthDays, in.TrialDays, in.MaxMembers, string(permissions),
		l.MovieLimit, l.MovieDays, l.SeasonLimit, l.SeasonDays, l.AlbumLimit, l.AlbumDays}, nil
}

func insertPlan(ctx context.Context, tx *sql.Tx, in planInput, now string) (int64, error) {
	values, err := planValues(in)
	if err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO plans(name,description,shown,price_amount,price_currency,price_every,year_amount,length_days,trial_days,max_members,request_permissions,
	 movie_limit,movie_days,season_limit,season_days,album_limit,album_days,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, append(values, now, now)...)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func updatePlanRow(ctx context.Context, tx *sql.Tx, id int64, in planInput, now string) error {
	values, err := planValues(in)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE plans SET name=?,description=?,shown=?,price_amount=?,price_currency=?,price_every=?,year_amount=?,length_days=?,trial_days=?,max_members=?,request_permissions=?,
	 movie_limit=?,movie_days=?,season_limit=?,season_days=?,album_limit=?,album_days=?,updated_at=?,revision=revision+1 WHERE id=?`, append(values, now, id)...)
	return err
}

func writePlanServers(ctx context.Context, tx *sql.Tx, id int64, servers []planServer) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM plan_servers WHERE plan_id=?", id); err != nil {
		return err
	}
	for _, s := range servers {
		libraries, err := json.Marshal(append([]string{}, s.LibraryIDs...))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO plan_servers(plan_id,server_id,all_libraries,library_ids,allow_downloads,allow_4k_transcode,allow_live_tv) VALUES(?,?,?,?,?,?,?)",
			id, s.ServerID, s.AllLibraries, string(libraries), s.AllowDownloads, s.Allow4KTranscode, s.AllowLiveTV); err != nil {
			return err
		}
	}
	return nil
}

// archivePlan serves POST /api/plans/{plan}/archive.
func (a *App) archivePlan(w http.ResponseWriter, r *http.Request) { a.setPlanArchived(w, r, true) }

// restorePlan serves POST /api/plans/{plan}/restore.
func (a *App) restorePlan(w http.ResponseWriter, r *http.Request) { a.setPlanArchived(w, r, false) }

func (a *App) setPlanArchived(w http.ResponseWriter, r *http.Request, archive bool) {
	actor, ok := a.require(w, r, "edit_plans")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "plan")
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	if in.Revision < 1 {
		fail(w, 400, "INVALID_PLAN", "Give the plan's revision")
		return
	}
	var out plan
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := sessionPermission(ctx, tx, actor.UUID, bearer(r), "edit_plans"); err != nil {
			return err
		}
		saved, err := readPlan(ctx, tx, id)
		if err != nil {
			return err
		}
		if saved.Revision != in.Revision || archive == (saved.ArchivedAt != nil) {
			return ErrConflict
		}
		now := utcTimestamp(time.Now())
		var archived any
		action := "plan.restore"
		if archive {
			archived, action = now, "plan.archive"
		} else if err := planNameTaken(ctx, tx, saved.Name, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE plans SET archived_at=?,updated_at=?,revision=revision+1 WHERE id=?", archived, now, id); err != nil {
			return err
		}
		if out, err = readPlan(ctx, tx, id); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, action, map[string]any{"plan": id, "name": saved.Name})
	})
	if err != nil {
		planError(w, err)
		return
	}
	respond(w, 200, out)
}
