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
)

// arrServer is one Radarr or Sonarr server as the settings pages show it.
// The API key is never part of it: key_set only says one is stored.
type arrServer struct {
	ID                  int64   `json:"id"`
	Kind                string  `json:"kind"`
	Name                string  `json:"name"`
	URL                 string  `json:"url"`
	KeySet              bool    `json:"key_set"`
	Default             bool    `json:"is_default"`
	Enabled             bool    `json:"enabled"`
	QualityProfileID    int64   `json:"quality_profile_id"`
	RootFolder          string  `json:"root_folder"`
	Tags                []int64 `json:"tags"`
	MinimumAvailability *string `json:"minimum_availability"`
	SeriesType          *string `json:"series_type"`
	SeasonFolders       *bool   `json:"season_folders"`
	SearchOnAdd         bool    `json:"search_on_add"`
	Is4K                bool    `json:"is_4k"`
	TagRequests         bool    `json:"tag_requests"`
	LinkURL             string  `json:"link_url"`
	Version             string  `json:"version"`
	Revision            int64   `json:"revision"`
}

const arrServerColumns = `id,kind,name,url,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,series_type,season_folders,search_on_add,is_4k,tag_requests,link_url,version,revision`

func scanArrServer(row interface{ Scan(...any) error }) (arrServer, error) {
	var s arrServer
	var tags string
	var seasonFolders sql.NullBool
	if err := row.Scan(&s.ID, &s.Kind, &s.Name, &s.URL, &s.Default, &s.Enabled, &s.QualityProfileID, &s.RootFolder, &tags, &s.MinimumAvailability, &s.SeriesType, &seasonFolders, &s.SearchOnAdd, &s.Is4K, &s.TagRequests, &s.LinkURL, &s.Version, &s.Revision); err != nil {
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

func readArrServers(ctx context.Context, tx *sql.Tx) ([]arrServer, error) {
	rows, err := tx.QueryContext(ctx, "SELECT "+arrServerColumns+" FROM arr_servers ORDER BY kind,name COLLATE NOCASE,id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	servers := []arrServer{}
	for rows.Next() {
		s, err := scanArrServer(rows)
		if err != nil {
			return nil, err
		}
		servers = append(servers, s)
	}
	return servers, rows.Err()
}

// arrAuthority checks the caller is a signed-in administrator before any
// outbound request is made; writes check again in their own transaction.
func (a *App) arrAuthority(ctx context.Context, actor Principal, access string) error {
	tx, err := a.beginAdminRoleRead(ctx, actor.UUID, access)
	if err != nil {
		return err
	}
	return tx.Rollback()
}

func arrWriteAuthority(ctx context.Context, tx *sql.Tx, actor Principal, access string) error {
	if err := accountPreferenceAuthority(ctx, tx, actor.UUID, access); err != nil {
		return err
	}
	return requirePermission(ctx, tx, actor.UUID, "administrator")
}

func (a *App) listArrServers(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	tx, err := a.beginAdminRoleRead(r.Context(), actor.UUID, bearer(r))
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	servers, err := readArrServers(r.Context(), tx)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"servers": servers})
}

// arrConnection resolves the address and key a test or save uses. A stored
// key is reused only with the stored address, so it can never be sent to a
// different host; a new address needs the key entered again.
func (a *App) arrConnection(ctx context.Context, serverID int64, kind, rawURL, key string) (string, string, *arrServer, error) {
	rawURL = normalArrURL(rawURL)
	if serverID == 0 {
		return rawURL, key, nil, nil
	}
	var stored arrServer
	var storedKey string
	row := a.store.reader.QueryRowContext(ctx, "SELECT "+arrServerColumns+",api_key FROM arr_servers WHERE id=?", serverID)
	var tags string
	var seasonFolders sql.NullBool
	err := row.Scan(&stored.ID, &stored.Kind, &stored.Name, &stored.URL, &stored.Default, &stored.Enabled, &stored.QualityProfileID, &stored.RootFolder, &tags, &stored.MinimumAvailability, &stored.SeriesType, &seasonFolders, &stored.SearchOnAdd, &stored.Is4K, &stored.TagRequests, &stored.LinkURL, &stored.Version, &stored.Revision, &storedKey)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, ErrNotFound
	}
	if err != nil {
		return "", "", nil, err
	}
	if stored.Kind != kind {
		return "", "", nil, errArrInput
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
	case errors.Is(err, errArrInput):
		fail(w, 400, "INVALID_ARR_SERVER", arrMessage(kind, err))
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden), errors.Is(err, ErrConflict):
		domainError(w, err)
	default:
		fail(w, 502, "ARR_UNAVAILABLE", arrMessage(kind, err))
	}
}

