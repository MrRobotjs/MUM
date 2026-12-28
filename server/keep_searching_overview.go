package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
)

// The Arr Apps overview: every app's Keep searching at a glance. It reads the
// database only. List sizes come from the latest run or look at each app (the
// snapshot); cooldowns are counted from what was searched and is still
// wanted, as they stand now.

// saveKeepSearchingSnapshot keeps what a run or a look between runs saw of the
// app. A list it didn't read keeps the number from before.
func saveKeepSearchingSnapshot(ctx context.Context, tx *sql.Tx, app int64, out keepSearchingOutcome, stamp string) error {
	var missing, cutoff, upgrade, unreleased int
	err := tx.QueryRowContext(ctx, "SELECT missing_wanted,cutoff_wanted,upgrade_pool,unreleased FROM keep_searching_snapshots WHERE app_id=?", app).Scan(&missing, &cutoff, &upgrade, &unreleased)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	for pass, target := range map[string]*int{"missing": &missing, "cutoff": &cutoff, "upgrade": &upgrade} {
		if n, ok := out.Seen[pass]; ok {
			*target = n
		}
	}
	if out.Unreleased >= 0 {
		unreleased = out.Unreleased
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO keep_searching_snapshots(app_id,missing_wanted,cutoff_wanted,upgrade_pool,unreleased,taken_at) VALUES(?,?,?,?,?,?)
	 ON CONFLICT(app_id) DO UPDATE SET missing_wanted=excluded.missing_wanted,cutoff_wanted=excluded.cutoff_wanted,upgrade_pool=excluded.upgrade_pool,
	 unreleased=excluded.unreleased,taken_at=excluded.taken_at`, app, missing, cutoff, upgrade, unreleased, stamp)
	return err
}

type overviewLibrary struct {
	Tracked         int `json:"tracked"`
	Eligible        int `json:"eligible"`
	Gated           int `json:"gated"`
	Unreleased      int `json:"unreleased"`
	MissingCooldown int `json:"missing_cooldown"`
	CutoffCooldown  int `json:"cutoff_cooldown"`
	UpgradeCooldown int `json:"upgrade_cooldown"`
}

type overviewRecent struct {
	Title      string `json:"title"`
	Pass       string `json:"pass"`
	AppID      int64  `json:"app_id"`
	AppName    string `json:"app_name"`
	AppType    string `json:"app_type"`
	Is4K       bool   `json:"is_4k"`
	SearchedAt string `json:"searched_at"`
}

type overviewCooldown struct {
	Title   string `json:"title"`
	Pass    string `json:"pass"`
	ReadyAt string `json:"ready_at"`
	ready   time.Time
}

type overviewChips struct {
	SleepIntervalMins   int  `json:"sleep_interval_mins"`
	BatchSize           int  `json:"batch_size"`
	HourlyCap           int  `json:"hourly_cap"`
	CooldownDays        int  `json:"cooldown_days"`
	PostReleaseGraceHrs int  `json:"post_release_grace_hrs"`
	UpgradeCooldownDays *int `json:"upgrade_cooldown_days"`
	CutoffEnabled       bool `json:"cutoff_enabled"`
}

type overviewApp struct {
	AppID         int64              `json:"app_id"`
	Name          string             `json:"name"`
	Type          string             `json:"type"`
	Library       *overviewLibrary   `json:"library"`
	Is4K          bool               `json:"is_4k"`
	Enabled       bool               `json:"enabled"`
	AppEnabled    bool               `json:"app_enabled"`
	Wanted        *int               `json:"wanted"`
	Eligible      *int               `json:"eligible"`
	Searched      int                `json:"searched"`
	CooldownTotal int                `json:"cooldown_total"`
	CooldownNext  []overviewCooldown `json:"cooldown_next"`
	HourlyUsed    int                `json:"hourly_used"`
	HourlyCap     int                `json:"hourly_cap"`
	Chips         overviewChips      `json:"chips"`
	LastSearchAt  *string            `json:"last_search_at"`
	NextRunAt     *string            `json:"next_run_at"`
	Running       bool               `json:"running"`
}

type overviewView struct {
	CheckedAt    string           `json:"checked_at"`
	AppsOn       int              `json:"apps_on"`
	AppsTotal    int              `json:"apps_total"`
	LastSearchAt *string          `json:"last_search_at"`
	Library      overviewLibrary  `json:"library"`
	Recent       []overviewRecent `json:"recent"`
	Apps         []overviewApp    `json:"apps"`
}

// runTitlePass splits a run log title into the title and the search it came
// from.
func runTitlePass(title string) (string, string) {
	for _, pass := range []string{"request", "cutoff", "upgrade"} {
		if name, ok := strings.CutSuffix(title, " ("+pass+")"); ok {
			return name, pass
		}
	}
	return title, "missing"
}

// overviewBudget is the hour's cap over the searches that are on, with the
// upgrade cap held to its limit; a search without a cap leaves it uncapped (0).
func overviewBudget(s keepSearchingSettings) int {
	total := 0
	for _, pass := range []struct {
		on  bool
		cap int
	}{{s.MissingEnabled, s.HourlyCap}, {s.CutoffEnabled, s.CutoffHourlyCap}, {s.UpgradeEnabled, min(s.UpgradeHourlyCap, upgradeMaxHourlyCap)}} {
		if !pass.on {
			continue
		}
		if pass.cap == 0 {
			return 0
		}
		total += pass.cap
	}
	return total
}

// nextOutOfCooldown picks up to three titles to leave cooldown soonest: the
// soonest of each search first, then the next soonest, in time order.
func nextOutOfCooldown(waiting []overviewCooldown) []overviewCooldown {
	slices.SortFunc(waiting, func(a, b overviewCooldown) int { return a.ready.Compare(b.ready) })
	picked := []overviewCooldown{}
	used := map[int]bool{}
	for i, c := range waiting {
		if len(picked) < 3 && !slices.ContainsFunc(picked, func(p overviewCooldown) bool { return p.Pass == c.Pass }) {
			picked, used[i] = append(picked, c), true
		}
	}
	for i, c := range waiting {
		if len(picked) < 3 && !used[i] {
			picked = append(picked, c)
		}
	}
	slices.SortFunc(picked, func(a, b overviewCooldown) int { return a.ready.Compare(b.ready) })
	return picked
}

func readOverview(ctx context.Context, tx *sql.Tx, now time.Time) (overviewView, error) {
	v := overviewView{CheckedAt: utcTimestamp(now), Recent: []overviewRecent{}, Apps: []overviewApp{}}
	searches, err := readKeepSearching(ctx, tx, now)
	if err != nil {
		return v, err
	}
	type appInfo struct {
		name, kind string
		is4K, on   bool
	}
	info := map[int64]appInfo{}
	rows, err := tx.QueryContext(ctx, "SELECT id,name,kind,is_4k,enabled FROM arr_apps")
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var id int64
		var i appInfo
		if err := rows.Scan(&id, &i.name, &i.kind, &i.is4K, &i.on); err != nil {
			rows.Close()
			return v, err
		}
		info[id] = i
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return v, err
	}

	lastSearch := map[int64]string{}
	rows, err = tx.QueryContext(ctx, "SELECT app_id,last_searched_at FROM keep_searching_totals WHERE last_searched_at IS NOT NULL")
	if err != nil {
		return v, err
	}
	for rows.Next() {
		var id int64
		var at string
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return v, err
		}
		lastSearch[id] = at
		if v.LastSearchAt == nil || at > *v.LastSearchAt {
			v.LastSearchAt = &at
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return v, err
	}

	for _, search := range searches {
		i := info[search.AppID]
		s := search.keepSearchingSettings.clamped()
		app := overviewApp{AppID: search.AppID, Name: i.name, Type: i.kind, Is4K: i.is4K, Enabled: s.Enabled, AppEnabled: i.on, Searched: search.Searches24h,
			CooldownNext: []overviewCooldown{}, HourlyUsed: search.Searches1h.total(), HourlyCap: overviewBudget(s),
			Chips: overviewChips{SleepIntervalMins: s.SleepIntervalMins, BatchSize: s.BatchSize, HourlyCap: s.HourlyCap, CooldownDays: s.CooldownDays,
				PostReleaseGraceHrs: s.PostReleaseGraceHrs, CutoffEnabled: s.CutoffEnabled},
			NextRunAt: search.NextRunAt, Running: search.State == "running"}
		if s.UpgradeEnabled {
			app.Chips.UpgradeCooldownDays = &s.UpgradeCooldownDays
		}
		if at, ok := lastSearch[search.AppID]; ok {
			app.LastSearchAt = &at
		}
		if s.Enabled && i.on {
			v.AppsOn++
		}

		// What is in cooldown now, by search.
		cooldown := map[string]time.Duration{"missing": time.Duration(s.CooldownDays) * 24 * time.Hour,
			"cutoff": time.Duration(s.CutoffCooldownDays) * 24 * time.Hour, "upgrade": time.Duration(s.UpgradeCooldownDays) * 24 * time.Hour}
		resting := map[string]int{}
		waiting := []overviewCooldown{}
		rows, err := tx.QueryContext(ctx, "SELECT list,searched_at,title FROM keep_searching_state WHERE app_id=? AND wanted=1", search.AppID)
		if err != nil {
			return v, err
		}
		for rows.Next() {
			var list, at, title string
			if err := rows.Scan(&list, &at, &title); err != nil {
				rows.Close()
				return v, err
			}
			searched, err := time.Parse(time.RFC3339Nano, at)
			if err != nil {
				rows.Close()
				return v, err
			}
			if ready := searched.Add(cooldown[list]); ready.After(now) {
				resting[list]++
				waiting = append(waiting, overviewCooldown{Title: title, Pass: list, ReadyAt: utcTimestamp(ready), ready: ready})
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return v, err
		}
		app.CooldownTotal = len(waiting)
		app.CooldownNext = nextOutOfCooldown(waiting)

		// The latest run's view of the app, with cooldowns as they stand.
		var missing, cutoff, upgrade, unreleased int
		err = tx.QueryRowContext(ctx, "SELECT missing_wanted,cutoff_wanted,upgrade_pool,unreleased FROM keep_searching_snapshots WHERE app_id=?", search.AppID).Scan(&missing, &cutoff, &upgrade, &unreleased)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return v, err
		default:
			missingCooldown := min(resting["missing"], missing)
			unreleased = min(unreleased, missing-missingCooldown)
			cutoffCooldown, upgradeCooldown := min(resting["cutoff"], cutoff), min(resting["upgrade"], upgrade)
			wanted := missing + cutoff + upgrade
			eligible := wanted - missingCooldown - cutoffCooldown - upgradeCooldown - unreleased
			app.Wanted, app.Eligible = &wanted, &eligible
			app.Library = &overviewLibrary{Tracked: wanted, Eligible: eligible, Gated: missingCooldown + cutoffCooldown + upgradeCooldown, Unreleased: unreleased,
				MissingCooldown: missingCooldown, CutoffCooldown: cutoffCooldown, UpgradeCooldown: upgradeCooldown}
			l := &v.Library
			l.Tracked += wanted
			l.Eligible += eligible
			l.MissingCooldown += missingCooldown
			l.CutoffCooldown += cutoffCooldown
			l.UpgradeCooldown += upgradeCooldown
			l.Unreleased += unreleased
			l.Gated += missingCooldown + cutoffCooldown + upgradeCooldown
		}
		v.Apps = append(v.Apps, app)
	}
	v.AppsTotal = len(v.Apps)
	slices.SortFunc(v.Apps, func(a, b overviewApp) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.AppID, b.AppID))
	})

	// The last five titles searched over every app.
	rows, err = tx.QueryContext(ctx, `SELECT r.app_id,r.finished_at,r.titles FROM keep_searching_runs r WHERE r.titles<>'[]' ORDER BY r.finished_at DESC,r.id DESC LIMIT 5`)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() && len(v.Recent) < 5 {
		var id int64
		var at, encoded string
		if err := rows.Scan(&id, &at, &encoded); err != nil {
			return v, err
		}
		var titles []string
		if err := json.Unmarshal([]byte(encoded), &titles); err != nil {
			return v, err
		}
		i := info[id]
		for _, title := range titles {
			if len(v.Recent) == 5 {
				break
			}
			name, pass := runTitlePass(title)
			v.Recent = append(v.Recent, overviewRecent{Title: name, Pass: pass, AppID: id, AppName: i.name, AppType: i.kind, Is4K: i.is4K, SearchedAt: at})
		}
	}
	return v, rows.Err()
}

// arrAppsOverview answers GET /api/arr-apps/overview.
func (a *App) arrAppsOverview(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_arr_apps")
	if !ok {
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_arr_apps")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	view, err := readOverview(r.Context(), tx, time.Now())
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, view)
}
