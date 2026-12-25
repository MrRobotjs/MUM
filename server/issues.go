package main

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Issues. Anyone with Report issues can report a problem: with a title on a
// media server, with a server, or with anything else. Each issue is a thread:
// the reporter and Review Issues holders reply, and status changes are posts
// in the thread. A public issue can be read by anyone with View issues; a
// private one only by its reporter and Review Issues holders. Anyone else
// gets 404. An anonymous issue hides the reporter's name from other members.
//
// The code is split by what it does: issue_report.go reports issues,
// issue_list.go lists and searches them, issue_access.go decides who may read
// and change one, issue_thread.go reads and answers the thread,
// issue_changes.go changes status, progress, visibility and the lock and
// deletes issues, issue_followers.go handles "me too", and
// issue_notifications.go words and sends the notices.

const (
	issueMessageMax = 2000
	issueSubjectMax = 120
	issuePage       = 25
	issueAccountMax = 60 // reports and replies per account per hour
)

// issueKinds are the problems a title of each type can have, and under ""
// those of an issue without a title.
var issueKinds = map[string][]string{
	"movie": {"video", "audio", "subtitles", "other"}, "tv": {"video", "audio", "subtitles", "other"}, "album": {"audio", "other"},
	"": {"playback", "connection", "account", "requests", "other"},
}

type issueInput struct {
	Subject    string `json:"subject"`
	Kind       string `json:"kind"`
	Message    string `json:"message"`
	Visibility string `json:"visibility"`
	Anonymous  bool   `json:"anonymous"`
	ServerID   *int64 `json:"server_id"`
	titleRef
	TVDBID  *int64 `json:"tvdb_id"`
	Season  *int   `json:"season"`
	Episode *int   `json:"episode"`
	// Disc and Track name one track of an album.
	Disc  *int `json:"disc"`
	Track *int `json:"track"`
}

func validIssueMessage(m string) bool {
	m = strings.TrimSpace(m)
	return m != "" && utf8.RuneCountInString(m) <= issueMessageMax
}

// normalize trims the subject, makes an issue public unless asked otherwise
// and keeps account issues private; it reports whether the input is valid.
func (in *issueInput) normalize() bool {
	in.Subject = strings.TrimSpace(in.Subject)
	if n := utf8.RuneCountInString(in.Subject); n < 1 || n > issueSubjectMax || !validIssueMessage(in.Message) {
		return false
	}
	switch in.Visibility {
	case "":
		in.Visibility = "public"
	case "public", "private":
	default:
		return false
	}
	if in.Kind == "account" {
		in.Visibility = "private"
	}
	if in.ServerID != nil && *in.ServerID < 1 {
		return false
	}
	if !slices.Contains(issueKinds[in.MediaType], in.Kind) {
		return false
	}
	if in.MediaType != "album" && (in.Disc != nil || in.Track != nil) {
		return false
	}
	switch {
	case in.MediaType == "":
		return in.titleRef == titleRef{} && in.TVDBID == nil && in.Season == nil && in.Episode == nil
	case !in.titleRef.valid():
		return false
	case in.MediaType == "movie":
		return in.Season == nil && in.Episode == nil
	case in.MediaType == "album":
		return in.TVDBID == nil && in.Season == nil && in.Episode == nil && validIssueTrack(in.Disc, in.Track)
	case in.Season != nil && (*in.Season < 0 || *in.Season > 1000):
		return false
	}
	return in.Episode == nil || in.Season != nil && *in.Episode >= 1 && *in.Episode <= 10000
}

// validIssueTrack accepts the whole album, or a track with its disc.
func validIssueTrack(disc, track *int) bool {
	if disc == nil || track == nil {
		return disc == track
	}
	return *disc >= 1 && *disc <= 1000 && *track >= 1 && *track <= 10000
}

var (
	errIssueStatus    = errors.New("issue status not allowed")
	errIssueForbidden = errors.New("issue action not allowed")
	errIssueChange    = errors.New("issue change not allowed")
	errIssueReport    = errors.New("reporting issues not allowed")
	errIssueFollow    = errors.New("issue can't be followed")
	errIssueDuplicate = errors.New("issue can't be the original")
	errIssuePrivate   = errors.New("account issues are private")
	errIssueServer    = errors.New("server not usable")
	errIssueLocked    = errors.New("issue conversation locked")
)

func issueError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errIssueStatus):
		fail(w, 403, "ISSUE_STATUS_NOT_ALLOWED", "You don't have permission to make this issue status or progress change")
	case errors.Is(err, errIssueForbidden):
		fail(w, 403, "ISSUE_NOT_ALLOWED", "Only the reporter, people who have the problem too and people who review issues can reply to this issue")
	case errors.Is(err, errIssueChange):
		fail(w, 403, "ISSUE_NOT_ALLOWED", "Only the reporter and people who review issues can change this issue")
	case errors.Is(err, errIssueLocked):
		fail(w, 403, "ISSUE_CONVERSATION_LOCKED", "This conversation is locked")
	case errors.Is(err, errIssueReport):
		fail(w, 403, "ISSUE_NOT_ALLOWED", "You can't report issues")
	case errors.Is(err, errIssueFollow):
		fail(w, 409, "ISSUE_CANNOT_FOLLOW", "Only open issues someone else reported can be followed")
	case errors.Is(err, errIssueDuplicate):
		fail(w, 400, "INVALID_DUPLICATE", "Choose another issue that isn't a duplicate itself; a private one only when the same person reported both")
	case errors.Is(err, errIssuePrivate):
		fail(w, 400, "ISSUE_MUST_BE_PRIVATE", "Account and sign-in issues are always private")
	case errors.Is(err, errIssueServer):
		fail(w, 400, "INVALID_ISSUE_SERVER", "Choose one of the servers you use")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "ISSUE_CHANGED", "This issue changed; reload it and try again")
	default:
		domainError(w, err)
	}
}

func issueID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("issue"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "No such issue")
		return 0, false
	}
	return id, true
}
