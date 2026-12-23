package main

import (
	"context"
	"time"
)

type notificationSignal struct {
	broadcast, private, inbox                                        int64
	admin, viewIssues, reviewRequests, reviewIssues, revealReporters bool
}

// notificationSignal reads the counters that change when the actor's inbox
// can change. Shared notices include request and issue updates.
func (s *Store) notificationSignal(ctx context.Context, actor string, shared bool) (notificationSignal, error) {
	var signal notificationSignal
	err := s.reader.QueryRowContext(ctx, `SELECT
 CASE WHEN ? THEN coalesce((SELECT revision FROM admin_notification_signals WHERE scope='administrators'),0) ELSE 0 END,
 coalesce((SELECT revision FROM admin_notification_signals WHERE scope=?),0),
 coalesce((SELECT revision FROM admin_notification_inboxes WHERE user_uuid=?),1)`, shared, actor, actor).Scan(&signal.broadcast, &signal.private, &signal.inbox)
	return signal, err
}

// Only committed counters are observed through the query-only pool. Socket I/O
// never runs inside a writer transaction. A subscription always gets a fresh hint.
func (h *realtimeHub) notificationUpdate(ctx context.Context, c *liveClient, last *notificationSignal, generation *uint64) bool {
	channel := "notifications." + c.owner
	c.mu.RLock()
	subscribed, epoch := c.channels[channel], c.notificationGeneration
	c.mu.RUnlock()
	if !subscribed {
		return true
	}
	p, err := h.store.Authenticate(ctx, c.accessToken())
	if err != nil {
		return false
	}
	if !h.canSubscribe(ctx, p, channel) {
		return false
	}
	// Losing one shared inbox must refresh the list even when the other
	// still uses the same broadcast counter.
	review, moderate := p.can("review_requests"), p.can("review_issues")
	signal, err := h.store.notificationSignal(ctx, c.owner, review || moderate)
	if err != nil {
		return false
	} // Close/reconnect rather than silently lose invalidations.
	signal.reviewRequests, signal.reviewIssues = review, moderate
	signal.revealReporters = p.can("reveal_anonymous_reporters")
	signal.admin, signal.viewIssues = p.Admin, p.can("view_issues")
	if signal == *last && epoch == *generation {
		return true
	}
	*last, *generation = signal, epoch
	return h.deliver(c, map[string]any{"type": "event", "event": map[string]any{
		"channel": channel, "type": "NotificationInvalidated", "payload": map[string]string{"actor_uuid": c.owner}, "timestamp": utcTimestamp(time.Now()),
	}})
}
