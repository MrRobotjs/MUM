package main

import (
	"cmp"
	"strings"

	"app/server/providers/plex"
)

// trackChange is the audio and subtitle track to select on one part. A nil
// field leaves that track alone; an empty subtitle turns subtitles off.
type trackChange struct {
	Part     string
	Audio    *string
	Subtitle *string
}

// matchAudio picks the track in the reference audio's language, preferring
// the same codec, channel layout, title and no more channels.
func matchAudio(reference *plex.Stream, streams []plex.Stream) *plex.Stream {
	if reference == nil {
		return nil
	}
	var best *plex.Stream
	bestScore := -1
	for i := range streams {
		s := &streams[i]
		if s.Language != reference.Language {
			continue
		}
		score := 0
		if s.Codec == reference.Codec {
			score += 5
		}
		if s.Layout == reference.Layout {
			score += 3
		}
		if s.Channels <= reference.Channels {
			score++
		}
		if s.Title == reference.Title {
			score += 5
		}
		if score > bestScore {
			best, bestScore = s, score
		}
	}
	return best
}

// matchSubtitle picks the subtitle track that matches the reference choice.
// With no reference subtitle only forced subtitles in the audio's language
// match; otherwise the same language, and forced only when the reference is
// forced, preferring the same forced flag, codec and title.
func matchSubtitle(audio, reference *plex.Stream, streams []plex.Stream) *plex.Stream {
	var best *plex.Stream
	bestScore := -1
	for i := range streams {
		s := &streams[i]
		if reference == nil {
			if audio == nil || !s.Forced || s.Language != audio.Language {
				continue
			}
		} else if s.Language != reference.Language || reference.Forced && !s.Forced {
			continue
		}
		score := 0
		if reference != nil {
			if s.Forced == reference.Forced {
				score += 3
			}
			if s.Codec == reference.Codec {
				score++
			}
			if s.Title == reference.Title {
				score += 5
			}
		}
		if score > bestScore {
			best, bestScore = s, score
		}
	}
	return best
}

// chooseTracks works out what to change on a part so it follows the
// reference part's selection. ok is false when nothing changes.
func chooseTracks(reference, target plex.Part) (trackChange, bool) {
	refAudio, refSubtitle := reference.Selected()
	if refAudio == nil {
		return trackChange{}, false
	}
	current, currentSubtitle := target.Selected()
	change := trackChange{Part: target.ID}
	if audio := matchAudio(refAudio, target.OfKind(plex.StreamAudio)); audio != nil && (current == nil || current.ID != audio.ID) {
		change.Audio = &audio.ID
	}
	subtitle := matchSubtitle(refAudio, refSubtitle, target.OfKind(plex.StreamSubtitle))
	switch {
	case subtitle != nil && (currentSubtitle == nil || currentSubtitle.ID != subtitle.ID):
		change.Subtitle = &subtitle.ID
	case subtitle == nil && currentSubtitle != nil:
		off := ""
		change.Subtitle = &off
	}
	return change, change.Audio != nil || change.Subtitle != nil
}

// referencePart is the first part of an episode with an audio track selected.
func referencePart(e plex.Episode) (plex.Part, bool) {
	for _, part := range e.Parts() {
		if audio, _ := part.Selected(); audio != nil {
			return part, true
		}
	}
	return plex.Part{}, false
}

// trackPair identifies a part's selected audio and subtitle tracks.
func trackPair(part plex.Part) string {
	audio, subtitle := part.Selected()
	pair := ""
	if audio != nil {
		pair = audio.ID
	}
	pair += "/"
	if subtitle != nil {
		pair += subtitle.ID
	}
	return pair
}

// trackLabel names a track for the recent changes list.
func trackLabel(s *plex.Stream, none string) string {
	if s == nil {
		return none
	}
	label := cmp.Or(strings.TrimSpace(s.Display), strings.TrimSpace(s.Title), strings.TrimSpace(s.Language), "Unknown")
	if runes := []rune(label); len(runes) > 200 {
		label = string(runes[:200])
	}
	return label
}

// episodeAfter reports whether b comes after a in the show's order.
func episodeAfter(a, b plex.Episode) bool {
	if b.SeasonNum != a.SeasonNum {
		return b.SeasonNum > a.SeasonNum
	}
	return b.Number > a.Number
}
