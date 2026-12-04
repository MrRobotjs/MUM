package tofa

// ValidPosterReference reports a poster reference MUM may fetch: a media ID
// and its poster.
func (s *Server) ValidPosterReference(item, path string) bool {
	return ValidMediaID(item) && path == "poster"
}

// ValidActivityAvatar reports a playback avatar MUM may fetch.
func (s *Server) ValidActivityAvatar(tag string) bool { return ValidActivityAvatar(tag) }

// AvatarSource is the path an account's picture is fetched from: the user ID.
func (s *Server) AvatarSource(external, _ string) (string, bool) {
	return external, ValidMediaID(external)
}

// TerminateRefusedHint explains why Tofa may refuse to stop a stream.
func (s *Server) TerminateRefusedHint() string {
	return "Use a full-admin key or a read-only key allowed to stop streams."
}

// SessionAddressesOnly reports that sessions give an IP address but no
// location, so MUM looks the location up.
func (s *Server) SessionAddressesOnly() bool { return true }

// ObservedLibrariesUnknown reports that an account first seen playing has no
// known library access until a users sync reads its grant.
func (s *Server) ObservedLibrariesUnknown() bool { return true }
