package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

// Pictures on somebody else's profile. A link says whose profile it is for,
// and every fetch checks again that the profile is open, that it shows the
// part the picture is in, and that the play isn't from a private library.

// The kinds of profile picture, by where the picture comes from.
const (
	profilePosterLibrary  = "library"  // a title in a library
	profilePosterRecorded = "recorded" // the picture kept with a play MUM recorded
	profilePosterImported = "imported" // the picture kept with an imported play
	profilePosterWatching = "watching" // the picture of a stream
)

func (a *App) profilePosterURL(session, user, kind string, id int64, now time.Time) string {
	return a.signedImageURL(profilePosterPurpose(user, kind), "/api/profiles/"+user+"/posters/"+kind, session, id, now)
}

func profilePosterPurpose(user, kind string) string { return "profile-poster|" + user + "|" + kind }

// profilePosterShown reports whether a picture belongs to something the
// person's profile may show other people.
func profilePosterShown(ctx context.Context, q queryRower, user, kind string, id int64) (bool, error) {
	var query string
	var args []any
	switch kind {
	case profilePosterLibrary:
		// A title is private if any library it is in is.
		query = ownPlayedTitleSQL + ` AND NOT EXISTS(SELECT 1 FROM media_items t JOIN media_libraries b ON b.id=t.library_id JOIN profile_private_libraries p ON p.server_id=b.server_id AND p.library_external_id=b.external_id
		 WHERE t.server_id=m.server_id AND t.external_id=m.external_id AND p.user_uuid=?)`
		args = []any{id, user, user, user, user}
	case profilePosterRecorded:
		query, args = ownPlaySQL+` AND `+recordedPlayShownSQL, []any{id, user, user, user, user}
	case profilePosterWatching:
		query, args = ownLivePlaySQL+` AND `+recordedPlayShownSQL, []any{id, user, user, user, user}
	case profilePosterImported:
		query, args = ownImportedPlaysSQL+` AND i.rowid=? AND `+importedPlayShownSQL, []any{user, id, user, user}
	default:
		return false, nil
	}
	var shown bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS(`+query+`)`, args...).Scan(&shown)
	return shown, err
}

// profilePosterReader lets anyone who is signed in see a picture for as long
// as the profile shows it.
func profilePosterReader(user, kind string, id int64) posterReader {
	return func(ctx context.Context, tx *sql.Tx, actor string) error {
		if _, err := loadPrincipal(ctx, tx, actor); err != nil {
			return ErrForbidden
		}
		enabled, err := profilesEnabled(ctx, tx)
		if err != nil {
			return err
		}
		if !enabled {
			return ErrForbidden
		}
		profile, err := readSharedProfile(ctx, tx, user)
		if errors.Is(err, errProfileUnavailable) {
			return ErrForbidden
		}
		if err != nil {
			return err
		}
		open := profile.Sections.RecentlyWatched || profile.Sections.MostWatched
		if kind == profilePosterWatching {
			open = profile.Sections.WatchingNow
		}
		if !open {
			return ErrForbidden
		}
		shown, err := profilePosterShown(ctx, tx, user, kind, id)
		if err == nil && !shown {
			err = ErrForbidden
		}
		return err
	}
}

// profilePoster serves GET /api/profiles/{user}/posters/{kind}/{item}.
func (a *App) profilePoster(w http.ResponseWriter, r *http.Request) {
	user, kind := r.PathValue("user"), r.PathValue("kind")
	var purpose string
	var read func(context.Context, string, int64, posterReader) (catalogueImageSource, error)
	switch kind {
	case profilePosterLibrary:
		purpose, read = itemImagePurpose, a.readCatalogueImageSourceFor
	case profilePosterRecorded:
		purpose, read = activityHistoryPosterPurpose, a.readActivityHistoryImageSourceFor
	case profilePosterImported:
		purpose, read = importedHistoryPosterPurpose, a.readImportedHistoryImageSourceFor
	case profilePosterWatching:
		purpose, read = "activity-poster", a.readActivityPosterSourceFor
	default:
		fail(w, 403, "IMAGE_LINK_INVALID", "This image link is invalid or expired")
		return
	}
	a.servePicture(w, r, "item", profilePosterPurpose(user, kind), purpose, func(ctx context.Context, session string, id int64) (catalogueImageSource, error) {
		return read(ctx, session, id, profilePosterReader(user, kind, id))
	}, func(ctx context.Context, p *serverConnection, s catalogueImageSource) (string, []byte, error) {
		return p.catalogueImage(ctx, s.External, s.Tag)
	})
}
