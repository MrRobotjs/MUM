package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// A library can be synced on its own from a server's Libraries page. The sync
// runs in the background as the server's libraries refresh limited to the
// chosen libraries, so it never overlaps another refresh of that server and
// shows its progress in the Activity menu and its log in Scheduled Tasks. It
// leaves the schedule's next run where it was. Requests wait in memory until
// the libraries refresh worker can take them; after a restart they are gone
// and the library can be synced again.

var (
	errChildrenUnsupported = errors.New("no episodes or tracks to sync")
	errServerInactive      = errors.New("server inactive")
)

type requestedLibrary struct {
	External string
	// Children: also read every show's episodes or album's tracks.
	Children bool
}

type libraryRequest struct {
	libraries map[int64]requestedLibrary
	first     time.Time
}

type libraryRequestBoard struct {
	mu      sync.Mutex
	queued  map[int64]*libraryRequest
	running map[int64][]int64 // per server, the libraries its current requested run reads
}

// libraryChildCatalogue returns the episodes or tracks a library's shows or
// albums have, when the server's module reads them.
func libraryChildCatalogue(provider, libraryKind string) (childCatalogue, bool) {
	kind := strings.ToLower(libraryKind)
	var c childCatalogue
	switch {
	case strings.Contains(kind, "show") || strings.Contains(kind, "tv") || strings.Contains(kind, "series") || kind == "podcast":
		c = episodeChildren
	case kind == "artist" || strings.Contains(kind, "music"):
		c = trackChildren
	case slices.Contains([]string{"comic", "manga", "book", "light_novel", "image", "mixed"}, kind):
		// Book libraries' series hold books where the server reads them; an
		// audiobook library's "book" type has none, so its server reads none.
		c = bookChildren
	default:
		return childCatalogue{}, false
	}
	return c, childCatalogueSupported(provider, c)
}

