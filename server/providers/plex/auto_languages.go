package plex

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Plex stream types: 2 is audio, 3 is subtitles.
const (
	StreamAudio    = 2
	StreamSubtitle = 3
)

// maxShowEpisodes bounds how many episodes one show or season may list.
const maxShowEpisodes = 5000

// Stream is one audio or subtitle track of a part, as the account whose token
// read it has it selected.
type Stream struct {
	ID       string `xml:"id,attr"`
	Kind     int    `xml:"streamType,attr"`
	Language string `xml:"languageCode,attr"`
	Codec    string `xml:"codec,attr"`
	Layout   string `xml:"audioChannelLayout,attr"`
	Channels int    `xml:"channels,attr"`
	Title    string `xml:"title,attr"`
	Display  string `xml:"displayTitle,attr"`
	Forced   bool   `xml:"forced,attr"`
	Selected bool   `xml:"selected,attr"`
}

// Part is one file of an episode with its tracks.
type Part struct {
	ID      string   `xml:"id,attr"`
	Streams []Stream `xml:"Stream"`
}

// Episode is an episode with, when read on its own, its parts and tracks.
type Episode struct {
	ID         string `xml:"ratingKey,attr"`
	Kind       string `xml:"type,attr"`
	Title      string `xml:"title,attr"`
	Show       string `xml:"grandparentRatingKey,attr"`
	ShowTitle  string `xml:"grandparentTitle,attr"`
	Season     string `xml:"parentRatingKey,attr"`
	SeasonNum  int    `xml:"parentIndex,attr"`
	Number     int    `xml:"index,attr"`
	Views      int    `xml:"viewCount,attr"`
	LastViewed int64  `xml:"lastViewedAt,attr"`
	AddedAt    int64  `xml:"addedAt,attr"`
	Media      []struct {
		Parts []Part `xml:"Part"`
	} `xml:"Media"`
}

// Parts lists every part of every media version.
func (e Episode) Parts() []Part {
	parts := []Part{}
	for _, m := range e.Media {
		parts = append(parts, m.Parts...)
	}
	return parts
}

// Selected returns the selected audio and subtitle track of a part; either
// is nil when none is selected.
func (p Part) Selected() (audio, subtitle *Stream) {
	for i := range p.Streams {
		s := &p.Streams[i]
		if !s.Selected {
			continue
		}
		if s.Kind == StreamAudio && audio == nil {
			audio = s
		}
		if s.Kind == StreamSubtitle && subtitle == nil {
			subtitle = s
		}
	}
	return audio, subtitle
}

// OfKind lists a part's tracks of one stream type.
func (p Part) OfKind(kind int) []Stream {
	streams := []Stream{}
	for _, s := range p.Streams {
		if s.Kind == kind {
			streams = append(streams, s)
		}
	}
	return streams
}

// AsUser is the same server reached with another account's token, so reads
// and track choices are that account's own.
func (s *Server) AsUser(token string) *Server {
	copy := *s
	copy.token = token
	return &copy
}

// Episode reads one episode with its parts and tracks. ok is false when the
// item is not an episode.
func (s *Server) Episode(ctx context.Context, id string) (Episode, bool, error) {
	if !NumericID(id) {
		return Episode{}, false, errors.New("invalid Plex item identifier")
	}
	var page struct {
		XMLName xml.Name  `xml:"MediaContainer"`
		Items   []Episode `xml:"Video"`
	}
	if err := s.XML(ctx, s.url+"/library/metadata/"+id, &page); err != nil {
		return Episode{}, false, err
	}
	if len(page.Items) != 1 || page.Items[0].ID != id {
		return Episode{}, false, nil
	}
	e := page.Items[0]
	return e, e.Kind == "episode" && NumericID(e.Show), nil
}

// Episodes lists a show's episodes (from a show) or a season's (from a
// season) in order, without their tracks.
func (s *Server) Episodes(ctx context.Context, showOrSeason string, season bool) ([]Episode, error) {
	if !NumericID(showOrSeason) {
		return nil, errors.New("invalid Plex item identifier")
	}
	path := "/allLeaves"
	if season {
		path = "/children"
	}
	var page struct {
		XMLName xml.Name  `xml:"MediaContainer"`
		Items   []Episode `xml:"Video"`
	}
	if err := s.XML(ctx, s.url+"/library/metadata/"+showOrSeason+path, &page); err != nil {
		return nil, err
	}
	if len(page.Items) > maxShowEpisodes {
		return nil, errors.New("Plex show has too many episodes")
	}
	episodes := []Episode{}
	for _, e := range page.Items {
		if e.Kind == "episode" && NumericID(e.ID) {
			episodes = append(episodes, e)
		}
	}
	return episodes, nil
}

// ShowLabels reads a show's labels.
func (s *Server) ShowLabels(ctx context.Context, show string) ([]string, error) {
	if !NumericID(show) {
		return nil, errors.New("invalid Plex item identifier")
	}
	var page struct {
		XMLName xml.Name `xml:"MediaContainer"`
		Shows   []struct {
			Labels []struct {
				Tag string `xml:"tag,attr"`
			} `xml:"Label"`
		} `xml:"Directory"`
	}
	if err := s.XML(ctx, s.url+"/library/metadata/"+show, &page); err != nil {
		return nil, err
	}
	labels := []string{}
	for _, d := range page.Shows {
		for _, l := range d.Labels {
			labels = append(labels, l.Tag)
		}
	}
	return labels, nil
}

