package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"app/server/arrapps/arrapp"
)

// arrApp is one Arr app as the settings pages show it. A Lidarr app whose
// request settings were never chosen has profiles of 0 and no root folder, and
// takes no requests. Only Lidarr has a metadata profile.
// The API key is never part of it: key_set only says one is stored.
type arrApp struct {
	ID                  int64   `json:"id"`
	Kind                string  `json:"kind"`
	Name                string  `json:"name"`
	URL                 string  `json:"url"`
	KeySet              bool    `json:"key_set"`
	Default             bool    `json:"is_default"`
	Enabled             bool    `json:"enabled"`
	QualityProfileID    int64   `json:"quality_profile_id"`
	MetadataProfileID   int64   `json:"metadata_profile_id"`
	RootFolder          string  `json:"root_folder"`
	Tags                []int64 `json:"tags"`
	MinimumAvailability *string `json:"minimum_availability"`
	SeriesType          *string `json:"series_type"`
	SeasonFolders       *bool   `json:"season_folders"`
	SearchOnAdd         bool    `json:"search_on_add"`
	Is4K                bool    `json:"is_4k"`
	TagRequests         bool    `json:"tag_requests"`
	RequestDeletion     string  `json:"request_deletion"`
	LinkURL             string  `json:"link_url"`
	Version             string  `json:"version"`
	Revision            int64   `json:"revision"`
}

const arrAppColumns = `id,kind,name,url,is_default,enabled,coalesce(quality_profile_id,0),coalesce(metadata_profile_id,0),coalesce(root_folder,''),tags,minimum_availability,series_type,season_folders,search_on_add,is_4k,tag_requests,request_deletion,link_url,version,revision`

func scanArrApp(row interface{ Scan(...any) error }) (arrApp, error) {
	var s arrApp
	var tags string
	var seasonFolders sql.NullBool
	if err := row.Scan(&s.ID, &s.Kind, &s.Name, &s.URL, &s.Default, &s.Enabled, &s.QualityProfileID, &s.MetadataProfileID, &s.RootFolder, &tags, &s.MinimumAvailability, &s.SeriesType, &seasonFolders, &s.SearchOnAdd, &s.Is4K, &s.TagRequests, &s.RequestDeletion, &s.LinkURL, &s.Version, &s.Revision); err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(tags), &s.Tags); err != nil || s.Tags == nil {
		s.Tags = []int64{}
	}
	if seasonFolders.Valid {
		s.SeasonFolders = &seasonFolders.Bool
	}
	s.KeySet = true
	return s, nil
}

func readArrApps(ctx context.Context, tx *sql.Tx) ([]arrApp, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+arrAppColumns+" FROM arr_apps ORDER BY kind,name COLLATE NOCASE,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []arrApp{}
	for rows.Next() {
		s, err := scanArrApp(rows)
		if err != nil {
			return nil, err
		}
		apps = append(apps, s)
	}
	return apps, rows.Err()
}

// arrAuthority checks that the caller still holds one of the permissions before any
// outbound request is made; writes check again in their own transaction.
func (a *App) arrAuthority(ctx context.Context, actor Principal, access string, permissions ...string) error {
	tx, err := a.beginPermittedRead(ctx, actor.UUID, access, permissions...)
	if err != nil {
		return err
	}
	return tx.Rollback()
}

func (a *App) listArrApps(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "view_arr_apps")
	if !ok {
		return
	}
	tx, err := a.beginPermittedRead(r.Context(), actor.UUID, bearer(r), "view_arr_apps")
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	apps, err := readArrApps(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"apps": apps})
}

// arrConnection resolves the address and key a test or save uses. A stored
// key is reused only with the stored address, so it can never be sent to a
// different host; a new address needs the key entered again.
func (a *App) arrConnection(ctx context.Context, serverID int64, kind, rawURL, key string) (string, string, *arrApp, error) {
	rawURL = arrapp.NormalURL(rawURL)
	if serverID == 0 {
		return rawURL, key, nil, nil
	}
	var stored arrApp
	var storedKey string
	row := a.store.reader.QueryRowContext(ctx, "SELECT "+arrAppColumns+",api_key FROM arr_apps WHERE id=?", serverID)
	var tags string
	var seasonFolders sql.NullBool
	err := row.Scan(&stored.ID, &stored.Kind, &stored.Name, &stored.URL, &stored.Default, &stored.Enabled, &stored.QualityProfileID, &stored.MetadataProfileID, &stored.RootFolder, &tags, &stored.MinimumAvailability, &stored.SeriesType, &seasonFolders, &stored.SearchOnAdd, &stored.Is4K, &stored.TagRequests, &stored.RequestDeletion, &stored.LinkURL, &stored.Version, &stored.Revision, &storedKey)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	if stored.Kind != kind {
		return "", "", nil, arrapp.ErrInput
	}
	if key == "" {
		if rawURL != stored.URL {
			return "", "", nil, errArrKeyNeeded
		}
		key = storedKey
	}
	return rawURL, key, &stored, nil
}

