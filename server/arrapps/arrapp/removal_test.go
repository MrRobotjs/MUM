package arrapp_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"app/server/arrapps/arrapp"
	"app/server/arrapps/lidarr"
	"app/server/arrapps/radarr"
	"app/server/arrapps/sonarr"
)

type removalFixture struct {
	def                          arrapp.Definition
	want                         arrapp.Request
	readPath, record             string
	writeMethod, writePath, body string
}

func (f removalFixture) run(t *testing.T, status int, reply string, writes int32, expected error) {
	t.Helper()
	var reads, count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.RequestURI == f.def.APIPath+f.readPath {
			reads.Add(1)
			_, _ = io.WriteString(w, f.record)
			return
		}
		count.Add(1)
		if r.Method != f.writeMethod || r.RequestURI != f.def.APIPath+f.writePath {
			t.Errorf("unexpected %s %s", r.Method, r.RequestURI)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != f.body {
			t.Errorf("unexpected body %s, err %v", body, err)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	defer server.Close()
	client, err := arrapp.NewClient(f.def, arrapp.Config{URL: server.URL, Key: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	var remove func(context.Context, int64, arrapp.Request, func() error) error
	switch f.def.ID {
	case "radarr":
		remove = (&radarr.App{Client: client}).RemoveRequestedMedia
	case "lidarr":
		remove = (&lidarr.App{Client: client}).RemoveRequestedMedia
	case "sonarr":
		remove = (&sonarr.App{Client: client}).RemoveRequestedMedia
	}
	if writes > 0 {
		deny := func() error {
			if reads.Load() != 1 || count.Load() != 0 {
				t.Fatal("expected revalidation after reading the title and before writing")
			}
			return context.Canceled
		}
		if err := remove(t.Context(), 7, f.want, deny); err != context.Canceled || count.Load() != 0 {
			t.Fatalf("failed revalidation returned %v with %d writes", err, count.Load())
		}
	}
	if err := remove(t.Context(), 7, f.want, func() error { return nil }); err != expected || count.Load() != writes {
		t.Errorf("%s got error %v and %d writes, want %v and %d writes", f.def.ID, err, count.Load(), expected, writes)
	}
}

func TestRemoveRequestedMovie(t *testing.T) {
	movie := removalFixture{
		def: radarr.Definition, want: arrapp.Request{TMDBID: 13},
		readPath: "/movie/7", record: `{"id":7,"tmdbId":13,"hasFile":false}`,
		writeMethod: "DELETE", writePath: "/movie/7?addImportExclusion=false&deleteFiles=false",
	}
	movie.run(t, 200, "", 1, nil)
	for _, record := range []string{
		`{"id":8,"tmdbId":13,"hasFile":false}`,
		`{"id":7,"tmdbId":14,"hasFile":false}`,
		`{"id":7,"tmdbId":13}`,
		`{"id":7,"tmdbId":13,"hasFile":true}`,
		`{"id":7,"tmdbId":13,"hasFile":false,"movieFileId":18}`,
	} {
		movie.record = record
		movie.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	}
	movie.record = `{"id":7`
	movie.run(t, 200, "", 0, arrapp.ErrMalformed)
}

func TestRemoveRequestedAlbum(t *testing.T) {
	album := removalFixture{
		def: lidarr.Definition, want: arrapp.Request{AlbumID: "group"},
		readPath: "/album/7", record: `{"id":7,"foreignAlbumId":"group","monitored":true,"artist":{"id":9},"statistics":{"trackFileCount":0}}`,
		writeMethod: "PUT", writePath: "/album/monitor", body: `{"albumIds":[7],"monitored":false}`,
	}
	album.run(t, 204, "", 1, nil)
	album.run(t, 502, "upstream failure", 1, arrapp.ErrRemovalUncertain)
	album.run(t, 200, "<html>", 1, arrapp.ErrRemovalUncertain)
	album.want.AlbumID = "other"
	album.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	album.want.AlbumID = "group"
	album.record = strings.Replace(album.record, `"trackFileCount":0`, `"trackFileCount":1`, 1)
	album.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	album.record = strings.Replace(album.record, "trackFileCount", "trackCount", 1)
	album.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
}

func TestRemoveRequestedSeasons(t *testing.T) {
	const series = `{"id":7,"monitored":true,"seasons":[{"monitored":true,"seasonNumber":1,"statistics":{"episodeFileCount":4}},{"monitored":true,"seasonNumber":2,"statistics":{"episodeFileCount":0}}],"tags":[5],"tvdbId":33}`
	show := removalFixture{
		def: sonarr.Definition, want: arrapp.Request{TVDBID: 33, Seasons: []int{2}},
		readPath: "/series/7", record: series, writeMethod: "PUT", writePath: "/series/7",
		body: strings.Replace(series, `true,"seasonNumber":2`, `false,"seasonNumber":2`, 1),
	}
	show.run(t, 200, `{}`, 1, nil)
	show.want.TVDBID = 34
	show.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	show.want.TVDBID = 33
	show.want.TMDBID = 14
	show.record = strings.Replace(series, `"tvdbId":33`, `"tvdbId":33,"tmdbId":15`, 1)
	show.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	show.record = series
	for _, seasons := range [][]int{nil, {2, 1}, {2, 3}, {2, 2}} {
		show.want.Seasons = seasons
		show.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	}
	show.want.Seasons = []int{2}
	show.record = show.body
	show.run(t, 200, "", 0, nil)
	show.record = strings.ReplaceAll(series, "episodeFileCount", "episodeCount")
	show.run(t, 200, "", 0, arrapp.ErrRemovalUnsafe)
	show.record = strings.Replace(series, `"seasonNumber":1`, `"seasonNumber":2`, 1)
	show.run(t, 200, "", 0, arrapp.ErrMalformed)
}
