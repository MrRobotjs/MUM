package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// An album's page shows who made it, the way a movie's page shows its cast:
// the credited artists, the members of a group, and the artist's other albums.
// MusicBrainz names the members, ListenBrainz the albums, and Lidarr knows
// where each one's picture is. Only the pictures are kept.

const (
	albumArtistsMax  = 5
	albumPeopleMax   = 20
	instrumentsMax   = 4
	moreAlbumsMax    = 20
	artistPhotoTime  = 12 * time.Second
	artistPhotosOnce = 4
	// variousArtists stands for an album by many, which has no artist to show.
	variousArtists = "89ad4ac3-39f7-470e-963a-56519a546377"
)

// albumArtist is an artist an album is credited to. Type is Group, Person and
// so on, and may be empty.
type albumArtist struct {
	ID, Name, Type string
}

func (d *albumDetails) addArtist(id, name, kind string) {
	name = clip(name, 300)
	if name == "" || id == variousArtists || !musicBrainzID.MatchString(id) || len(d.Artists) >= albumArtistsMax ||
		slices.ContainsFunc(d.Artists, func(a albumArtist) bool { return a.ID == id }) {
		return
	}
	d.Artists = append(d.Artists, albumArtist{ID: id, Name: name, Type: clip(kind, 40)})
}

// albumCredit is one of the artists ListenBrainz credits an album to.
type albumCredit struct {
	ID string `json:"artist_mbid"`
}

// musicArtist is an artist as MusicBrainz describes it.
type musicArtist struct {
	Type    string
	Members []bandMember
}

type bandMember struct {
	ID, Name    string
	Instruments []string
	Former      bool
}

