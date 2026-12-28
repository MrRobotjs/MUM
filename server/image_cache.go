package main

import (
	"container/list"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sync"
	"time"
)

const imageSlotWait = 3 * time.Second

var errImageProxyBusy = errors.New("image proxy busy")

// Keys contain only validated source identifiers, never provider credentials.
type imageCacheKey struct {
	server, revision  int64
	purpose, external string
}
type cachedImage struct {
	key     imageCacheKey
	kind    string
	body    []byte
	expires time.Time
}
type imageFetchCall struct {
	done chan struct{}
	kind string
	body []byte
	err  error
}
type imageCache struct {
	mu          sync.Mutex
	entries     map[imageCacheKey]*list.Element
	order       list.List
	inflight    map[imageCacheKey]*imageFetchCall
	versions    map[int64]uint64
	global      uint64
	size, limit int
	ttl         time.Duration
	// sweep runs while images are held, so expired ones don't stay in memory
	// until someone asks for them.
	sweep *time.Timer
}

func (c *imageCache) generation(server int64) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.versions[server] + c.global
}
func (c *imageCache) remove(e *list.Element) {
	entry := e.Value.(*cachedImage)
	delete(c.entries, entry.key)
	c.size -= len(entry.body)
	c.order.Remove(e)
}
func (c *imageCache) get(key imageCacheKey, now time.Time) (string, []byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[key]
	if e == nil {
		return "", nil, false
	}
	entry := e.Value.(*cachedImage)
	if !now.Before(entry.expires) {
		c.remove(e)
		return "", nil, false
	}
	c.order.MoveToFront(e)
	return entry.kind, entry.body, true
}
func (c *imageCache) putLocked(key imageCacheKey, kind string, body []byte, now time.Time, version uint64) {
	if c.limit <= 0 || c.ttl <= 0 || len(body) == 0 || len(body) > c.limit || c.versions[key.server]+c.global != version {
		return
	}
	if c.entries == nil {
		c.entries = make(map[imageCacheKey]*list.Element)
	}
	if old := c.entries[key]; old != nil {
		c.remove(old)
	}
	for c.size+len(body) > c.limit {
		c.remove(c.order.Back())
	}
	entry := &cachedImage{key: key, kind: kind, body: append([]byte(nil), body...), expires: now.Add(c.ttl)}
	c.entries[key] = c.order.PushFront(entry)
	c.size += len(body)
	if c.sweep == nil {
		c.sweep = time.AfterFunc(c.ttl, c.dropExpired)
	}
}

func (c *imageCache) dropExpired() {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for e := c.order.Front(); e != nil; {
		next := e.Next()
		if !now.Before(e.Value.(*cachedImage).expires) {
			c.remove(e)
		}
		e = next
	}
	c.sweep = nil
	if len(c.entries) > 0 {
		c.sweep = time.AfterFunc(c.ttl, c.dropExpired)
	}
}
func (c *imageCache) put(key imageCacheKey, kind string, body []byte, now time.Time, version uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.putLocked(key, kind, body, now, version)
}

// coalesce shares one upstream image fetch across concurrent requests for the
// same cache key so duplicate requests do not consume extra proxy slots.
func (c *imageCache) coalesce(ctx context.Context, key imageCacheKey, now time.Time, load func(context.Context) (string, []byte, error)) (string, []byte, error) {
	c.mu.Lock()
	if e := c.entries[key]; e != nil {
		entry := e.Value.(*cachedImage)
		if now.Before(entry.expires) {
			c.order.MoveToFront(e)
			kind, body := entry.kind, entry.body
			c.mu.Unlock()
			return kind, body, nil
		}
		c.remove(e)
	}
	call := c.inflight[key]
	if call == nil {
		if c.inflight == nil {
			c.inflight = make(map[imageCacheKey]*imageFetchCall)
		}
		version := c.versions[key.server] + c.global
		call = &imageFetchCall{done: make(chan struct{})}
		c.inflight[key] = call
		go func() {
			fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second+imageSlotWait)
			defer cancel()
			kind, body, err := load(fetchCtx)
			c.mu.Lock()
			if err == nil {
				c.putLocked(key, kind, body, time.Now(), version)
			}
			delete(c.inflight, key)
			c.mu.Unlock()
			call.kind, call.body, call.err = kind, body, err
			close(call.done)
		}()
	}
	c.mu.Unlock()
	select {
	case <-call.done:
		return call.kind, call.body, call.err
	case <-ctx.Done():
		return "", nil, ctx.Err()
	}
}

func (a *App) acquireImageSlot(ctx context.Context, wait time.Duration) (func(), error) {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case a.imageSlots <- struct{}{}:
		return func() { <-a.imageSlots }, nil
	case <-timer.C:
		return nil, errImageProxyBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (c *imageCache) clear(server int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.versions == nil {
		c.versions = make(map[int64]uint64)
	}
	if server == 0 {
		c.global++
	} else {
		c.versions[server]++
	}
	for e := c.order.Back(); e != nil; {
		prev := e.Prev()
		if server == 0 || e.Value.(*cachedImage).key.server == server {
			c.remove(e)
		}
		e = prev
	}
}

func (a *App) imageCacheEnabled(ctx context.Context, server int64) (bool, error) {
	if server <= 0 {
		return false, nil
	}
	var enabled bool
	err := a.store.reader.QueryRowContext(ctx, `SELECT cache_images FROM media_servers WHERE id=?`, server).Scan(&enabled)
	return enabled, err
}

func (a *App) clearServerImageCache(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "system_settings")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "system_settings"); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, actor.UUID, "system_settings"); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM media_servers WHERE id=?)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return auditAction(r.Context(), tx, actor.UUID, "server.image_cache.clear")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	if a.diskImages == nil {
		fail(w, 503, "IMAGE_CACHE_UNAVAILABLE", "The disk image cache is unavailable")
		return
	}
	a.imageCache.clear(id)
	if err := a.diskImages.clear(id); err != nil {
		domainError(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]bool{"cleared": true})
}