// SetTracks makes audio and subtitle the account's chosen tracks for a part.
// A nil track is left as it is; an empty subtitle ID turns subtitles off.
func (s *Server) SetTracks(ctx context.Context, part string, audio, subtitle *string) error {
	if !NumericID(part) {
		return errors.New("invalid Plex part identifier")
	}
	query := url.Values{"allParts": {"1"}}
	if audio != nil {
		if !NumericID(*audio) {
			return errors.New("invalid Plex stream identifier")
		}
		query.Set("audioStreamID", *audio)
	}
	if subtitle != nil {
		switch {
		case *subtitle == "":
			query.Set("subtitleStreamID", "0")
		case NumericID(*subtitle):
			query.Set("subtitleStreamID", *subtitle)
		default:
			return errors.New("invalid Plex stream identifier")
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, s.url+"/library/parts/"+part+"?"+query.Encode(), nil)
	if err != nil {
		return errors.New("invalid provider request")
	}
	s.Authorize(req.Header)
	_, err = s.transport.Send(req)
	return err
}

// PlayingSession is who is playing what in one session.
type PlayingSession struct {
	Account, AccountName, Item, Kind string
}

// Session finds a playing session by its key. ok is false when it has ended.
func (s *Server) Session(ctx context.Context, key string) (PlayingSession, bool, error) {
	var page struct {
		XMLName xml.Name `xml:"MediaContainer"`
		Items   []struct {
			Session string `xml:"sessionKey,attr"`
			Item    string `xml:"ratingKey,attr"`
			Kind    string `xml:"type,attr"`
			User    struct {
				ID    string `xml:"id,attr"`
				Title string `xml:"title,attr"`
			} `xml:"User"`
		} `xml:"Video"`
	}
	if err := s.XML(ctx, s.url+"/status/sessions", &page); err != nil {
		return PlayingSession{}, false, err
	}
	for _, v := range page.Items {
		if v.Session == key && NumericID(v.Item) && NumericID(v.User.ID) {
			return PlayingSession{Account: v.User.ID, AccountName: v.User.Title, Item: v.Item, Kind: v.Kind}, true, nil
		}
	}
	return PlayingSession{}, false, nil
}

// Watch is one episode an account watched.
type Watch struct {
	Account, Item string
}

// WatchedSince lists the episodes watched since a time, newest first, up to
// limit.
func (s *Server) WatchedSince(ctx context.Context, since time.Time, limit int) ([]Watch, error) {
	query := url.Values{"sort": {"viewedAt:desc"}, "viewedAt>": {strconv.FormatInt(since.Unix(), 10)}, "type": {"4"}}
	var page struct {
		XMLName xml.Name `xml:"MediaContainer"`
		Items   []struct {
			Item    string `xml:"ratingKey,attr"`
			Kind    string `xml:"type,attr"`
			Account string `xml:"accountID,attr"`
		} `xml:"Video"`
	}
	if err := s.XML(ctx, s.url+"/status/sessions/history/all?"+query.Encode(), &page); err != nil {
		return nil, err
	}
	watches := []Watch{}
	for _, v := range page.Items {
		if len(watches) == limit {
			break
		}
		if v.Kind == "episode" && NumericID(v.Item) && NumericID(v.Account) {
			watches = append(watches, Watch{Account: v.Account, Item: v.Item})
		}
	}
	return watches, nil
}

// AddedEpisodesSince lists the episodes added to TV libraries since a time,
// up to limit.
func (s *Server) AddedEpisodesSince(ctx context.Context, since time.Time, limit int) ([]Episode, error) {
	libraries, err := s.Libraries(ctx)
	if err != nil {
		return nil, err
	}
	episodes := []Episode{}
	for _, library := range libraries {
		if library.Type != "show" || !NumericID(library.ID) {
			continue
		}
		query := url.Values{"type": {"4"}, "sort": {"addedAt:desc"}, "addedAt>>": {strconv.FormatInt(since.Unix(), 10)}}
		var page struct {
			XMLName xml.Name  `xml:"MediaContainer"`
			Items   []Episode `xml:"Video"`
		}
		if err := s.XML(ctx, s.url+"/library/sections/"+library.ID+"/all?"+query.Encode(), &page); err != nil {
			return nil, err
		}
		for _, e := range page.Items {
			if len(episodes) == limit {
				return episodes, nil
			}
			if e.Kind == "episode" && NumericID(e.ID) {
				episodes = append(episodes, e)
			}
		}
	}
	return episodes, nil
}

// Accounts lists the server's accounts by ID with their names. The owner is
// account 1.
func (s *Server) Accounts(ctx context.Context) (map[string]string, error) {
	var page struct {
		XMLName  xml.Name `xml:"MediaContainer"`
		Accounts []struct {
			ID   string `xml:"id,attr"`
			Name string `xml:"name,attr"`
		} `xml:"Account"`
	}
	if err := s.XML(ctx, s.url+"/accounts", &page); err != nil {
		return nil, err
	}
	accounts := map[string]string{}
	for _, a := range page.Accounts {
		if NumericID(a.ID) {
			accounts[a.ID] = strings.TrimSpace(a.Name)
		}
	}
	return accounts, nil
}

// UserTokens reads, from plex.tv, each shared account's token for this
// server, by account ID. Called with the owner's token. The tokens are
// secrets: callers keep them in memory only.
func (s *Server) UserTokens(ctx context.Context, machine string) (map[string]string, error) {
	var page struct {
		XMLName xml.Name `xml:"MediaContainer"`
		Shares  []struct {
			Account string `xml:"userID,attr"`
			Token   string `xml:"accessToken,attr"`
		} `xml:"SharedServer"`
	}
	if err := s.XML(ctx, cloudAPI+"/servers/"+url.PathEscape(machine)+"/shared_servers", &page); err != nil {
		return nil, err
	}
	tokens := map[string]string{}
	for _, share := range page.Shares {
		if NumericID(share.Account) && share.Token != "" {
			tokens[share.Account] = share.Token
		}
	}
	return tokens, nil
}