var errArrKeyNeeded = errors.New("enter the API key again for a new address")

func arrFailure(w http.ResponseWriter, kind string, err error) {
	switch {
	case errors.Is(err, errArrKeyNeeded):
		fail(w, 400, "API_KEY_REQUIRED", "Enter the API key again when changing the address")
	case errors.Is(err, arrapp.ErrInput):
		fail(w, 400, "INVALID_ARR_APP", arrMessage(kind, err))
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrConflict):
		domainError(w, err)
	default:
		fail(w, 502, "ARR_UNAVAILABLE", arrMessage(kind, err))
	}
}

// testArrApp tries a connection and lists what the app offers. With only Keep
// Searching it reads a saved app as it is saved, for the tags its settings
// offer; it can't try another address or key.
func (a *App) testArrApp(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.requireAny(w, r, "edit_arr_apps", "keep_searching")
	if !ok {
		return
	}
	var input struct {
		AppID  int64  `json:"app_id"`
		Kind   string `json:"kind"`
		URL    string `json:"url"`
		APIKey string `json:"api_key"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if _, known := findArrModule(input.Kind); !known || input.AppID < 0 {
		fail(w, 400, "INVALID_ARR_APP", "Choose the type of app")
		return
	}
	needed := []string{"edit_arr_apps"}
	if input.AppID > 0 && input.APIKey == "" {
		// Without a key, arrConnection takes only the saved address.
		needed = append(needed, "keep_searching")
	}
	if err := a.arrAuthority(r.Context(), actor, bearer(r), needed...); err != nil {
		domainError(w, err)
		return
	}
	address, key, _, err := a.arrConnection(r.Context(), input.AppID, input.Kind, input.URL, input.APIKey)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	client, err := newArrClient(input.Kind, address, key, a.ProviderHTTP)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	inspection, err := client.Inspect(ctx)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	respond(w, 200, inspection)
}

type arrAppInput struct {
	Revision            int64   `json:"revision"`
	Kind                string  `json:"kind"`
	Name                string  `json:"name"`
	URL                 string  `json:"url"`
	APIKey              string  `json:"api_key"`
	Default             *bool   `json:"is_default"`
	Enabled             *bool   `json:"enabled"`
	QualityProfileID    int64   `json:"quality_profile_id"`
	MetadataProfileID   int64   `json:"metadata_profile_id"`
	RootFolder          string  `json:"root_folder"`
	Tags                []int64 `json:"tags"`
	MinimumAvailability *string `json:"minimum_availability"`
	SeriesType          *string `json:"series_type"`
	SeasonFolders       *bool   `json:"season_folders"`
	SearchOnAdd         *bool   `json:"search_on_add"`
	Is4K                bool    `json:"is_4k"`
	TagRequests         bool    `json:"tag_requests"`
	RequestDeletion     string  `json:"request_deletion"`
	LinkURL             string  `json:"link_url"`
}

// valid checks the shape of a create or update before anything is contacted.
func (in *arrAppInput) valid() bool {
	if !slices.Contains([]string{"", "mum", "both", "ask"}, in.RequestDeletion) {
		return false
	}
	in.Name = strings.TrimSpace(in.Name)
	if _, known := findArrModule(in.Kind); !known || in.Name == "" || len(in.Name) > 100 || strings.ContainsFunc(in.Name, unicode.IsControl) ||
		in.Default == nil || in.Enabled == nil || in.SearchOnAdd == nil || len(in.RootFolder) > 1024 || in.Tags == nil || len(in.Tags) > 20 || len(in.APIKey) > 256 {
		return false
	}
	// The link address is optional; when given it must be a plain HTTP(S)
	// address, as people open it in their browser.
	if in.LinkURL = arrapp.NormalURL(in.LinkURL); in.LinkURL != "" && !arrapp.ValidURL(in.LinkURL) {
		return false
	}
	for i, tag := range in.Tags {
		if tag < 1 || slices.Contains(in.Tags[:i], tag) {
			return false
		}
	}
	if in.Kind == "lidarr" {
		if in.Is4K || in.MinimumAvailability != nil || in.SeriesType != nil || in.SeasonFolders != nil {
			return false
		}
		if !in.requestSettings() {
			return !*in.Default && !in.TagRequests && len(in.Tags) == 0
		}
		return in.QualityProfileID > 0 && in.MetadataProfileID > 0 && in.RootFolder != ""
	}
	if in.QualityProfileID < 1 || in.RootFolder == "" || in.MetadataProfileID != 0 {
		return false
	}
	if in.Kind == "radarr" {
		return in.MinimumAvailability != nil && slices.Contains([]string{"announced", "inCinemas", "released"}, *in.MinimumAvailability) && in.SeriesType == nil && in.SeasonFolders == nil
	}
	return in.MinimumAvailability == nil && in.SeriesType != nil && slices.Contains([]string{"standard", "daily", "anime"}, *in.SeriesType) && in.SeasonFolders != nil
}

// requestSettings reports whether any of what adding a title needs was chosen.
func (in *arrAppInput) requestSettings() bool {
	return in.QualityProfileID != 0 || in.MetadataProfileID != 0 || in.RootFolder != ""
}

// offeredBy reports whether the app still has the chosen profiles, folder
// and tags, if any were chosen.
func (in *arrAppInput) offeredBy(inspection arrapp.Inspection) bool {
	if !in.requestSettings() {
		return true
	}
	offers := func(profiles []arrapp.Profile, id int64) bool {
		return slices.ContainsFunc(profiles, func(p arrapp.Profile) bool { return p.ID == id })
	}
	if !offers(inspection.QualityProfiles, in.QualityProfileID) || in.MetadataProfileID != 0 && !offers(inspection.MetadataProfiles, in.MetadataProfileID) ||
		!slices.ContainsFunc(inspection.RootFolders, func(f arrapp.RootFolder) bool { return f.Path == in.RootFolder }) {
		return false
	}
	for _, tag := range in.Tags {
		if !slices.ContainsFunc(inspection.Tags, func(t arrapp.Tag) bool { return t.ID == tag }) {
			return false
		}
	}
	return true
}

func (a *App) createArrApp(w http.ResponseWriter, r *http.Request) {
	a.saveArrApp(w, r, 0)
}

func (a *App) updateArrApp(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("app"), 10, 64)
	if err != nil || id < 1 {
		if _, ok := a.require(w, r, "edit_arr_apps"); ok {
			fail(w, 404, "NOT_FOUND", "Resource not found")
		}
		return
	}
	a.saveArrApp(w, r, id)
}

// saveArrApp checks the connection and the chosen defaults against the
// real app, then stores them in one short transaction guarded by the
// revision the form was loaded with.
func (a *App) saveArrApp(w http.ResponseWriter, r *http.Request, id int64) {
	actor, ok := a.require(w, r, "edit_arr_apps")
	if !ok {
		return
	}
	var input arrAppInput
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !input.valid() || (id == 0) != (input.Revision == 0) || input.Revision < 0 || id == 0 && input.APIKey == "" {
		fail(w, 400, "INVALID_ARR_APP", "Complete every field with valid values")
		return
	}
	if err := a.arrAuthority(r.Context(), actor, bearer(r), "edit_arr_apps"); err != nil {
		domainError(w, err)
		return
	}
	address, key, stored, err := a.arrConnection(r.Context(), id, input.Kind, input.URL, input.APIKey)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	if input.RequestDeletion == "" {
		input.RequestDeletion = "mum"
		if stored != nil {
			input.RequestDeletion = stored.RequestDeletion
		}
	}
	if stored != nil && stored.Revision != input.Revision {
		domainError(w, ErrConflict)
		return
	}
	client, err := newArrClient(input.Kind, address, key, a.ProviderHTTP)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	inspection, err := client.Inspect(ctx)
	cancel()
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	if !input.offeredBy(inspection) {
		fail(w, 409, "ARR_DEFAULTS_CHANGED", "The profiles, root folder or tags are no longer on "+arrDefinition(input.Kind).Name+". Test again and choose them.")
		return
	}
	tags, _ := json.Marshal(input.Tags)
	var saved arrApp
	now := utcTimestamp(time.Now())
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "edit_arr_apps"); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_apps WHERE kind=? AND name=? AND id<>?)", input.Kind, input.Name, id).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return errArrNameTaken
		}
		if *input.Default {
			if _, err := tx.ExecContext(r.Context(), "UPDATE arr_apps SET is_default=0,revision=revision+1,updated_at=? WHERE kind=? AND is_4k=? AND is_default=1 AND id<>?", now, input.Kind, input.Is4K, id); err != nil {
				return err
			}
		}
		if id == 0 {
			result, err := tx.ExecContext(r.Context(), `INSERT INTO arr_apps(kind,name,url,api_key,is_default,enabled,quality_profile_id,metadata_profile_id,root_folder,tags,minimum_availability,series_type,season_folders,search_on_add,is_4k,tag_requests,request_deletion,link_url,version,created_at,updated_at) VALUES(?,?,?,?,?,?,nullif(?,0),nullif(?,0),nullif(?,''),?,?,?,?,?,?,?,?,?,?,?,?)`,
				input.Kind, input.Name, address, key, *input.Default, *input.Enabled, input.QualityProfileID, input.MetadataProfileID, input.RootFolder, string(tags), input.MinimumAvailability, input.SeriesType, input.SeasonFolders, *input.SearchOnAdd, input.Is4K, input.TagRequests, input.RequestDeletion, input.LinkURL, inspection.Version, now, now)
			if err != nil {
				return err
			}
			if id, err = result.LastInsertId(); err != nil {
				return err
			}
		} else {
			// The key and address were checked at this revision; any change since
			// then (including the key) makes this save a conflict.
			result, err := tx.ExecContext(r.Context(), `UPDATE arr_apps SET name=?,url=?,api_key=?,is_default=?,enabled=?,quality_profile_id=nullif(?,0),metadata_profile_id=nullif(?,0),root_folder=nullif(?,''),tags=?,minimum_availability=?,series_type=?,season_folders=?,search_on_add=?,is_4k=?,tag_requests=?,request_deletion=?,link_url=?,version=?,revision=revision+1,updated_at=? WHERE id=? AND kind=? AND revision=?`,
				input.Name, address, key, *input.Default, *input.Enabled, input.QualityProfileID, input.MetadataProfileID, input.RootFolder, string(tags), input.MinimumAvailability, input.SeriesType, input.SeasonFolders, *input.SearchOnAdd, input.Is4K, input.TagRequests, input.RequestDeletion, input.LinkURL, inspection.Version, now, id, input.Kind, input.Revision)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				return errors.Join(err, ErrConflict)
			}
		}
		if saved, err = scanArrApp(tx.QueryRowContext(r.Context(), "SELECT "+arrAppColumns+" FROM arr_apps WHERE id=?", id)); err != nil {
			return err
		}
		action := "arr.app.update"
		if input.Revision == 0 {
			action = "arr.app.create"
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, map[string]any{"app_id": id, "kind": input.Kind, "name": input.Name, "url": address, "is_4k": input.Is4K, "request_deletion": input.RequestDeletion, "key_changed": input.APIKey != "" && stored != nil})
	})
	if errors.Is(err, errArrNameTaken) {
		fail(w, 409, "NAME_TAKEN", "Another "+arrDefinition(input.Kind).Name+" app already has this name")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	status := 200
	if input.Revision == 0 {
		status = 201
	}
	a.announceKeepSearching()
	respond(w, status, map[string]any{"app": saved})
}

var errArrNameTaken = errors.New("name taken")

func (a *App) deleteArrApp(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "remove_arr_apps")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("app"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "Resource not found")
		return
	}
	var input struct {
		Revision int64 `json:"revision"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if input.Revision < 1 {
		fail(w, 400, "INVALID_ARR_APP", "Provide the app revision")
		return
	}
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, actor.UUID, bearer(r), "remove_arr_apps"); err != nil {
			return err
		}
		var kind, name, address string
		if err := tx.QueryRowContext(r.Context(), "SELECT kind,name,url FROM arr_apps WHERE id=?", id).Scan(&kind, &name, &address); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		result, err := tx.ExecContext(r.Context(), "DELETE FROM arr_apps WHERE id=? AND revision=?", id, input.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.app.delete", map[string]any{"app_id": id, "kind": kind, "name": name, "url": address})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"deleted": true})
}