func (a *App) testArrServer(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var input struct {
		ServerID int64  `json:"server_id"`
		Kind     string `json:"kind"`
		URL      string `json:"url"`
		APIKey   string `json:"api_key"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if _, known := arrAppName[input.Kind]; !known || input.ServerID < 0 {
		fail(w, 400, "INVALID_ARR_SERVER", "Choose Radarr or Sonarr")
		return
	}
	if err := a.arrAuthority(r.Context(), actor, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	address, key, _, err := a.arrConnection(r.Context(), input.ServerID, input.Kind, input.URL, input.APIKey)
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
	inspection, err := client.inspect(ctx)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	respond(w, 200, inspection)
}

type arrServerInput struct {
	Revision            int64   `json:"revision"`
	Kind                string  `json:"kind"`
	Name                string  `json:"name"`
	URL                 string  `json:"url"`
	APIKey              string  `json:"api_key"`
	Default             *bool   `json:"is_default"`
	Enabled             *bool   `json:"enabled"`
	QualityProfileID    int64   `json:"quality_profile_id"`
	RootFolder          string  `json:"root_folder"`
	Tags                []int64 `json:"tags"`
	MinimumAvailability *string `json:"minimum_availability"`
	SeriesType          *string `json:"series_type"`
	SeasonFolders       *bool   `json:"season_folders"`
	SearchOnAdd         *bool   `json:"search_on_add"`
	Is4K                bool    `json:"is_4k"`
	TagRequests         bool    `json:"tag_requests"`
	LinkURL             string  `json:"link_url"`
}

// valid checks the shape of a create or update before anything is contacted.
func (in *arrServerInput) valid() bool {
	in.Name = strings.TrimSpace(in.Name)
	if _, known := arrAppName[in.Kind]; !known || in.Name == "" || len(in.Name) > 100 || strings.ContainsFunc(in.Name, unicode.IsControl) ||
		in.Default == nil || in.Enabled == nil || in.SearchOnAdd == nil || in.QualityProfileID < 1 ||
		in.RootFolder == "" || len(in.RootFolder) > 1024 || in.Tags == nil || len(in.Tags) > 20 || len(in.APIKey) > 256 {
		return false
	}
	// The link address is optional; when given it must be a plain HTTP(S)
	// address, as people open it in their browser.
	if in.LinkURL = normalArrURL(in.LinkURL); in.LinkURL != "" && !validArrURL(in.LinkURL) {
		return false
	}
	for i, tag := range in.Tags {
		if tag < 1 || slices.Contains(in.Tags[:i], tag) {
			return false
		}
	}
	if in.Kind == "radarr" {
		return in.MinimumAvailability != nil && slices.Contains([]string{"announced", "inCinemas", "released"}, *in.MinimumAvailability) && in.SeriesType == nil && in.SeasonFolders == nil
	}
	return in.MinimumAvailability == nil && in.SeriesType != nil && slices.Contains([]string{"standard", "daily", "anime"}, *in.SeriesType) && in.SeasonFolders != nil
}

// offers reports whether the server still has the chosen profile, folder
// and tags.
func (in *arrServerInput) offeredBy(inspection arrInspection) bool {
	if !slices.ContainsFunc(inspection.QualityProfiles, func(p arrQualityProfile) bool { return p.ID == in.QualityProfileID }) ||
		!slices.ContainsFunc(inspection.RootFolders, func(f arrRootFolder) bool { return f.Path == in.RootFolder }) {
		return false
	}
	for _, tag := range in.Tags {
		if !slices.ContainsFunc(inspection.Tags, func(t arrTag) bool { return t.ID == tag }) {
			return false
		}
	}
	return true
}

func (a *App) createArrServer(w http.ResponseWriter, r *http.Request) {
	a.saveArrServer(w, r, 0)
}

func (a *App) updateArrServer(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("server"), 10, 64)
	if err != nil || id < 1 {
		if _, ok := a.require(w, r, "administrator"); ok {
			fail(w, 404, "NOT_FOUND", "Resource not found")
		}
		return
	}
	a.saveArrServer(w, r, id)
}

// saveArrServer checks the connection and the chosen defaults against the
// real server, then stores them in one short transaction guarded by the
// revision the form was loaded with.
func (a *App) saveArrServer(w http.ResponseWriter, r *http.Request, id int64) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	var input arrServerInput
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !input.valid() || (id == 0) != (input.Revision == 0) || input.Revision < 0 || id == 0 && input.APIKey == "" {
		fail(w, 400, "INVALID_ARR_SERVER", "Complete every field with valid values")
		return
	}
	if err := a.arrAuthority(r.Context(), actor, bearer(r)); err != nil {
		domainError(w, err)
		return
	}
	address, key, stored, err := a.arrConnection(r.Context(), id, input.Kind, input.URL, input.APIKey)
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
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
	inspection, err := client.inspect(ctx)
	cancel()
	if err != nil {
		arrFailure(w, input.Kind, err)
		return
	}
	if !input.offeredBy(inspection) {
		fail(w, 409, "ARR_DEFAULTS_CHANGED", "The quality profile, root folder or tags are no longer on "+arrAppName[input.Kind]+". Test again and choose them.")
		return
	}
	tags, _ := json.Marshal(input.Tags)
	var saved arrServer
	now := utcTimestamp(time.Now())
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM arr_servers WHERE kind=? AND name=? AND id<>?)", input.Kind, input.Name, id).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return errArrNameTaken
		}
		if *input.Default {
			if _, err := tx.ExecContext(r.Context(), "UPDATE arr_servers SET is_default=0,revision=revision+1,updated_at=? WHERE kind=? AND is_4k=? AND is_default=1 AND id<>?", now, input.Kind, input.Is4K, id); err != nil {
				return err
			}
		}
		if id == 0 {
			result, err := tx.ExecContext(r.Context(), `INSERT INTO arr_servers(kind,name,url,api_key,is_default,enabled,quality_profile_id,root_folder,tags,minimum_availability,series_type,season_folders,search_on_add,is_4k,tag_requests,link_url,version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				input.Kind, input.Name, address, key, *input.Default, *input.Enabled, input.QualityProfileID, input.RootFolder, string(tags), input.MinimumAvailability, input.SeriesType, input.SeasonFolders, *input.SearchOnAdd, input.Is4K, input.TagRequests, input.LinkURL, inspection.Version, now, now)
			if err != nil {
				return err
			}
			if id, err = result.LastInsertId(); err != nil {
				return err
			}
		} else {
			// The key and address were checked at this revision; any change since
			// then (including the key) makes this save a conflict.
			result, err := tx.ExecContext(r.Context(), `UPDATE arr_servers SET name=?,url=?,api_key=?,is_default=?,enabled=?,quality_profile_id=?,root_folder=?,tags=?,minimum_availability=?,series_type=?,season_folders=?,search_on_add=?,is_4k=?,tag_requests=?,link_url=?,version=?,revision=revision+1,updated_at=? WHERE id=? AND kind=? AND revision=?`,
				input.Name, address, key, *input.Default, *input.Enabled, input.QualityProfileID, input.RootFolder, string(tags), input.MinimumAvailability, input.SeriesType, input.SeasonFolders, *input.SearchOnAdd, input.Is4K, input.TagRequests, input.LinkURL, inspection.Version, now, id, input.Kind, input.Revision)
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				return errors.Join(err, ErrConflict)
			}
		}
		if err := ensureArrDefault(r.Context(), tx, input.Kind, now); err != nil {
			return err
		}
		if saved, err = scanArrServer(tx.QueryRowContext(r.Context(), "SELECT "+arrServerColumns+" FROM arr_servers WHERE id=?", id)); err != nil {
			return err
		}
		action := "arr.server.update"
		if input.Revision == 0 {
			action = "arr.server.create"
		}
		return auditDetails(r.Context(), tx, actor.UUID, action, map[string]any{"server_id": id, "kind": input.Kind, "name": input.Name, "url": address, "is_4k": input.Is4K, "key_changed": input.APIKey != "" && stored != nil})
	})
	if errors.Is(err, errArrNameTaken) {
		fail(w, 409, "NAME_TAKEN", "Another "+arrAppName[input.Kind]+" server already has this name")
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
	respond(w, status, map[string]any{"server": saved})
}

