package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"app/server/arrapps/arrapp"
	"app/server/arrapps/lidarr"
	"app/server/arrapps/radarr"
	"app/server/arrapps/sonarr"
)

// arrModule is one compiled Arr app module (server/arrapps/<id>). Adding an
// app means adding its package and one entry here; server/arrapps/README.md
// lists the rest.
type arrModule struct {
	Definition arrapp.Definition
	New        func(arrapp.Config) (arrClient, error)
}

var arrModules = []arrModule{
	{radarr.Definition, func(c arrapp.Config) (arrClient, error) { return radarr.New(c) }},
	{sonarr.Definition, func(c arrapp.Config) (arrClient, error) { return sonarr.New(c) }},
	{lidarr.Definition, func(c arrapp.Config) (arrClient, error) { return lidarr.New(c) }},
}

// arrClient is what every Arr app can do.
type arrClient interface {
	Status(ctx context.Context) (version string, err error)
	Inspect(ctx context.Context) (arrapp.Inspection, error)
	QueueSize(ctx context.Context) (int, error)
	Queue(ctx context.Context) (records []arrapp.QueueRecord, more bool, err error)
	RemoveDownload(ctx context.Context, id int64, searchAgain bool) error
	Wanted(ctx context.Context, list string, page int, oldestFirst bool) (arrapp.WantedPage, error)
	WantedAll(ctx context.Context, list string) (titles []arrapp.Title, complete bool, err error)
	Search(ctx context.Context, s arrapp.Search) error
}

// libraryUpgrades is an app whose whole library is read for an upgrade search.
type libraryUpgrades interface {
	Upgrades(ctx context.Context) ([]arrapp.Title, error)
}

// seriesUpgrades is an app read some series at a time for an upgrade search.
type seriesUpgrades interface {
	MonitoredSeries(ctx context.Context) ([]sonarr.Series, error)
	Episodes(ctx context.Context, series sonarr.Series) ([]arrapp.Title, error)
}

// arrLookup is an app that can be searched for movies or shows it doesn't have.
type arrLookup interface {
	Lookup(ctx context.Context, term string) ([]arrapp.LookupTitle, error)
}

// arrRequests is an app that takes requests; its Definition names the media
// type.
type arrRequests interface {
	RemoveRequestedMedia(context.Context, int64, arrapp.Request, func() error) error
	Find(ctx context.Context, want arrapp.Request) (arrapp.Record, error)
	Describe(ctx context.Context, want arrapp.Request) (arrapp.Record, error)
	RequesterTag(ctx context.Context, label string) (int64, error)
	Prepare(title arrapp.Record, want arrapp.Request) error
	Add(ctx context.Context, title arrapp.Record) (int64, error)
	Watching(ctx context.Context, title arrapp.Record, want arrapp.Request) bool
	Monitor(ctx context.Context, id int64, want arrapp.Request) error
	HasFiles(ctx context.Context, id int64, seasons []int) (bool, error)
	// Page is where people see a title from Find in the app: the part of
	// its site and the title's name there. No name means it has no page.
	Page(title arrapp.Record) (section, name string)
	Missing(ctx context.Context, id int64, title string, seasons []int) ([]arrapp.Search, error)
}

func findArrModule(kind string) (arrModule, bool) {
	for _, m := range arrModules {
		if m.Definition.ID == kind {
			return m, true
		}
	}
	return arrModule{}, false
}

// newArrClient connects to an app of a kind.
func newArrClient(kind, address, key string, client *http.Client) (arrClient, error) {
	m, ok := findArrModule(kind)
	if !ok {
		return nil, arrapp.ErrInput
	}
	return m.New(arrapp.Config{URL: address, Key: key, HTTP: client})
}

// newArrRequests connects to an app that takes requests.
func newArrRequests(kind, address, key string, client *http.Client) (arrRequests, error) {
	app, err := newArrClient(kind, address, key, client)
	if err != nil {
		return nil, err
	}
	requests, ok := app.(arrRequests)
	if !ok {
		return nil, arrapp.ErrInput
	}
	return requests, nil
}

// arrMessage words a failure for people, without anything the app sent.
func arrMessage(kind string, err error) string {
	return arrDefinition(kind).Message(err)
}

func arrDefinition(kind string) arrapp.Definition {
	m, _ := findArrModule(kind)
	return m.Definition
}

// arrKindFor names the kind of app that takes requests of a media type.
func arrKindFor(mediaType string) string {
	for _, m := range arrModules {
		if mediaType != "" && m.Definition.MediaType == mediaType {
			return m.Definition.ID
		}
	}
	return ""
}

// arrKindSQL is arrKindFor for a media type given as an SQL expression.
func arrKindSQL(mediaType string) string {
	var cases strings.Builder
	for _, m := range arrModules {
		if m.Definition.MediaType != "" {
			fmt.Fprintf(&cases, " WHEN '%s' THEN '%s'", m.Definition.MediaType, m.Definition.ID)
		}
	}
	return "CASE " + mediaType + cases.String() + " END"
}

// arrCanAddSQL is false for a Lidarr app without the settings it needs to add
// an album.
const arrCanAddSQL = "(kind<>'lidarr' OR metadata_profile_id IS NOT NULL)"
