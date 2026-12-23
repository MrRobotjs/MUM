package provider

import (
	"strings"
	"testing"
)

func TestExternalIDsKeepOnlyWellFormedValues(t *testing.T) {
	var ids ExternalIDs
	ids.SetGuid("tmdb://603")
	ids.SetGuid("TVDB://81189")
	ids.SetGuid("imdb://tt0133093")
	ids.SetGuid("tmdb://999") // a second TMDB ID keeps the first
	ids.SetGuid("plex://movie/5d7768")
	if ids != (ExternalIDs{TMDB: 603, TVDB: 81189, IMDb: "tt0133093"}) {
		t.Fatalf("%+v", ids)
	}
	for _, bad := range [][2]string{{"tmdb", "0"}, {"tmdb", "-4"}, {"tmdb", "12a"}, {"tmdb", "99999999999"}, {"tvdb", ""}, {"imdb", "0133093"}, {"imdb", "tt12"}, {"imdb", "tt0133093x"}, {"imdb", "nm0000206"}, {"anidb", "5"}} {
		var none ExternalIDs
		none.Set(bad[0], bad[1])
		if none != (ExternalIDs{}) {
			t.Fatalf("%v accepted: %+v", bad, none)
		}
	}
	const id = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
	for _, order := range [][]string{{"MusicBrainzAlbum", "MusicBrainzReleaseGroup"}, {"MusicBrainzReleaseGroup", "MusicBrainzAlbum"}} {
		var album ExternalIDs
		for _, database := range order {
			album.Set(database, " "+strings.ToUpper(id)+" ")
		}
		if album != (ExternalIDs{MusicBrainz: "release-group/" + id}) {
			t.Fatalf("%v: %+v", order, album)
		}
	}
	var release ExternalIDs
	release.Set("MusicBrainzAlbum", id)
	release.Set("MusicBrainzArtist", "11111111-2222-3333-4444-555555555555")
	if release.MusicBrainz != "release/"+id {
		t.Fatalf("%+v", release)
	}
	var malformed ExternalIDs
	malformed.Set("MusicBrainzAlbum", "../"+id)
	if malformed != (ExternalIDs{}) {
		t.Fatalf("%+v", malformed)
	}
	var spaced ExternalIDs
	spaced.Set(" Imdb ", " tt10872600 ")
	if spaced.IMDb != "tt10872600" {
		t.Fatalf("%+v", spaced)
	}
}
