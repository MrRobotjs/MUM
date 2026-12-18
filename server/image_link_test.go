package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Live stream updates re-read the same pictures; their links must not change
// within a step, or the browser reloads them and the posters flicker.
func TestImageLinksStayStableBetweenUpdates(t *testing.T) {
	a, _ := testApp(t)
	start := time.Unix(1_800_000_000, 0).Truncate(imageLinkStep)
	first := a.signedImageURL("activity-poster", "/api/activity/images", "session", 7, start.Add(time.Second))
	if again := a.signedImageURL("activity-poster", "/api/activity/images", "session", 7, start.Add(imageLinkStep-time.Second)); again != first {
		t.Fatalf("link changed within a step: %s then %s", first, again)
	}
	if next := a.signedImageURL("activity-poster", "/api/activity/images", "session", 7, start.Add(imageLinkStep)); next == first {
		t.Fatal("link never rotates")
	}
	for _, offset := range []time.Duration{0, time.Second, imageLinkStep - time.Second} {
		now := start.Add(offset)
		left := time.Unix(imageLinkExpiry(now), 0).Sub(now)
		if left < catalogueImageTTL || left > catalogueImageTTL+imageLinkStep {
			t.Fatalf("link valid for %s at offset %s", left, offset)
		}
	}
}

func TestDiscoverImageCoalescesAndQueuesBursts(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	p, err := s.Authenticate(t.Context(), owner)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.issueSession(t.Context(), p.UUID, false)
	if err != nil {
		t.Fatal(err)
	}
	var sessionID string
	if err := s.reader.QueryRowContext(t.Context(), "SELECT session_id FROM session_access_tokens WHERE token_hash=?", tokenHash(sess.Access)).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(30 * time.Millisecond)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg-" + r.URL.Path))
	}))
	defer upstream.Close()
	a.tmdb.images["tmdb"] = upstream.URL
	a.imageSlots = make(chan struct{}, 2)

	// Duplicate concurrent requests for the same poster share one upstream fetch.
	const duplicates = 6
	var wg sync.WaitGroup
	codes := make([]int, duplicates)
	link := *a.discoverImageURL(sessionID, "tmdb/w342/same.jpg", time.Now())
	for i := range duplicates {
		wg.Go(func() {
			codes[i] = apiRequest(a, "GET", link, "", nil, nil).Code
		})
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("duplicate request %d returned %d", i, code)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced upstream fetch, got %d", got)
	}

	// Bursts larger than imageSlots wait for a slot instead of immediately returning 503.
	const burst = 6
	burstCodes := make([]int, burst)
	for i := range burst {
		url := *a.discoverImageURL(sessionID, fmt.Sprintf("tmdb/w342/poster-%d.jpg", i), time.Now())
		wg.Go(func() {
			burstCodes[i] = apiRequest(a, "GET", url, "", nil, nil).Code
		})
	}
	wg.Wait()
	for i, code := range burstCodes {
		if code != http.StatusOK {
			t.Fatalf("burst request %d returned %d", i, code)
		}
	}
}

// TMDB artwork is kept in the disk image cache, so a restart serves it
// without asking TMDB again, and clearing the cache removes it.
func TestDiscoverImagesAreKeptOnDisk(t *testing.T) {
	a, s := testApp(t)
	owner, _ := bootstrapOwner(t, a)
	p, err := s.Authenticate(t.Context(), owner)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.issueSession(t.Context(), p.UUID, false)
	if err != nil {
		t.Fatal(err)
	}
	var sessionID string
	if err := s.reader.QueryRowContext(t.Context(), "SELECT session_id FROM session_access_tokens WHERE token_hash=?", tokenHash(sess.Access)).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg-" + r.URL.Path))
	}))
	defer upstream.Close()
	a.tmdb.images["tmdb"] = upstream.URL
	link := *a.discoverImageURL(sessionID, "tmdb/w342/kept.jpg", time.Now())
	if w := apiRequest(a, "GET", link, "", nil, nil); w.Code != 200 || w.Body.String() != "jpeg-/w342/kept.jpg" {
		t.Fatal(w.Code, w.Body.String())
	}

	// A restart: the memory cache is empty and the disk cache is read again.
	a.imageCache.clear(0)
	if a.diskImages, err = openDiskImageCache(s.dataDir); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "GET", link, "", nil, nil); w.Code != 200 || w.Body.String() != "jpeg-/w342/kept.jpg" || hits.Load() != 1 {
		t.Fatal("disk cache missed", w.Code, hits.Load())
	}
	if total, _ := a.diskImages.usage(); total == 0 {
		t.Fatal("no disk usage counted for TMDB artwork")
	}

	a.imageCache.clear(0)
	if err := a.diskImages.clear(0); err != nil {
		t.Fatal(err)
	}
	if w := apiRequest(a, "GET", link, "", nil, nil); w.Code != 200 || hits.Load() != 2 {
		t.Fatal("cleared cache still served the picture", w.Code, hits.Load())
	}
}
