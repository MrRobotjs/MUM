package mediabrowser

import "strings"

// ValidPosterReference reports a poster reference MUM may fetch: an item and
// its image tag.
func (s *Server) ValidPosterReference(item, tag string) bool {
	return ValidToken(item) && ValidToken(tag)
}

// ValidRetainedItem reports an item ID a recorded play may look up an
// already-cached poster for.
func (s *Server) ValidRetainedItem(id string) bool { return ValidToken(id) }

// ValidActivityAvatar reports a playback avatar MUM may fetch: a user ID and
// its image tag.
func (s *Server) ValidActivityAvatar(tag string) bool {
	user, image, ok := strings.Cut(tag, ":")
	return ok && ValidToken(user) && ValidToken(image)
}

// AvatarSource is the path an account's picture is fetched from: the user ID.
// Only a user whose stored picture tag shows they have a picture has one.
func (s *Server) AvatarSource(external, tag string) (string, bool) {
	return external, ValidToken(external) && ValidToken(tag)
}

// SyncedAvatar is the picture tag MUM keeps for a synced account.
func (s *Server) SyncedAvatar(tag string) string {
	if ValidToken(tag) {
		return tag
	}
	return ""
}

// SessionAddressesOnly reports that sessions give an IP address but no
// location, so MUM looks the location up.
func (s *Server) SessionAddressesOnly() bool { return true }
