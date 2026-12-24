package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestImageCacheLetsGoOfExpiredImages(t *testing.T) {
	cache := imageCache{limit: 100, ttl: 20 * time.Millisecond}
	key := imageCacheKey{server: 1, purpose: "poster", external: "1"}
	held := func() int {
		cache.mu.Lock()
		defer cache.mu.Unlock()
		return cache.size
	}
	// The second round shows that it keeps working once it has been empty.
	for range 2 {
		cache.put(key, "image/png", []byte("abc"), time.Now(), 0)
		deadline := time.Now().Add(5 * time.Second)
		for held() > 0 {
			if time.Now().After(deadline) {
				t.Fatal("an expired image nobody asked for again was kept")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func TestTMDBCacheIsBoundedBySize(t *testing.T) {
	c := newTMDBClient("")
	now := time.Now()
	const each = 1 << 20
	for i := range 40 {
		c.store(strconv.Itoa(i), make([]byte, each), time.Hour, now)
	}
	if c.size > tmdbCacheBytes || c.size != c.order.Len()*each || len(c.entries) != c.order.Len() {
		t.Fatal("size", c.size, "answers", c.order.Len(), "keys", len(c.entries))
	}
	if _, ok := c.cached("39", now); !ok {
		t.Fatal("the newest answer was dropped")
	}
	if _, ok := c.cached("0", now); ok {
		t.Fatal("the oldest answer was kept")
	}
	// Replacing and expiring an answer both give its space back.
	c.store("39", make([]byte, 10), time.Hour, now)
	before := c.size
	c.cached("39", now.Add(2*time.Hour))
	if c.size != before-10 {
		t.Fatal("size", c.size, "before", before)
	}
}

// Listing the cached images at startup must not read the pictures.
func TestDiskImageCacheOpensWithoutReadingPictures(t *testing.T) {
	dir := t.TempDir()
	c, err := openDiskImageCache(dir)
	if err != nil {
		t.Fatal(err)
	}
	const pictures, size = 8, 4 << 20
	for i := range pictures {
		key := imageCacheKey{server: 1, purpose: "poster", external: strconv.Itoa(i)}
		if err := c.put(key, "plex", "Home", "image/png", bytes.Repeat([]byte("x"), size), time.Now(), diskCachePolicy{sharedBytes: 1 << 30}, 0); err != nil {
			t.Fatal(err)
		}
	}
	// A file that stops after its header has no picture and is removed.
	empty := ""
	for _, e := range c.entries {
		empty = filepath.Join(dir, e.path)
		break
	}
	body, err := os.ReadFile(empty)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, body[:bytes.IndexByte(body, '\n')+1], 0600); err != nil {
		t.Fatal(err)
	}
	result := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if c, err = openDiskImageCache(dir); err != nil {
				b.Fatal(err)
			}
		}
	})
	if got := result.AllocedBytesPerOp(); got > size {
		t.Fatalf("opening %d pictures allocated %d bytes", pictures, got)
	}
	if len(c.entries) != pictures-1 {
		t.Fatal("entries", len(c.entries))
	}
	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Fatal("a file without a picture was kept", err)
	}
}
