package main

import (
	"context"
	"slices"
	"time"
)

type notificationSignal struct {
	broadcast, private, inbox int64
	admin, viewIssues         bool
}

// notificationSignal reads the counters that change when the actor's inbox
// can change. Shared notices only concern administrators.
func (s *Store) notificationSignal(ctx context.Context, actor string, admin bool) (notificationSignal, error) {
	var signal notificationSignal
	err := s.reader.QueryRowContext(ctx, `SELECT
 CASE WHEN ? THEN coalesce((SELECT revision FROM admin_notification_signals WHERE scope='administrators'),0) ELSE 0 END,
 coalesce((SELECT revision FROM admin_notification_signals WHERE scope=?),0),
 coalesce((SELECT revision FROM admin_notification_inboxes WHERE user_uuid=?),1)`, admin, actor, actor).Scan(&signal.broadcast, &signal.private, &signal.inbox)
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
	// Request managers share the administrators' request notices.
	shared := p.Admin
	if !shared {
		if shared, err = isRequestManager(ctx, h.store.reader, c.owner); err != nil {
			return false
		}
	}
	signal, err := h.store.notificationSignal(ctx, c.owner, shared)
	if err != nil {
		return false
	} // Close/reconnect rather than silently lose invalidations.
	signal.admin, signal.viewIssues = p.Admin, p.Admin || slices.Contains(p.Permissions, "view_issues")
	if signal == *last && epoch == *generation {
		return true
	}
	*last, *generation = signal, epoch
	return h.deliver(c, map[string]any{"type": "event", "event": map[string]any{
		"channel": channel, "type": "NotificationInvalidated", "payload": map[string]string{"actor_uuid": c.owner}, "timestamp": utcTimestamp(time.Now()),
	}})
}