var errArrNameTaken = errors.New("name taken")

// ensureArrDefault keeps exactly one standard and one 4K default per kind
// while servers of that kind and quality exist: the oldest takes over when
// none is marked.
func ensureArrDefault(ctx context.Context, tx *sql.Tx, kind, now string) error {
	for _, fourK := range []bool{false, true} {
		if _, err := tx.ExecContext(ctx, `UPDATE arr_servers SET is_default=1,revision=revision+1,updated_at=? WHERE id=(SELECT min(id) FROM arr_servers WHERE kind=? AND is_4k=?)
		 AND NOT EXISTS(SELECT 1 FROM arr_servers WHERE kind=? AND is_4k=? AND is_default=1)`, now, kind, fourK, kind, fourK); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) deleteArrServer(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "administrator")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("server"), 10, 64)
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
		fail(w, 400, "INVALID_ARR_SERVER", "Provide the server revision")
		return
	}
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := arrWriteAuthority(r.Context(), tx, actor, bearer(r)); err != nil {
			return err
		}
		var kind, name, address string
		if err := tx.QueryRowContext(r.Context(), "SELECT kind,name,url FROM arr_servers WHERE id=?", id).Scan(&kind, &name, &address); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		result, err := tx.ExecContext(r.Context(), "DELETE FROM arr_servers WHERE id=? AND revision=?", id, input.Revision)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return errors.Join(err, ErrConflict)
		}
		if err := ensureArrDefault(r.Context(), tx, kind, utcTimestamp(time.Now())); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "arr.server.delete", map[string]any{"server_id": id, "kind": kind, "name": name, "url": address})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceKeepSearching()
	respond(w, 200, map[string]any{"deleted": true})
}
