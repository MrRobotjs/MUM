package main

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

// tmdbBackdropURL is the signed address of TMDB's wide picture for an item
// whose own server has none, or "" when TMDB has none either or can't be
// asked. The item is found by the TMDB, IMDb or TVDB ID its last sync saved.
// TMDB is asked only while Discover is on.
func (a *App) tmdbBackdropURL(ctx context.Context, session string, item int64) string {
	kind, ids, err := a.readBackdropIDs(ctx, item)
	if err != nil || kind == "" {
		return ""
	}
	numbers := []titleNumber{}
	if ids.TMDB != nil {
		numbers = append(numbers, titleNumber{source: "tmdb", id: strconv.FormatInt(*ids.TMDB, 10)})
	}
	if ids.IMDb != nil {
		numbers = append(numbers, titleNumber{source: "imdb", id: *ids.IMDb})
	}
	if ids.TVDB != nil {
		numbers = append(numbers, titleNumber{source: "tvdb", id: strconv.FormatInt(*ids.TVDB, 10)})
	}
	for _, number := range numbers {
		titles, err := a.titlesByNumber(ctx, number, kind)
		if err != nil {
			return ""
		}
		if len(titles) == 0 {
			continue
		}
		details, err := a.tmdbTitleDetails(ctx, kind, titles[0].TMDBID)
		if err != nil {
			return ""
		}
		if link := a.discoverImageURL(session, details.backdrop, time.Now()); link != nil {
			return *link
		}
		return ""
	}
	return ""
}

// readBackdropIDs reads what TMDB needs to find an item. kind is movie or tv,
// or empty for anything TMDB doesn't list and while Discover is off.
func (a *App) readBackdropIDs(ctx context.Context, item int64) (kind string, ids catalogueExternalIDs, err error) {
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", ids, err
	}
	defer tx.Rollback()
	discover, err := readDiscoverSettings(ctx, tx)
	if err != nil || !discover.Enabled {
		return "", ids, err
	}
	err = tx.QueryRowContext(ctx, `SELECT CASE WHEN item_type='movie' THEN 'movie' WHEN item_type IN ('show','series') THEN 'tv' ELSE '' END FROM media_items WHERE id=?`, item).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil || kind == "" {
		return "", ids, err
	}
	ids, err = readItemExternalIDs(ctx, tx, item)
	return kind, ids, err
}