func (a *App) startLibraryRefresh(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "sync_libraries")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "library")
	if !ok {
		return
	}
	var input struct {
		Include *bool `json:"include_episodes_and_tracks"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Include == nil {
		fail(w, 400, "INVALID_REFRESH_REQUEST", "Say whether to include TV episodes and music tracks")
		return
	}
	var library catalogueLibrary
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, p.UUID, bearer(r)); err != nil {
			return err
		}
		if err := requirePermission(r.Context(), tx, p.UUID, "sync_libraries"); err != nil {
			return err
		}
		var err error
		if library, err = loadCatalogueLibrary(r.Context(), tx, id); err != nil {
			return err
		}
		if !catalogueLibrarySupported(library.Provider, library.Kind, library.External) {
			return errCatalogueUnsupported
		}
		if _, ok := libraryChildCatalogue(library.Provider, library.Kind); *input.Include && !ok {
			return errChildrenUnsupported
		}
		if !library.Active {
			return errServerInactive
		}
		if a.libraryRequestRunning(library.Server, id) {
			return errRefreshRunning
		}
		details, _ := json.Marshal(map[string]any{"server_id": library.Server, "library_id": id, "include_episodes_and_tracks": *input.Include})
		_, err = tx.ExecContext(r.Context(), `INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'library.refresh.request',?,?)`, p.UUID, string(details), utcTimestamp(time.Now()))
		return err
	})
	switch {
	case err == nil:
	case errors.Is(err, errCatalogueUnsupported):
		fail(w, 409, "LIBRARY_SYNC_UNSUPPORTED", "This library's items can't be synced")
		return
	case errors.Is(err, errChildrenUnsupported):
		fail(w, 400, "CHILDREN_UNSUPPORTED", "This library has no TV episodes or music tracks to sync")
		return
	case errors.Is(err, errServerInactive):
		fail(w, 409, "SERVER_INACTIVE", "Turn the server and its media service on before syncing")
		return
	case errors.Is(err, errRefreshRunning):
		fail(w, 409, "REFRESH_RUNNING", "This library is already syncing")
		return
	default:
		domainError(w, err)
		return
	}
	a.queueLibraryRequest(library.Server, id, requestedLibrary{External: library.External, Children: *input.Include})
	a.tasksChanged()
	respond(w, 202, map[string]any{"library_id": id, "include_episodes_and_tracks": *input.Include})
}

// queueLibraryRequest adds a library to its server's waiting request. Asking
// again while it waits keeps one request, reading episodes or tracks if
// either asked for them.
func (a *App) queueLibraryRequest(server, library int64, want requestedLibrary) {
	b := &a.libraryRequests
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.queued == nil {
		b.queued = map[int64]*libraryRequest{}
	}
	q := b.queued[server]
	if q == nil {
		q = &libraryRequest{libraries: map[int64]requestedLibrary{}, first: time.Now()}
		b.queued[server] = q
	}
	if had, ok := q.libraries[library]; ok {
		want.Children = want.Children || had.Children
	}
	q.libraries[library] = want
}

// takeLibraryRequest removes and returns the longest-waiting request.
func (a *App) takeLibraryRequest() (int64, *libraryRequest) {
	b := &a.libraryRequests
	b.mu.Lock()
	defer b.mu.Unlock()
	var server int64
	var oldest *libraryRequest
	for s, q := range b.queued {
		if oldest == nil || q.first.Before(oldest.first) || q.first.Equal(oldest.first) && s < server {
			server, oldest = s, q
		}
	}
	if oldest != nil {
		delete(b.queued, server)
	}
	return server, oldest
}

// putBackLibraryRequest returns a request that could not run yet, merged with
// any made meanwhile.
func (a *App) putBackLibraryRequest(server int64, q *libraryRequest) {
	b := &a.libraryRequests
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.queued == nil {
		b.queued = map[int64]*libraryRequest{}
	}
	if newer := b.queued[server]; newer != nil {
		for id, want := range newer.libraries {
			if had, ok := q.libraries[id]; ok {
				want.Children = want.Children || had.Children
			}
			q.libraries[id] = want
		}
	}
	b.queued[server] = q
}

func (a *App) setLibraryRequestRun(server int64, libraries []int64) {
	b := &a.libraryRequests
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running == nil {
		b.running = map[int64][]int64{}
	}
	if libraries == nil {
		delete(b.running, server)
		return
	}
	b.running[server] = libraries
}

func (a *App) libraryRequestRunning(server, library int64) bool {
	b := &a.libraryRequests
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Contains(b.running[server], library)
}

// libraryRequestView is what the task list shows for a server: the libraries
// waiting to sync, and those its current requested run reads (nil when no
// requested run is under way).
func (a *App) libraryRequestView(server int64) (queued, running []int64) {
	b := &a.libraryRequests
	b.mu.Lock()
	defer b.mu.Unlock()
	queued = []int64{}
	if q := b.queued[server]; q != nil {
		queued = slices.Sorted(maps.Keys(q.libraries))
	}
	if run := b.running[server]; run != nil {
		running = slices.Clone(run)
	}
	return queued, running
}

// runDueLibraryRequest runs the longest-waiting library request. It runs on
// the libraries refresh worker, between scheduled refreshes.
func (a *App) runDueLibraryRequest(parent context.Context) error {
	server, q := a.takeLibraryRequest()
	if q == nil {
		return nil
	}
	if !a.refreshLibrariesRun.TryLock() {
		a.putBackLibraryRequest(server, q)
		return nil
	}
	defer a.refreshLibrariesRun.Unlock()
	ctx, cancel := context.WithTimeout(parent, 2*time.Hour)
	defer cancel()
	claim, busy, err := a.claimLiveLibraryRefresh(ctx, server)
	if err != nil || claim == nil {
		if busy || err != nil && ctx.Err() == nil {
			a.putBackLibraryRequest(server, q)
		} else {
			// The server or its owner can't refresh now: the request is dropped.
			a.tasksChanged()
		}
		return err
	}
	claim.Requested = true
	claim.Live, claim.Children = map[string]map[string]bool{}, map[string]bool{}
	ids := slices.Sorted(maps.Keys(q.libraries))
	for _, want := range q.libraries {
		claim.Live[want.External] = nil
		claim.Children[want.External] = want.Children
	}
	a.setLibraryRequestRun(server, ids)
	defer a.setLibraryRequestRun(server, nil)
	return a.runClaimedServerRefresh(ctx, claim)
}
