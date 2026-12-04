package plex

// ValidPosterReference reports a poster reference MUM may fetch: a
// catalogue item and its thumbnail path.
func (s *Server) ValidPosterReference(item, path string) bool { return ValidPoster(item, path) }

// ValidRetainedItem reports an item ID a recorded play may look up an
// already-cached poster for.
func (s *Server) ValidRetainedItem(id string) bool { return NumericID(id) }

// ValidActivityAvatar reports a playback avatar MUM may fetch.
func (s *Server) ValidActivityAvatar(tag string) bool {
	return tag != "" && ActivityAvatar(tag) == tag
}

// AvatarSource is the path an account's picture is fetched from: its stored
// plex.tv or server avatar.
func (s *Server) AvatarSource(_, avatar string) (string, bool) {
	return avatar, avatar != "" && UserAvatar(avatar) == avatar
}

// TerminateRefusedHint explains why Plex may refuse to stop a stream.
func (s *Server) TerminateRefusedHint() string {
	return "Plex only allows this when the server owner has Plex Pass."
}
