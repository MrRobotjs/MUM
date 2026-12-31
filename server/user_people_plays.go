package main

import (
	"context"
	"database/sql"
	"strings"
)

// The plays the people list shows: for each person how often and how long they
// watched, what they watched last and the address they used last, and for each
// of their server accounts what was watched last there. What someone watched
// needs View History, and their address See IP Addresses.

// personPlay is the newest play of a person or one of their server accounts.
type personPlay struct {
	Title       string  `json:"title"`
	ParentTitle *string `json:"parent_title"`
	at          string
}

// keepNewer notes play as the newest one of key unless a later one is known.
func keepNewer(newest map[string]*personPlay, key string, play personPlay) {
	if known := newest[key]; known == nil || play.at > known.at {
		newest[key] = &play
	}
}

// addPersonPlays fills in the plays of the listed people, whose accounts are
// in servers.
func addPersonPlays(ctx context.Context, tx *sql.Tx, people []map[string]any, servers map[string][]map[string]any, history, places bool) error {
	owners, accounts := []any{}, []any{}
	for _, person := range people {
		person["plays"], person["watch_seconds"], person["last_played"], person["last_ip"] = nil, nil, nil, nil
		uuid := person["uuid"].(string)
		owners = append(owners, uuid)
		for _, account := range servers[uuid] {
			account["last_played"] = nil
			accounts = append(accounts, account["uuid"])
		}
	}
	if len(owners) == 0 {
		return nil
	}
	in := func(values []any) string {
		return "(" + strings.TrimSuffix(strings.Repeat("?,", len(values)), ",") + ")"
	}
	if places {
		// With max(), SQLite takes the other columns from the newest row.
		addresses := map[string]string{}
		if err := readPersonRows(ctx, tx, `SELECT owner_uuid,ip_address,max(first_seen_at) FROM media_activity_history WHERE ip_address IS NOT NULL AND owner_uuid IN `+in(owners)+` GROUP BY owner_uuid`, owners, func(rows *sql.Rows) error {
			var owner, address, at string
			err := rows.Scan(&owner, &address, &at)
			addresses[owner] = address
			return err
		}); err != nil {
			return err
		}
		for _, person := range people {
			if address := addresses[person["uuid"].(string)]; address != "" {
				person["last_ip"] = address
			}
		}
	}
	if !history {
		return nil
	}
	// timed counts the plays whose watched time is known: all of MUM's own and
	// the imported ones that came with a time.
	type totals struct{ plays, timed, seconds int64 }
	sums := map[string]totals{}
	count := func(rows *sql.Rows) error {
		var owner string
		var t totals
		err := rows.Scan(&owner, &t.plays, &t.timed, &t.seconds)
		known := sums[owner]
		sums[owner] = totals{known.plays + t.plays, known.timed + t.timed, known.seconds + t.seconds}
		return err
	}
	const imported = ` FROM service_links l JOIN service_accounts s ON s.uuid=l.service_uuid JOIN history_imports i ON i.server_id=s.server_id AND i.account_id=s.external_user_id WHERE l.link_kind='owner'`
	if err := readPersonRows(ctx, tx, `SELECT h.owner_uuid,count(*),count(*),coalesce(sum(`+mumWatchedSeconds+`),0) FROM media_activity_history h WHERE h.owner_uuid IN `+in(owners)+` GROUP BY h.owner_uuid`, owners, count); err != nil {
		return err
	}
	if err := readPersonRows(ctx, tx, `SELECT l.user_uuid,count(*),count(i.watched_seconds),coalesce(sum(i.watched_seconds),0)`+imported+` AND l.user_uuid IN `+in(owners)+` GROUP BY l.user_uuid`, owners, count); err != nil {
		return err
	}
	// The newest play is the one last_streamed_at names.
	newest := map[string]*personPlay{}
	latest := func(rows *sql.Rows) error {
		var key string
		var play personPlay
		var parent sql.NullString
		if err := rows.Scan(&key, &play.Title, &parent, &play.at); err != nil {
			return err
		}
		if parent.String != "" {
			play.ParentTitle = &parent.String
		}
		keepNewer(newest, key, play)
		return nil
	}
	const recorded = `,title,parent_title,max(last_seen_at) FROM media_activity_history WHERE `
	const brought = `,coalesce(i.title,''),coalesce(i.grandparent_title,i.parent_title),max(i.viewed_at)` + imported
	for _, query := range []struct {
		text string
		args []any
	}{
		{`SELECT owner_uuid` + recorded + `owner_uuid IN ` + in(owners) + ` GROUP BY owner_uuid`, owners},
		{`SELECT l.user_uuid` + brought + ` AND l.user_uuid IN ` + in(owners) + ` GROUP BY l.user_uuid`, owners},
		{`SELECT service_uuid` + recorded + `service_uuid IN ` + in(accounts) + ` GROUP BY service_uuid`, accounts},
		{`SELECT s.uuid` + brought + ` AND s.uuid IN ` + in(accounts) + ` GROUP BY s.uuid`, accounts},
	} {
		if len(query.args) == 0 {
			continue
		}
		if err := readPersonRows(ctx, tx, query.text, query.args, latest); err != nil {
			return err
		}
	}
	for _, person := range people {
		uuid := person["uuid"].(string)
		sum := sums[uuid]
		person["plays"] = sum.plays
		if sum.plays == 0 || sum.timed > 0 {
			person["watch_seconds"] = sum.seconds
		}
		if play := newest[uuid]; play != nil {
			person["last_played"] = play
		}
		for _, account := range servers[uuid] {
			if play := newest[account["uuid"].(string)]; play != nil {
				account["last_played"] = play
			}
		}
	}
	return nil
}

func readPersonRows(ctx context.Context, tx *sql.Tx, query string, args []any, read func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
