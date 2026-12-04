package audiobookshelf

// ValidPosterReference reports a cover reference MUM may fetch.
func (s *Server) ValidPosterReference(item, path string) bool {
	return ValidItemID(item) && path == "cover"
}

// ValidRetainedItem reports an item ID a recorded play may look up an
// already-cached cover for.
func (s *Server) ValidRetainedItem(id string) bool { return ValidItemID(id) }