// artist reads an artist's type and members.
func (c *musicCatalogue) artist(ctx context.Context, id string) (musicArtist, error) {
	got, err := c.answer(ctx, "artist/"+id, keepAlbum, func(ctx context.Context, out *musicAnswer) error {
		var found struct {
			Type      string `json:"type"`
			Relations []struct {
				Type       string   `json:"type"`
				Direction  string   `json:"direction"`
				Ended      bool     `json:"ended"`
				Attributes []string `json:"attributes"`
				Artist     struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"artist"`
			} `json:"relations"`
		}
		if err := c.askMusicBrainz(ctx, "/artist/"+id, url.Values{"inc": {"artist-rels"}}, musicTries, &found); err != nil {
			return err
		}
		out.artist.Type = clip(found.Type, 40)
		for _, relation := range found.Relations {
			// The other direction names the groups a person is in.
			name := clip(relation.Artist.Name, 300)
			if relation.Type != "member of band" || relation.Direction != "backward" || name == "" || !musicBrainzID.MatchString(relation.Artist.ID) {
				continue
			}
			members := out.artist.Members
			at := slices.IndexFunc(members, func(m bandMember) bool { return m.ID == relation.Artist.ID })
			if at < 0 {
				at, members = len(members), append(members, bandMember{ID: relation.Artist.ID, Name: name, Former: true})
			}
			// Someone who left and came back is listed once for each time.
			member := &members[at]
			member.Former = member.Former && relation.Ended
			for _, attribute := range relation.Attributes {
				// "original" and "founder" say when they joined, not what they play.
				if instrument := clip(attribute, 60); instrument != "" && instrument != "original" && instrument != "founder" && len(member.Instruments) < instrumentsMax && !slices.Contains(member.Instruments, instrument) {
					member.Instruments = append(member.Instruments, instrument)
				}
			}
			out.artist.Members = members
		}
		// Those still in the group come first.
		slices.SortStableFunc(out.artist.Members, func(x, y bandMember) int {
			switch {
			case x.Former == y.Former:
				return 0
			case x.Former:
				return 1
			}
			return -1
		})
		return nil
	})
	if err != nil {
		return musicArtist{}, err
	}
	return got.artist, nil
}

// albumPerson is a card in an album's Artist row.
type albumPerson struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Member is false for an artist the album is credited to.
	Member bool   `json:"member"`
	Type   string `json:"type"`
	// Instruments are what a member plays, voices included; often unknown.
	Instruments []string `json:"instruments"`
	Former      bool     `json:"former"`
	PhotoURL    *string  `json:"photo_url"`
}

// albumPeople lists an album's artists, each followed by its members. An
// artist whose members can't be read is still listed, and complete is false.
func (c *musicCatalogue) albumPeople(ctx context.Context, artists []albumArtist) (people []albumPerson, complete bool) {
	people, complete = []albumPerson{}, true
	add := func(p albumPerson) {
		if len(people) < albumPeopleMax && !slices.ContainsFunc(people, func(v albumPerson) bool { return v.ID == p.ID }) {
			people = append(people, p)
		}
	}
	for _, credited := range artists {
		known, err := c.artist(ctx, credited.ID)
		if err != nil && !errors.Is(err, errAlbumNotFound) {
			complete = false
		}
		if err == nil && known.Type != "" {
			credited.Type = known.Type
		}
		add(albumPerson{ID: credited.ID, Name: credited.Name, Type: credited.Type, Instruments: []string{}})
		for _, m := range known.Members {
			add(albumPerson{ID: m.ID, Name: m.Name, Member: true, Type: "Person", Instruments: append([]string{}, m.Instruments...), Former: m.Former})
		}
	}
	return people, complete
}

// artistPhotos is what an app that knows artists' pictures can do.
type artistPhotos interface {
	// ArtistPhoto is the address of an artist's picture, empty when it has none.
	ArtistPhoto(ctx context.Context, id string) (string, error)
}

// photoApp connects to an app that knows artists' pictures: the one that takes
// album requests, or else any that is on. Nil means there is none.
func (a *App) photoApp(ctx context.Context) (artistPhotos, error) {
	var kind, address, key string
	err := a.store.reader.QueryRowContext(ctx, "SELECT kind,url,api_key FROM arr_apps WHERE kind=? AND enabled=1 ORDER BY is_default DESC,id LIMIT 1", arrKindFor("album")).Scan(&kind, &address, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	client, err := newArrClient(kind, address, key, a.ProviderHTTP)
	if err != nil {
		return nil, err
	}
	photos, _ := client.(artistPhotos)
	return photos, nil
}

// addPhotos fills in the pictures the app knows. One it can't look up in time
// is left out and asked for again next time.
func (a *App) addPhotos(ctx context.Context, app artistPhotos, session string, people []albumPerson) {
	ctx, cancel := context.WithTimeout(ctx, artistPhotoTime)
	defer cancel()
	now := time.Now()
	turns := make(chan struct{}, artistPhotosOnce)
	var all sync.WaitGroup
	for i := range people {
		all.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			got, err := a.music.answer(ctx, "photo/"+people[i].ID, keepAlbum, func(ctx context.Context, out *musicAnswer) error {
				address, err := app.ArtistPhoto(ctx, people[i].ID)
				out.photo = remoteImage(address, "")
				return err
			})
			if err == nil {
				people[i].PhotoURL = a.discoverImageURL(session, got.photo, now)
			}
		})
	}
	all.Wait()
}

// discoverAlbumFor reads an album for one of its page's sections, answering
// itself when the caller can't see it.
func (a *App) discoverAlbumFor(w http.ResponseWriter, r *http.Request) (Principal, string, albumDetails, bool) {
	actor, session, ok := a.discoverPrincipal(w, r)
	if !ok {
		return actor, session, albumDetails{}, false
	}
	d, ok := a.albumOrFail(w, r, r.PathValue("album"))
	if !ok || actor.can("block_titles") {
		return actor, session, d, ok
	}
	var blocked bool
	if err := a.store.reader.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM request_blocklist b JOIN request_titles t ON t.id=b.title_id WHERE t.album_id=?)", d.ID).Scan(&blocked); err != nil {
		domainError(w, err)
		return actor, session, d, false
	}
	if blocked {
		fail(w, 404, "ALBUM_NOT_FOUND", "No such album")
	}
	return actor, session, d, !blocked
}

// discoverAlbumArtists serves GET /api/discover/music/{album}/artists.
func (a *App) discoverAlbumArtists(w http.ResponseWriter, r *http.Request) {
	_, session, d, ok := a.discoverAlbumFor(w, r)
	if !ok {
		return
	}
	people, complete := a.music.albumPeople(r.Context(), d.Artists)
	app, err := a.photoApp(r.Context())
	if err != nil {
		domainError(w, err)
		return
	}
	if app != nil {
		a.addPhotos(r.Context(), app, session, people)
	}
	respond(w, 200, map[string]any{"artists": people, "complete": complete})
}

// moreAlbums returns an artist's albums and EPs, the most played first. The
// list ListenBrainz gives also has others' albums the artist only plays on.
func (c *musicCatalogue) moreAlbums(ctx context.Context, artist albumArtist) ([]catalogueAlbum, error) {
	got, err := c.answer(ctx, "more/"+artist.ID, keepAlbum, func(ctx context.Context, out *musicAnswer) error {
		var found []struct {
			albumFacts
			ID     string `json:"release_group_mbid"`
			Artist struct {
				Name    string        `json:"name"`
				Artists []albumCredit `json:"artists"`
			} `json:"artist"`
		}
		if err := c.askListenBrainz(ctx, "/popularity/top-release-groups-for-artist/"+artist.ID, nil, nil, &found); err != nil {
			return errMusicUnavailable
		}
		for _, album := range found {
			credited := album.Artist.Artists
			theirs := slices.ContainsFunc(credited, func(by albumCredit) bool { return by.ID == artist.ID }) || len(credited) == 0 && strings.Contains(album.Artist.Name, artist.Name)
			if !theirs || album.Group.Type != "Album" && album.Group.Type != "EP" {
				continue
			}
			// One more than is shown, as the album being looked at is left out.
			if out.albums = appendAlbum(out.albums, catalogueAlbum{ID: album.ID, Title: album.Group.Name, Artist: album.Artist.Name, Type: album.Group.Type, Date: album.Group.Date,
				cover: albumCover(album.ID, album.Group.Edition, album.Group.Picture)}); len(out.albums) > moreAlbumsMax {
				break
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return got.albums, nil
}

// discoverMoreAlbums serves GET /api/discover/music/{album}/more: other albums
// by the first artist the album is credited to.
func (a *App) discoverMoreAlbums(w http.ResponseWriter, r *http.Request) {
	actor, session, d, ok := a.discoverAlbumFor(w, r)
	if !ok {
		return
	}
	if len(d.Artists) == 0 {
		respond(w, 200, map[string]any{"artist": nil, "results": []discoverAlbum{}})
		return
	}
	albums, err := a.music.moreAlbums(r.Context(), d.Artists[0])
	if err != nil {
		if r.Context().Err() == nil {
			a.musicUnavailable(w, false)
		}
		return
	}
	others := slices.DeleteFunc(slices.Clone(albums), func(album catalogueAlbum) bool { return album.ID == d.ID })
	results, err := a.discoverAlbums(r.Context(), actor, session, others[:min(len(others), moreAlbumsMax)])
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"artist": strings.TrimSpace(d.Artists[0].Name), "results": visibleAlbums(actor, results)})
}
