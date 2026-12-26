package plex

import (
	"encoding/xml"
	"testing"
)

func TestFriendFiltersHideTitles(t *testing.T) {
	none := `filterAll="" filterMovies="" filterMusic="" filterPhotos="" filterTelevision=""`
	for attrs, want := range map[string][2]bool{
		none:                     {false, true},
		none + ` restricted="0"`: {false, true},
		none + ` restricted="1"`: {true, true},
		`filterAll="" filterMovies="contentRating=PG" filterMusic="" filterPhotos="" filterTelevision=""`: {true, true},
		`filterMovies=""`: {false, false},
		``:                {false, false},
	} {
		var friend Friend
		if err := xml.Unmarshal([]byte("<User "+attrs+"/>"), &friend); err != nil {
			t.Fatal(err)
		}
		if restricted, known := friend.restricted(); restricted != want[0] || known != want[1] {
			t.Error(attrs, restricted, known)
		}
	}
}
