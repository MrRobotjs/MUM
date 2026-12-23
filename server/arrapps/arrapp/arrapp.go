// Package arrapp holds what every Arr app has in common: the connection, the
// types MUM's core works with, and the parts of the API they share. Each app
// has a package of its own next to this one for what only it does.
package arrapp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"app/server/providers/provider"
)

// Definition describes one kind of app: its name, the versions supported and
// where its API differs from the others'.
type Definition struct {
	ID   string // the kind stored with each app, such as "radarr"
	Name string
	// MinimumMajor is the oldest major version supported.
	MinimumMajor int
	// APIPath is where the API lives under the app's address.
	APIPath string
	// MediaType is what people can request from it: "movie", "tv", "album", or empty
	// when it takes no requests.
	MediaType string
	// MetadataProfiles is set when it has metadata profiles to choose from.
	MetadataProfiles bool

	// QueueInclude and WantedInclude are the parameters that add the movie,
	// series or artist to the download queue and the Wanted lists.
	QueueInclude, WantedInclude url.Values
	// WantedSort orders a Wanted list by release date.
	WantedSort string
	// ReadWanted reads one entry of a Wanted list.
	ReadWanted func(json.RawMessage) (Title, error)
}

// Config is how one app is reached. A nil HTTP uses a client of its own.
type Config struct {
	URL, Key string
	HTTP     *http.Client
}

var (
	ErrInput       = errors.New("invalid Arr app connection details")
	ErrUnreachable = errors.New("unreachable")
	ErrMalformed   = errors.New("malformed")
	ErrVersion     = errors.New("unsupported version")
	ErrWrongApp    = errors.New("wrong application")

	// ErrNoTVDB and ErrNoSeasons are for a show that can't be requested: it
	// has no TVDB ID, or the app doesn't know the seasons asked for.
	ErrNoTVDB    = errors.New("no TVDB ID")
	ErrNoSeasons = errors.New("seasons not found")
	// ErrNoMetadataProfile is for an app that can't add an artist because its
	// metadata profile was never chosen.
	ErrNoMetadataProfile = errors.New("no metadata profile")
	// ErrAdding is for a change the app would undo because it is still adding
	// the artist; it works a little later.
	ErrAdding = errors.New("still being added")
	// ErrNotSent wraps what stopped an add before it was sent, so nothing was
	// added.
	ErrNotSent = errors.New("not sent")

	ErrRemovalUnsafe = errors.New("requested media cannot be safely removed")
	// Only ErrRemovalUncertain means a removal may have reached the app.
	ErrRemovalUncertain = errors.New("requested media removal unconfirmed")
)

// Message maps a failure to fixed text; upstream bodies are never echoed.
func (d Definition) Message(err error) string {
	if status, ok := errors.AsType[*provider.HTTPError](err); ok {
		switch status.StatusCode {
		case 401, 403:
			return "Invalid " + d.Name + " API key"
		case 404:
			return "No " + d.Name + " API at this address"
		}
		return d.Name + " returned HTTP " + strconv.Itoa(status.StatusCode)
	}
	switch {
	case errors.Is(err, ErrUnreachable):
		return d.Name + " is unreachable or timed out"
	case errors.Is(err, ErrVersion):
		return "This " + d.Name + " version is not supported; update to " + d.Name + " " + strconv.Itoa(d.MinimumMajor) + " or newer"
	case errors.Is(err, ErrWrongApp):
		return "This address is not a " + d.Name + " app"
	case errors.Is(err, ErrInput):
		return "Use an HTTP or HTTPS address without credentials, query or fragment, and a valid API key"
	}
	return d.Name + " returned an unexpected response"
}

// Gone reports whether the app answered that the title no longer exists.
func Gone(err error) bool {
	status, ok := errors.AsType[*provider.HTTPError](err)
	return ok && status.StatusCode == http.StatusNotFound
}

// ValidURL accepts an HTTP(S) base URL without credentials, query or
// fragment. Trailing slashes are removed by the caller.
func ValidURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil &&
		u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery && len(raw) <= 512 && !strings.ContainsAny(raw, " \t\r\n\\")
}

// NormalURL is an address as it is stored: trimmed, without a slash at the end.
func NormalURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func validKey(key string) bool {
	if len(key) < 1 || len(key) > 256 {
		return false
	}
	for _, c := range key {
		if c <= ' ' || c > '~' {
			return false
		}
	}
	return true
}

// Date reads a date an app reports; ok is false when there is none.
func Date(value *string) (date time.Time, ok bool) {
	if value == nil || *value == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *value)
	return t, err == nil
}

// ShortTitle shortens a title for the run log.
func ShortTitle(title string) string {
	if runes := []rune(title); len(runes) > 120 {
		return string(runes[:120])
	}
	return title
}
