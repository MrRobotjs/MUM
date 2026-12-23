package main

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Between runs, MUM looks at each app's Wanted lists again so the overview
// keeps up with what arrived: a searched title that left the list it was
// searched from is no longer shown in cooldown, and the counts are current.
// Its cooldown is remembered, so a title that goes missing again isn't
// searched too soon. A list that couldn't be read in full changes nothing.
// Titles searched for an upgrade already have a file, so they are checked
// when the upgrade search reads the library (see upgradeSeen).

const (
	keepSearchingRefreshEvery = 10 * time.Minute
	keepSearchingRefreshLimit = time.Minute // the longest one look may take
)

// keepSearchingLook is one app to look at. Lists are the Wanted lists that
// matter: those searched, and those with titles in cooldown.
type keepSearchingLook struct {
	AppID, AppRevision int64
	Kind, URL, Key     string
	Settings           keepSearchingSettings
	Lists              []string
}

// refreshDueKeepSearching looks at one app that is on, idle and wasn't looked
// at in the last ten minutes; checked holds when each was. It reports
// whether there was one.
func (a *App) refreshDueKeepSearching(ctx context.Context, checked map[int64]time.Time) (bool, error) {
	look, err := a.dueKeepSearchingLook(ctx, checked, time.Now())
	if err != nil || look == nil {
		return false, err
	}
	checked[look.AppID] = time.Now()
	client, err := newArrClient(look.Kind, look.URL, look.Key, a.ProviderHTTP)
	if err != nil {
		return true, nil // a run reports connection problems
	}
	readCtx, cancel := context.WithTimeout(ctx, keepSearchingRefreshLimit)
	defer cancel()
	now := time.Now()
	out := keepSearchingOutcome{Seen: map[string]int{}, Unreleased: -1}
	keys := map[string]map[string]bool{}
	for list, on := range map[string]bool{"missing": look.Settings.MissingEnabled, "cutoff": look.Settings.CutoffEnabled} {
		if !on {
			out.Seen[list] = 0
		}
	}
	if !look.Settings.MissingEnabled {
		out.Unreleased = 0
	}
	for _, list := range look.Lists {
		records, complete, err := client.wantedAll(readCtx, list)
		if err != nil || !complete {
			continue
		}
		keys[list] = wantedKeys(look.Kind, records)
		if _, off := out.Seen[list]; off {
			continue
		}
		out.Seen[list] = len(records)
		if list == "missing" {
			out.Unreleased = 0
			for _, r := range records {
				if _, _, waiting := judgeWanted(look.Kind, list, look.Settings, r, now); waiting {
					out.Unreleased++
				}
			}
		}
	}
	if len(keys) == 0 {
		return true, nil
	}
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		// The app may have been changed or removed while it was read.
		var current bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE id=? AND revision=?)", look.AppID, look.AppRevision).Scan(&current); err != nil || !current {
			return err
		}
		for list, wanted := range keys {
			if err := markWanted(ctx, tx, look.AppID, list, wanted, true); err != nil {
				return err
			}
		}
		return saveKeepSearchingSnapshot(ctx, tx, look.AppID, out, utcTimestamp(now))
	})
	if err == nil {
		a.announceKeepSearching()
	}
	return true, err
}

func (a *App) dueKeepSearchingLook(ctx context.Context, checked map[int64]time.Time, now time.Time) (*keepSearchingLook, error) {
	rows, err := a.store.reader.QueryContext(ctx, `SELECT a.id,a.revision,a.kind,a.url,a.api_key,
	 EXISTS(SELECT 1 FROM keep_searching_state t WHERE t.app_id=a.id AND t.list='missing'),EXISTS(SELECT 1 FROM keep_searching_state t WHERE t.app_id=a.id AND t.list='cutoff'),`+keepSearchingSettingsColumns+`
	 FROM keep_searching_settings s JOIN arr_apps a ON a.id=s.app_id WHERE s.enabled=1 AND a.enabled=1 AND s.run_state='idle' ORDER BY a.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var look keepSearchingLook
		var tags keepSearchingTagColumns
		var missing, cutoff bool
		if err := rows.Scan(append([]any{&look.AppID, &look.AppRevision, &look.Kind, &look.URL, &look.Key, &missing, &cutoff}, scanKeepSearchingSettings(&look.Settings, &tags)...)...); err != nil {
			return nil, err
		}
		if last, ok := checked[look.AppID]; ok && now.Sub(last) < keepSearchingRefreshEvery {
			continue
		}
		if err := tags.decodeInto(&look.Settings); err != nil {
			return nil, err
		}
		if missing || look.Settings.MissingEnabled {
			look.Lists = append(look.Lists, "missing")
		}
		if cutoff || look.Settings.CutoffEnabled {
			look.Lists = append(look.Lists, "cutoff")
		}
		return &look, nil
	}
	return nil, rows.Err()
}

// wantedKeys are the keys a list's titles may have been searched by, in
// either search mode.
func wantedKeys(kind string, records []arrWantedRecord) map[string]bool {
	keys := map[string]bool{}
	for _, r := range records {
		switch kind {
		case "radarr":
			keys[movieCandidate("", r.ID).Key] = true
		case "lidarr":
			keys[albumCandidate("", "", r.ID).Key] = true
			keys[artistCandidate(r.Artist, r.ID).Key] = true
		default:
			keys[episodeCandidate("", r.ID, 0, 0).Key] = true
			keys[seasonCandidate("", r.SeriesID, r.SeasonNumber).Key] = true
		}
	}
	return keys
}

// markWanted notes which of a list's searched titles the app still wants. A
// title wanted doesn't mention has left the list when whole is set, and is
// left as it was otherwise.
func markWanted(ctx context.Context, tx *sql.Tx, app int64, list string, wanted map[string]bool, whole bool) error {
	rows, err := tx.QueryContext(ctx, "SELECT remote_key,wanted FROM keep_searching_state WHERE app_id=? AND list=?", app, list)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for rows.Next() {
		var key string
		var was bool
		if err := rows.Scan(&key, &was); err != nil {
			rows.Close()
			return err
		}
		if is, known := wanted[key]; (known || whole) && is != was {
			changed[key] = is
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for key, is := range changed {
		if _, err := tx.ExecContext(ctx, "UPDATE keep_searching_state SET wanted=? WHERE app_id=? AND list=? AND remote_key=?", is, app, list, key); err != nil {
			return err
		}
	}
	return nil
}
