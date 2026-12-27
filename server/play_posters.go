package main

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// The one poster link for a play, used wherever plays are shown (activity
// statistics, history tables, recent and last plays). The title's poster from
// the library catalogue comes first: it is the one the library pages show and
// stays current when the server replaces its artwork or the item. A title not
// catalogued yet, or catalogued without a poster, falls back to the poster
// reference stored with the play; with neither there is no poster. Every link
// is signed for the session and rechecked by its image route on each fetch.

// playPoster is what a play knows about its poster.
type playPoster struct {
	server       int64
	item, parent string // the played item and its show or album (server IDs)
	art          string // the item the play's stored poster came from
	row          int64  // the play's row, for its stored poster
	imported     bool   // the row is an imported play rather than MUM's
	stored       bool   // the play kept a poster reference
	player       string // set to sign for this member, who sees only titles they played
	profile      string // set for the people who see this person's profile
}

func (a *App) playPosterURL(ctx context.Context, tx *sql.Tx, session string, p playPoster, now time.Time) (string, error) {
	if p.server != 0 {
		link, err := readServerPlayLink(ctx, tx, p.server, &serverAccountPlay{item: p.item, parent: p.parent, poster: p.art})
		if err != nil {
			return "", err
		}
		if link != nil {
			var thumb bool
			err := tx.QueryRowContext(ctx, `SELECT coalesce(thumb_path,'')<>'' FROM media_items WHERE id=?`, link.Media).Scan(&thumb)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return "", err
			}
			if thumb && p.profile != "" {
				if thumb, err = profilePosterShown(ctx, tx, p.profile, profilePosterLibrary, link.Media); err != nil {
					return "", err
				}
				if thumb {
					return a.profilePosterURL(session, p.profile, profilePosterLibrary, link.Media, now), nil
				}
			}
			if thumb && p.player != "" {
				err := checkPosterReader(ctx, tx, p.player, ownPlayedTitleSQL, link.Media, p.player, p.player, p.player)
				if err != nil && !errors.Is(err, ErrForbidden) {
					return "", err
				}
				thumb = err == nil
			}
			if thumb {
				return a.catalogueImageURL(session, link.Media, now), nil
			}
		}
	}
	if p.stored && p.art == "" {
		if a.diskImages == nil {
			return "", nil
		}
		external := p.parent
		if external == "" {
			external = p.item
		}
		if external == "" {
			return "", nil
		}
		var provider, namespace string
		var revision int64
		var enabled bool
		err := tx.QueryRowContext(ctx, `SELECT s.service_type,s.config_revision,s.cache_images,c.namespace FROM media_servers s JOIN image_cache_server_identity c ON c.server_id=s.id WHERE s.id=?`, p.server).Scan(&provider, &revision, &enabled, &namespace)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		if !enabled || !a.diskImages.hasMedia(p.server, revision, mediaCacheIdentity(provider, external, namespace)) {
			return "", nil
		}
	}
	switch {
	case !p.stored:
		return "", nil
	case p.profile != "" && p.imported:
		return a.profilePosterURL(session, p.profile, profilePosterImported, p.row, now), nil
	case p.profile != "":
		return a.profilePosterURL(session, p.profile, profilePosterRecorded, p.row, now), nil
	case p.imported:
		return a.signedImageURL(importedHistoryPosterPurpose, "/api/activity/imported-history-images", session, p.row, now), nil
	default:
		return a.signedImageURL(activityHistoryPosterPurpose, "/api/activity/history-images", session, p.row, now), nil
	}
}
