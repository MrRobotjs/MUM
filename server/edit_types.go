package main

type editOperationInput struct {
	Action          string   `json:"action"`
	Days            int      `json:"days,omitempty"`
	ExpiresAt       *string  `json:"expires_at,omitempty"`
	LibraryIDs      []string `json:"library_ids,omitempty"`
	HasAllLibraries bool     `json:"has_all_libraries,omitempty"`
	// AddLibraryIDs and RemoveLibraryIDs change only the named libraries of an
	// update_libraries edit; each account keeps the rest of its own grant.
	AddLibraryIDs       []string `json:"add_library_ids,omitempty"`
	RemoveLibraryIDs    []string `json:"remove_library_ids,omitempty"`
	TargetLocalUserUUID string   `json:"target_local_user_uuid,omitempty"`
	Allow4KTranscode    *bool    `json:"allow_4k_transcode,omitempty"`
	PurgeProtected      *bool    `json:"purge_protected,omitempty"`
	// AllowDownloads and AllowLiveTV are an update_features edit's settings;
	// nil leaves the setting as it is on the server.
	AllowDownloads *bool `json:"allow_downloads,omitempty"`
	AllowLiveTV    *bool `json:"allow_live_tv,omitempty"`
	// PlexHome is a set_plex_home edit's choice: in or out of the Plex Home.
	PlexHome *bool `json:"plex_home,omitempty"`
	// Purge carries the purge dialog's rule on a delete_users edit (purge.go).
	Purge *editPurgeRule `json:"purge,omitempty"`
	// KeepRecords makes a delete_users edit only end a Plex friendship: the
	// account in MUM, its history and what it had stay. Set by an ending plan,
	// never by a request.
	KeepRecords bool `json:"keep_records,omitempty"`
}

type editReceipt struct {
	ID       string           `json:"id"`
	Revision string           `json:"revision"`
	State    string           `json:"state"`
	Action   string           `json:"action"`
	Results  []editUserResult `json:"results"`
	Summary  map[string]int   `json:"summary"`
	Warnings []string         `json:"warnings"`
	Effects  []string         `json:"effects"`
}
