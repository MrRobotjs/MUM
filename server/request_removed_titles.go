package main

import (
	"context"
	"database/sql"
	"time"
)

// A sent request's title can be removed in its Arr app afterwards, and then
// nothing gets it any more. Once the app says so, the request fails, so
// somebody can retry or decline it. A title that was removed and added again
// has a new ID there, and the request follows that one instead.

// stillSentSQL is true while request r is still the one an arrivalCheck was
// read for: sent to the same app, with the same title ID, and not being
// removed by its own deletion. It takes stillSent's arguments.
const stillSentSQL = `r.status='processing' AND EXISTS(SELECT 1 FROM request_handoffs h JOIN arr_apps s ON s.id=h.app_id
 WHERE h.request_id=r.id AND h.stage='done' AND h.remote_id=? AND s.kind=? AND s.url=? AND s.api_key=? AND s.enabled=1)
 AND NOT EXISTS(SELECT 1 FROM request_removals d WHERE d.request_id=r.id)`

func (c arrivalCheck) stillSent(args ...any) []any {
	return append(args, c.RequestID, c.RemoteID, c.Kind, c.URL, c.Key)
}

// followNewTitle points a request at the ID its title has now. MUM didn't add
// that one, so deleting the request leaves it in the app.
func followNewTitle(ctx context.Context, tx *sql.Tx, c arrivalCheck, now time.Time) error {
	_, err := tx.ExecContext(ctx, `UPDATE request_handoffs SET remote_id=?,added_by_request=0,updated_at=?
	 WHERE request_id=(SELECT r.id FROM media_requests r WHERE r.id=? AND `+stillSentSQL+`)`, c.stillSent(c.NewID, utcTimestamp(now))...)
	return err
}

// failRemovedTitles fails the requests whose titles are gone from their app.
// It runs after everything that completes requests, so one a library has
// completes instead. A retry starts over and adds the title again.
func (a *App) failRemovedTitles(ctx context.Context, removed []arrivalCheck, now time.Time) error {
	if len(removed) == 0 {
		return nil
	}
	stamp := utcTimestamp(now)
	return a.store.write(ctx, func(tx *sql.Tx) error {
		for _, c := range removed {
			result, err := tx.ExecContext(ctx, `UPDATE media_requests AS r SET status='failed',failure_code=?,revision=revision+1,updated_at=? WHERE r.id=? AND `+stillSentSQL,
				c.stillSent(handoffRemoved, stamp)...)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n == 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx, "UPDATE request_handoffs SET stage='queued',remote_id=NULL,added_by_request=0,arr_ready_at=NULL,next_attempt_at=NULL,updated_at=? WHERE request_id=?", stamp, c.RequestID); err != nil {
				return err
			}
			if err := notifyAdministrators(ctx, tx, c.RequestID, noticeRequestFailed); err != nil {
				return err
			}
		}
		return nil
	})
}
