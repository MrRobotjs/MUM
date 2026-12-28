package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type ManagedServer struct {
	ID              int64  `json:"id"`
	Name            string `json:"server_nickname"`
	ServerName      string `json:"server_name"`
	Type            string `json:"service_type"`
	URL             string `json:"url"`
	PublicURL       string `json:"public_url"`
	Active          bool   `json:"is_active"`
	CacheImages     bool   `json:"cache_images"`
	Color           string `json:"color"`
	ProviderEnabled bool   `json:"provider_enabled"`
	EffectiveActive bool   `json:"effective_active"`
	HasAPIKey       bool   `json:"has_api_key"`
	Version         string `json:"last_version"`
	// VersionCheck compares Version with the release MUM was tested against:
	// "tested", "newer", "older", or empty when either is unknown.
	VersionCheck    string `json:"version_check"`
	LastSync        string `json:"last_sync_at"`
	LastStatus      *bool  `json:"last_status"`
	LastStatusCheck string `json:"last_status_check"`
	Created         string `json:"created_at"`
	Updated         string `json:"updated_at"`
	Revision        int64  `json:"revision"`
	ConfigRevision  int64  `json:"-"`
	// SignInWaiting is set when someone without Administrator added the server
	// or changed its address or key: its answers say who signs in, so nobody
	// does through it until an administrator allows it.
	SignInWaiting bool `json:"sign_in_waiting"`
	// Capacity is the member count against the service's limit, for services
	// that have one; set by the server list and detail reads.
	Capacity *serverCapacity `json:"member_capacity,omitempty"`
	apiKey   string
}

const serverSelect = `SELECT s.id,s.server_nickname,coalesce(s.server_name,''),s.service_type,s.url,
 coalesce(s.public_url,''),s.is_active,coalesce(p.enabled,0),coalesce(s.api_key,''),
 coalesce(s.last_version,''),coalesce(s.last_sync_at,''),coalesce(s.created_at,''),coalesce(s.updated_at,''),s.revision,s.last_status,coalesce(s.last_status_check,''),s.config_revision,s.cache_images,s.color,s.sign_in_waiting
 FROM media_servers s LEFT JOIN provider_settings p ON p.provider_id=s.service_type`

type rowScanner interface{ Scan(...any) error }

func scanServer(row rowScanner) (ManagedServer, error) {
	var s ManagedServer
	err := row.Scan(&s.ID, &s.Name, &s.ServerName, &s.Type, &s.URL, &s.PublicURL, &s.Active, &s.ProviderEnabled, &s.apiKey, &s.Version, &s.LastSync, &s.Created, &s.Updated, &s.Revision, &s.LastStatus, &s.LastStatusCheck, &s.ConfigRevision, &s.CacheImages, &s.Color, &s.SignInWaiting)
	s.HasAPIKey = s.apiKey != ""
	s.EffectiveActive = s.Active && s.ProviderEnabled
	if definition, ok := providerDefinition(s.Type); ok {
		s.VersionCheck = versionCheck(definition.TestedVersion, s.Version)
	}
	return s, err
}
func (a *App) loadServer(ctx context.Context, id int64) (ManagedServer, error) {
	return scanServer(a.store.reader.QueryRowContext(ctx, serverSelect+" WHERE s.id=?", id))
}
func pathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(key), 10, 64)
	if err != nil || id <= 0 {
		fail(w, 400, "INVALID_ID", "Positive numeric ID required")
		return 0, false
	}
	return id, true
}
func domainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, ErrNotFound):
		fail(w, 404, "NOT_FOUND", "Resource not found")
	case errors.Is(err, errPermissionNotHeld):
		fail(w, 403, "PERMISSION_NOT_HELD", "You can only give or take away permissions you have yourself")
	case errors.Is(err, ErrForbidden):
		fail(w, 403, "FORBIDDEN", "Permission denied")
	case errors.Is(err, ErrConflict):
		fail(w, 409, "CONFLICT", "Resource changed, is in use, or is already linked")
	default:
		fail(w, 500, "PERSISTENCE_FAILED", "Could not save the operation")
	}
}

func (a *App) providers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_media_servers"); !ok {
		return
	}
	items := []map[string]any{}
	for _, def := range compiledProviders {
		var enabled bool
		var count int
		if err := a.store.reader.QueryRowContext(r.Context(), "SELECT enabled,(SELECT count(*) FROM media_servers WHERE service_type=?) FROM provider_settings WHERE provider_id=?", def.ID, def.ID).Scan(&enabled, &count); err != nil {
			domainError(w, err)
			return
		}
		capabilities := []string{"auth.api_key", "server.test", "libraries.read", "libraries.sync", "users.read", "users.sync"}
		capabilities = append(capabilities, "users.libraries.update")
		if catalogueSupported(def.ID) {
			capabilities = append(capabilities, "libraries.items.sync")
		}
		if supportsProvisioning(def.ID) {
			capabilities = append(capabilities, "users.provision", "invitations.redeem")
		}
		if supportsDownloadLabels(def.ID) {
			capabilities = append(capabilities, "labels.downloads.sync")
		}
		features := []mediaServiceFeature{}
		if m, ok := findMediaModule(def.ID); ok {
			capabilities, features = moduleCapabilities(m), moduleFeatures(m)
		}
		items = append(items, map[string]any{"id": def.ID, "name": def.Name, "description": def.Description, "tested_version": def.TestedVersion, "enabled": enabled, "server_count": count, "capabilities": capabilities, "features": features})
	}
	respond(w, 200, items)
}
func (a *App) setProviderEnabled(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "edit_media_servers")
	if !ok {
		return
	}
	id := r.PathValue("provider")
	if _, ok := providerDefinition(id); !ok {
		fail(w, 404, "UNKNOWN_PROVIDER", "Provider not implemented")
		return
	}
	enabled := strings.HasSuffix(r.URL.Path, "/enable")
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := requirePermission(r.Context(), tx, p.UUID, "edit_media_servers"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE provider_settings SET enabled=? WHERE provider_id=?", enabled, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(r.Context(), "UPDATE media_servers SET revision=revision+1 WHERE service_type=?", id); err != nil {
			return err
		}
		if err := reconcileAutomaticActivity(r.Context(), tx); err != nil {
			return err
		}
		return auditAction(r.Context(), tx, p.UUID, "provider.state.change")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.tasksChanged()
	respond(w, 200, map[string]any{"id": id, "enabled": enabled})
}

// serverReaders see which servers there are. Only View Media Servers shows more
// than their name and kind (visibleTo).
var serverReaders = []string{"view_media_servers", "view_streams", "view_history", "view_libraries"}

// visibleTo is the server as the account may see it: where it is, how it is
// doing and its settings are for View Media Servers.
func (s ManagedServer) visibleTo(p Principal) ManagedServer {
	if p.can("view_media_servers") {
		return s
	}
	return ManagedServer{ID: s.ID, Name: s.Name, Type: s.Type, Active: s.Active, Color: s.Color, ProviderEnabled: s.ProviderEnabled, EffectiveActive: s.EffectiveActive}
}

func (a *App) listServers(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireAny(w, r, serverReaders...)
	if !ok {
		return
	}
	where := " WHERE 1=1"
	args := []any{}
	if provider := r.PathValue("provider"); provider != "" {
		if _, ok := providerDefinition(provider); !ok {
			fail(w, 404, "UNKNOWN_PROVIDER", "Provider not implemented")
			return
		}
		where += " AND s.service_type=?"
		args = append(args, provider)
	} else if provider := r.URL.Query().Get("service_type"); provider != "" {
		where += " AND s.service_type=?"
		args = append(args, provider)
	}
	if r.URL.Query().Get("active_only") == "true" {
		where += " AND s.is_active=1 AND p.enabled=1"
	}
	items, err := a.readServers(r.Context(), where, args...)
	if err != nil {
		domainError(w, err)
		return
	}
	for i := range items {
		items[i] = items[i].visibleTo(p)
	}
	respond(w, 200, items)
}

// readServers reads the media servers with their member counts; where narrows
// them down.
func (a *App) readServers(ctx context.Context, where string, args ...any) ([]ManagedServer, error) {
	rows, err := a.store.reader.QueryContext(ctx, serverSelect+where+" ORDER BY s.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ManagedServer{}
	for rows.Next() {
		s, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	a.refreshPlexCounts(ctx, items)
	for i := range items {
		if items[i].Capacity, err = a.serverCapacity(ctx, a.store.reader, items[i]); err != nil {
			return nil, err
		}
	}
	return items, nil
}
func (a *App) getServer(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireAny(w, r, serverReaders...)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	s, err := a.loadServer(r.Context(), id)
	if err != nil {
		domainError(w, err)
		return
	}
	a.refreshPlexCounts(r.Context(), []ManagedServer{s})
	if s.Capacity, err = a.serverCapacity(r.Context(), a.store.reader, s); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, s.visibleTo(p))
}

type serverInput struct {
	Name      *string `json:"server_nickname"`
	Type      *string `json:"service_type"`
	URL       *string `json:"url"`
	APIKey    *string `json:"api_key"`
	PublicURL *string `json:"public_url"`
	Active    *bool   `json:"is_active"`
	Color     *string `json:"color"`
	Revision  *int64  `json:"revision"`
	// AllowSignIn lets people sign in through a waiting server.
	AllowSignIn bool `json:"allow_sign_in"`
}

type nicknameConflict struct{ name, kind string }

func validServerColor(color string) bool {
	if color == "" {
		return true
	}
	if len(color) != 7 || color[0] != '#' {
		return false
	}
	for _, c := range color[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

func (e *nicknameConflict) Error() string { return "server URL nickname already in use" }

func serverNicknameSlug(name string) (string, bool) {
	name = strings.TrimSpace(name)
	hasAlphanumeric := false
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			hasAlphanumeric = true
		case c == ' ', c == '-', c == '_', c == '+':
		default:
			return "", false
		}
	}
	return strings.ToLower(strings.Join(strings.Fields(name), "-")), hasAlphanumeric
}

func validPublicURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	return err == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.Fragment == ""
}
func (a *App) saveServer(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "edit_media_servers")
	if !ok {
		return
	}
	var input serverInput
	if !decodeBody(w, r, &input) {
		return
	}
	create := r.Method == "POST"
	s := ManagedServer{Active: true, CacheImages: true}
	if !create {
		id, ok := pathID(w, r, "server")
		if !ok {
			return
		}
		var err error
		s, err = a.loadServer(r.Context(), id)
		if err != nil {
			domainError(w, err)
			return
		}
	}
	previousName, previousURL, previousKey := s.Name, s.URL, s.apiKey
	if input.AllowSignIn {
		if !p.Admin {
			fail(w, 403, "FORBIDDEN", "Only an administrator can allow sign-in with a server")
			return
		}
		// What is allowed is the address the administrator saw.
		if input.Revision == nil {
			fail(w, 400, "SERVER_REVISION_REQUIRED", "Give the server's revision to allow sign-in with it")
			return
		}
	}
	if input.Name != nil {
		s.Name = strings.TrimSpace(*input.Name)
	}
	if input.Type != nil {
		if !create && s.Type != *input.Type {
			fail(w, 400, "IMMUTABLE_PROVIDER", "Create another server to change its provider")
			return
		}
		s.Type = *input.Type
	}
	if provider := r.PathValue("provider"); provider != "" {
		if s.Type != "" && s.Type != provider {
			fail(w, 400, "PROVIDER_MISMATCH", "Provider does not match request path")
			return
		}
		s.Type = provider
	}
	if input.URL != nil {
		s.URL = strings.TrimRight(strings.TrimSpace(*input.URL), "/")
	}
	if input.APIKey != nil {
		s.apiKey = *input.APIKey
	} else if !create && !p.Admin && s.URL != previousURL && s.apiKey != "" {
		// The saved key would be sent to the new address.
		fail(w, 400, "API_KEY_REQUIRED", "Enter the server's key again to change its address")
		return
	}
	if input.PublicURL != nil {
		s.PublicURL = *input.PublicURL
	}
	if input.Active != nil {
		s.Active = *input.Active
	}
	if input.Color != nil {
		s.Color = strings.ToLower(*input.Color)
	}
	if !validServerColor(s.Color) {
		fail(w, 400, "INVALID_SERVER_COLOR", "Color must be a six-digit hexadecimal color")
		return
	}
	if s.Name == "" || len(s.Name) > 100 || len(s.URL) > 512 || !validPublicURL(s.PublicURL) {
		fail(w, 400, "INVALID_SERVER", "Valid server name and URLs required")
		return
	}
	slug, validNickname := serverNicknameSlug(s.Name)
	if !validNickname && (create || s.Name != previousName) {
		fail(w, 400, "INVALID_SERVER_NICKNAME", "Use letters, numbers, spaces, hyphens, underscores or plus signs, including at least one letter or number.")
		return
	}
	if err := validateProviderConfig(ProviderConfig{s.Type, s.URL, s.apiKey}); err != nil {
		fail(w, 400, "INVALID_SERVER", err.Error())
		return
	}
	if input.Revision != nil && *input.Revision != s.Revision {
		domainError(w, ErrConflict)
		return
	}
	now := utcTimestamp(time.Now())
	monitoringDefault := false
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := requirePermission(r.Context(), tx, p.UUID, "edit_media_servers"); err != nil {
			return err
		}
		administrator, err := hasPermission(r.Context(), tx, p.UUID, "administrator")
		if err != nil {
			return err
		}
		if input.AllowSignIn && !administrator {
			return ErrForbidden
		}
		wasWaiting := s.SignInWaiting
		if create || input.AllowSignIn || s.URL != previousURL || s.apiKey != previousKey {
			s.SignInWaiting = !administrator
		}
		rows, err := tx.QueryContext(r.Context(), "SELECT server_nickname,service_type FROM media_servers WHERE id!=?", s.ID)
		if err != nil {
			return err
		}
		var conflict *nicknameConflict
		for rows.Next() {
			var name, kind string
			if err = rows.Scan(&name, &kind); err != nil {
				break
			}
			existing, valid := serverNicknameSlug(name)
			if valid && validNickname && kind == s.Type && existing == slug {
				conflict = &nicknameConflict{name, kind}
				break
			}
		}
		if closeErr := errors.Join(err, rows.Err(), rows.Close()); closeErr != nil {
			return closeErr
		}
		if conflict != nil && (create || s.Name != previousName) {
			return conflict
		}
		if create {
			result, err := tx.ExecContext(r.Context(), `INSERT INTO media_servers(server_nickname,service_type,url,api_key,public_url,is_active,created_at,updated_at,cache_images,color,sign_in_waiting) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, s.Name, s.Type, s.URL, s.apiKey, s.PublicURL, s.Active, now, now, s.CacheImages, s.Color, s.SignInWaiting)
			if err != nil {
				return err
			}
			s.ID, err = result.LastInsertId()
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(r.Context(), "UPDATE provider_settings SET enabled=1 WHERE provider_id=?", s.Type); err != nil {
				return err
			}
			// Owner-added supported sources monitor by default (user policy).
			// Persist the current owner's authority and exact configuration in the
			// creation transaction; delegated additions still require owner review.
			if s.Active && activitySupported(s.Type) {
				if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "edit_media_servers"); err != nil {
					return err
				}
				current, err := loadPrincipal(r.Context(), tx, p.UUID)
				if err != nil {
					return err
				}
				if current.Kind == "owner" {
					if _, err := tx.ExecContext(r.Context(), `UPDATE activity_monitor_schedules SET socket_enabled=1,socket_revision=socket_revision+1,enabled=1,authorized_by=?,configured_server_revision=(SELECT config_revision FROM media_servers WHERE id=?),next_run_at=?,revision=revision+1 WHERE server_id=?`, p.UUID, s.ID, now, s.ID); err != nil {
						return err
					}
					if err := activityMonitorAudit(r.Context(), tx, p.UUID, "activity.monitor.default", s.ID, "OWNER_SOURCE_ADDED"); err != nil {
						return err
					}
					monitoringDefault = true
				}
			}
		} else {
			result, err := tx.ExecContext(r.Context(), `UPDATE media_servers SET server_nickname=?,url=?,api_key=?,public_url=?,is_active=?,color=?,sign_in_waiting=?,updated_at=?,revision=revision+1,last_status=NULL,last_status_check=NULL,last_status_error=NULL WHERE id=? AND revision=?`, s.Name, s.URL, s.apiKey, s.PublicURL, s.Active, s.Color, s.SignInWaiting, now, s.ID, s.Revision)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrConflict
			}
			// Whose Plex account owns the server is read again: until now a
			// server nobody vouched for said it.
			if wasWaiting && !s.SignInWaiting && s.Type == "plex" {
				if _, err := tx.ExecContext(r.Context(), "UPDATE service_accounts SET external_account_id=NULL WHERE server_id=? AND external_user_id=?", s.ID, plexOwnerAccountID); err != nil {
					return err
				}
			}
		}
		if err := reconcileAutomaticActivity(r.Context(), tx); err != nil {
			return err
		}
		if input.AllowSignIn {
			if err := auditDetails(r.Context(), tx, p.UUID, "server.sign_in.allow", map[string]any{"server_id": s.ID}); err != nil {
				return err
			}
		}
		return auditAction(r.Context(), tx, p.UUID, "server.save")
	})
	if err != nil {
		if conflict, ok := errors.AsType[*nicknameConflict](err); ok {
			kind := conflict.kind
			if def, ok := providerDefinition(kind); ok {
				kind = def.Name
			}
			fail(w, 409, "SERVER_NICKNAME_CONFLICT", fmt.Sprintf("This nickname would use the same URL as %q (%s). Choose a different nickname.", conflict.name, kind))
			return
		}
		domainError(w, err)
		return
	}
	a.logger.Info("Server saved", "server_id", s.ID, "provider", s.Type, "created", create)
	if !create {
		a.imageCache.clear(s.ID)
		if a.diskImages != nil {
			if err := a.diskImages.renameServer(s.ID, s.Type, s.Name); err != nil {
				a.logger.Warn("Could not rename image cache folder", "server_id", s.ID, "error", err)
			}
		}
	}
	if monitoringDefault {
		a.logger.Info("Activity monitoring enabled by default", "server_id", s.ID, "provider", s.Type, "interval_seconds", 30)
	}
	saved, err := a.loadServer(r.Context(), s.ID)
	if err != nil {
		domainError(w, err)
		return
	}
	a.tasksChanged()
	status := 200
	if create {
		status = 201
	}
	respond(w, status, saved)
}
func (a *App) deleteServer(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "remove_media_servers")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := requirePermission(r.Context(), tx, p.UUID, "remove_media_servers"); err != nil {
			return err
		}
		for _, table := range []string{"service_accounts", "media_libraries", "media_stream_history", "log_entries", "notifications", "invite_servers", "invite_server_features", "invitation_grants", "provisioning_steps"} {
			var count int
			if err := tx.QueryRowContext(r.Context(), "SELECT count(*) FROM "+table+" WHERE server_id=?", id).Scan(&count); err != nil {
				return err
			}
			if count != 0 {
				return ErrConflict
			}
		}
		// A plan in use keeps its servers; an archived one lets them go.
		var planned bool
		if err := tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM plan_servers s JOIN plans p ON p.id=s.plan_id WHERE s.server_id=? AND p.archived_at IS NULL)", id).Scan(&planned); err != nil {
			return err
		}
		if planned {
			return ErrConflict
		}
		result, err := tx.ExecContext(r.Context(), "DELETE FROM media_servers WHERE id=?", id)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		return auditAction(r.Context(), tx, p.UUID, "server.delete")
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.imageCache.clear(id)
	a.tasksChanged()
	if a.diskImages != nil {
		if err := a.diskImages.clear(id); err != nil {
			a.logger.Warn("Could not clear removed server image cache", "server_id", id, "error", err)
		}
	}
	respond(w, 200, map[string]bool{"success": true})
}
func (a *App) testProviderConnection(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "edit_media_servers"); !ok {
		return
	}
	var input struct {
		URL    string `json:"url"`
		APIKey string `json:"api_key"`
	}
	if !decodeBody(w, r, &input) {
		return
	}
	provider, err := newServerConnection(ProviderConfig{r.PathValue("provider"), strings.TrimRight(input.URL, "/"), input.APIKey}, a.ProviderHTTP)
	if err != nil {
		fail(w, 400, "INVALID_SERVER", err.Error())
		return
	}
	info, err := provider.Test(r.Context())
	if err != nil {
		fail(w, 502, "UPSTREAM_FAILED", err.Error())
		return
	}
	respond(w, 200, map[string]any{"success": true, "message": "Connected to " + info.Name, "server": info})
}
func (a *App) testSavedServer(w http.ResponseWriter, r *http.Request) {
	p, ok := a.require(w, r, "edit_media_servers")
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"expected_server_revision"`
	}
	if r.ContentLength != 0 {
		if !decodeStrictBody(w, r, &input) {
			return
		}
		if input.Revision == nil || *input.Revision < 0 {
			fail(w, 400, "INVALID_REVISION", "Use a current server revision")
			return
		}
	}
	s, err := a.loadServer(r.Context(), id)
	if err != nil {
		domainError(w, err)
		return
	}
	if input.Revision != nil && *input.Revision != s.Revision {
		domainError(w, ErrConflict)
		return
	}
	provider, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
	if err != nil {
		fail(w, 400, "INVALID_SERVER", err.Error())
		return
	}
	info, probeErr := provider.Test(r.Context())
	checkedAt := utcTimestamp(time.Now())
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := sessionPermission(r.Context(), tx, p.UUID, bearer(r), "edit_media_servers"); err != nil {
			return err
		}
		result, err := tx.ExecContext(r.Context(), `UPDATE media_servers SET server_name=CASE WHEN ? THEN ? ELSE server_name END,last_version=CASE WHEN ? THEN ? ELSE last_version END,last_status=?,last_status_check=? WHERE id=? AND revision=?`, probeErr == nil, info.Name, probeErr == nil, info.Version, probeErr == nil, checkedAt, s.ID, s.Revision)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrConflict
		}
		return nil
	})
	if err != nil {
		domainError(w, err)
		return
	}
	a.announceServerHealth(true)
	if probeErr != nil {
		fail(w, 502, "UPSTREAM_FAILED", probeErr.Error())
		return
	}
	respond(w, 200, map[string]any{"success": true, "server": info, "server_id": s.ID, "revision": s.Revision, "checked_at": checkedAt})
}

// syncPermissions are what reading a server's libraries, its users or both
// needs.
func syncPermissions(libraries, users bool) []string {
	needed := []string{}
	if libraries {
		needed = append(needed, "sync_libraries")
	}
	if users {
		needed = append(needed, "edit_media_servers")
	}
	return needed
}

// checkServerSyncAuthority admits a scheduled run, a plan's own run, or a
// session with every one of the permissions.
func checkServerSyncAuthority(ctx context.Context, tx *sql.Tx, actor, access string, permissions []string, claim *serverRefreshClaim) error {
	if busy, err := editSourceBusy(ctx, tx, 0, ""); err != nil {
		return err
	} else if busy {
		return ErrConflict
	}
	if claim != nil {
		if actor != claim.Actor || access != "" {
			return ErrForbidden
		}
		if err := checkServerRefreshClaim(ctx, tx, claim); err != nil {
			return err
		}
	} else if err := sessionOrPlanAuthority(ctx, tx, actor, access); err != nil {
		return err
	}
	for _, name := range permissions {
		if err := requirePermission(ctx, tx, actor, name); err != nil {
			return err
		}
	}
	return nil
}
func (a *App) readServerSyncAuthority(ctx context.Context, actor, access string, permissions []string, s ManagedServer, claim *serverRefreshClaim) error {
	if claim != nil && claim.Server != s.ID {
		return ErrForbidden
	}
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = checkServerSyncAuthority(ctx, tx, actor, access, permissions, claim); err != nil {
		return err
	}
	return tx.Commit()
}
func (a *App) syncServer(ctx context.Context, actor, access string, s ManagedServer, libraries, users bool) (map[string]int, error) {
	return a.syncServerClaimed(ctx, actor, access, s, libraries, users, nil)
}
func (a *App) syncServerClaimed(ctx context.Context, actor, access string, s ManagedServer, libraries, users bool, claim *serverRefreshClaim) (receipt map[string]int, outcome error) {
	permissions, started := syncPermissions(libraries, users), time.Now()
	a.logger.Debug("Provider sync started", "server_id", s.ID, "provider", s.Type, "libraries", libraries, "users", users)
	defer func() {
		if outcome != nil {
			a.logger.Warn("Provider sync failed", "server_id", s.ID, "provider", s.Type, "code", consoleErrorCode(outcome), "duration_ms", time.Since(started).Milliseconds())
		} else {
			a.logger.Info("Provider sync completed", "server_id", s.ID, "provider", s.Type, "libraries", receipt["libraries"], "users", receipt["users"], "added", receipt["added"], "updated", receipt["updated"], "removed", receipt["removed"], "duration_ms", time.Since(started).Milliseconds())
		}
	}()
	if !s.EffectiveActive {
		return nil, ErrConflict
	}
	if err := a.readServerSyncAuthority(ctx, actor, access, permissions, s, claim); err != nil {
		return nil, err
	}
	provider, err := newServerConnection(ProviderConfig{s.Type, s.URL, s.apiKey}, a.ProviderHTTP)
	if err != nil {
		return nil, err
	}
	var libs []ProviderLibrary
	var accounts []ProviderUser
	// Fetch and validate the complete requested snapshot before any writes.
	if libraries {
		libs, err = provider.Libraries(ctx)
		if err != nil {
			return nil, err
		}
		if counter, ok := provider.module().(libraryCounter); ok {
			if err = counter.CountLibraries(ctx, libs); err != nil {
				return nil, err
			}
			if libs, err = validateLibraries(libs); err != nil {
				return nil, err
			}
		}
	}
	// The saved list is as recent as the moment its read began.
	observed := time.Now()
	if users {
		var reader libraryAwareUserReader
		if libraries {
			reader, _ = provider.module().(libraryAwareUserReader)
		}
		if reader != nil {
			rows, readErr := reader.UsersWithLibraries(ctx, libs)
			if accounts, err = nil, readErr; err == nil {
				accounts, err = validateUsers(rows)
			}
		} else {
			accounts, err = provider.Users(ctx)
		}
		if err != nil {
			return nil, err
		}
		accounts, err = validateUsers(accounts)
		if err != nil {
			return nil, err
		}
	}
	added, updated, removed := 0, 0, 0
	var changes []syncAccountChange
	err = a.store.write(ctx, func(tx *sql.Tx) error {
		added, updated, removed, changes = 0, 0, 0, nil
		if err := checkServerSyncAuthority(ctx, tx, actor, access, permissions, claim); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_servers s JOIN provider_settings p ON p.provider_id=s.service_type WHERE s.id=? AND s.revision=? AND s.is_active=1 AND p.enabled=1)`, s.ID, s.Revision).Scan(&active); err != nil {
			return err
		}
		if !active {
			return ErrConflict
		}
		now := utcTimestamp(time.Now())
		var badgeChanges []badgeChange
		if libraries {
			if _, err := tx.ExecContext(ctx, "UPDATE media_libraries SET is_available=0 WHERE server_id=?", s.ID); err != nil {
				return err
			}
			for _, lib := range libs {
				var scanned any
				if lib.ScannedAt != nil {
					scanned = utcTimestamp(*lib.ScannedAt)
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO media_libraries(internal_id,server_id,external_id,name,library_type,item_count,child_item_count,server_scanned_at,server_reads,server_last_read_on,last_scanned,is_available) VALUES(?,?,?,?,?,?,?,?,?,nullif(?,''),?,1)
			 ON CONFLICT(server_id,external_id) DO UPDATE SET name=excluded.name,library_type=excluded.library_type,item_count=excluded.item_count,child_item_count=excluded.child_item_count,server_scanned_at=excluded.server_scanned_at,server_reads=excluded.server_reads,server_last_read_on=excluded.server_last_read_on,last_scanned=excluded.last_scanned,updated_at=excluded.last_scanned,is_available=1`, newUUID(), s.ID, lib.ID, lib.Name, lib.Type, lib.ItemCount, lib.ChildCount, scanned, lib.Reads, lib.LastReadOn, now); err != nil {
					return err
				}
			}
		}
		if users {
			priorActive := map[string]bool{}
			rows, err := tx.QueryContext(ctx, "SELECT external_user_id FROM service_accounts WHERE server_id=? AND is_active=1", s.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var external sql.NullString
				if err := rows.Scan(&external); err != nil {
					rows.Close()
					return err
				}
				removed++
				if external.Valid {
					priorActive[external.String] = true
				}
			}
			if err := errors.Join(rows.Err(), rows.Close()); err != nil {
				return err
			}
			var mappingBefore int64
			if err := tx.QueryRowContext(ctx, "SELECT coalesce((SELECT mapping_revision FROM media_activity_state WHERE server_id=?),0)", s.ID).Scan(&mappingBefore); err != nil {
				return err
			}
			// What this service's module says about synced accounts.
			rules := moduleRules(s.Type)
			avatars, _ := rules.(syncedAvatarReader)
			identities, _ := rules.(syncedIdentityReader)
			emails, _ := rules.(incompleteEmailReporter)
			seen := make([]string, 0, len(accounts))
			for _, account := range accounts {
				seen = append(seen, account.ID)
				if _, err := tx.ExecContext(ctx, "DELETE FROM edit_removed_identities WHERE server_id=? AND external_user_id=?", s.ID, account.ID); err != nil {
					return err
				}
				var uuid string
				var stored storedSyncAccount
				wasActive := priorActive[account.ID]
				err := tx.QueryRowContext(ctx, "SELECT uuid,removed_at IS NOT NULL,external_username,external_email,allowed_library_ids,service_settings,is_active,allow_downloads,external_avatar_url,service_join_date,external_user_alt_id,external_account_id FROM service_accounts WHERE server_id=? AND external_user_id=?", s.ID, account.ID).Scan(&uuid, &stored.Removed, &stored.Name, &stored.Email, &stored.Libraries, &stored.Settings, &stored.Active, &stored.Downloads, &stored.Avatar, &stored.Joined, &stored.AltID, &stored.AccountID)
				isNew := errors.Is(err, sql.ErrNoRows)
				if isNew {
					added++
					uuid = newUUID()
					if _, err := tx.ExecContext(ctx, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", uuid); err != nil {
						return err
					}
				} else if err != nil {
					return err
				}
				if wasActive && account.Active {
					removed--
				}
				allowed, _ := json.Marshal(account.LibraryIDs)
				policy := map[string]bool{"all_libraries": account.AllLibraries, "library_policy_known": true}
				knownDownloads, allowDownloads := false, false
				if account.Access != nil {
					policy["library_policy_known"] = account.Access.LibrariesKnown
					policy["download_policy_known"] = account.Access.DownloadsKnown
					if account.Access.RestrictionsKnown {
						policy["content_restrictions_present"] = account.Access.ContentRestricted
						policy["explicit_hidden"] = account.Access.ExplicitHidden
					}
					knownDownloads = account.Access.DownloadsKnown
					allowDownloads = account.Access.AllowDownloads
					policy["live_tv_known"] = account.Access.LiveTVKnown
					if account.Access.LiveTVKnown {
						policy["allow_live_tv"] = account.Access.AllowLiveTV
					}
				}
				// Plex Home members count toward Plex's separate Home limit; only
				// Plex reports relationships.
				if account.Relationship != nil {
					policy["plex_home"] = account.Relationship.Home
				}
				settings, _ := json.Marshal(policy)
				avatar, joined, avatarKnown := "", "", false
				if account.Profile != nil {
					avatarKnown = avatars != nil && account.Profile.AvatarKnown
					if avatars != nil {
						avatar = avatars.SyncedAvatar(account.Profile.AvatarURL)
					}
					if value, err := time.Parse(time.RFC3339, account.Profile.JoinDate); err == nil {
						joined = value.UTC().Format(time.RFC3339)
					}
				}
				if emails != nil && emails.EmailsIncomplete() && account.Email == "" && stored.Email.Valid {
					account.Email = stored.Email.String
				}
				// Only Plex reports other IDs: the plex.tv account UUID, and the
				// owner's plex.tv account ID (the server calls the owner 1).
				alt, cloudID := "", ""
				if identities != nil {
					alt, cloudID = identities.SyncedIdentity(account)
				}
				incoming := syncedAccount{AltID: alt, AccountID: cloudID, Name: account.Name, Email: account.Email, Libraries: string(allowed), Settings: string(settings), Active: account.Active, DownloadsKnown: knownDownloads, Downloads: allowDownloads, Avatar: avatar, AvatarKnown: avatarKnown, Joined: joined}
				// Only an account whose stored details differ is rewritten and
				// counted: rewriting unchanged accounts would look like a change
				// to everything that watches them.
				write := true
				if !isNew {
					fields := stored.changedFields(incoming)
					write = len(fields) > 0
					if write {
						updated++
						changes = append(changes, syncAccountChange{account.ID, fields})
					}
				}
				if write {
					// Missing optional fields are not evidence of removal. In particular,
					// providers without profile discovery must preserve verified metadata.
					_, err = tx.ExecContext(ctx, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,external_email,allowed_library_ids,service_settings,is_active,created_at,updated_at,allow_downloads,external_avatar_url,service_join_date,external_user_alt_id,external_account_id)
				 VALUES(?,?,?,?,?,?,?,?,?,?,?,nullif(?,''),nullif(?,''),nullif(?,''),nullif(?,'')) ON CONFLICT(server_id,external_user_id) DO UPDATE SET removed_at=NULL,external_username=excluded.external_username,external_email=excluded.external_email,allowed_library_ids=excluded.allowed_library_ids,service_settings=excluded.service_settings,is_active=excluded.is_active,updated_at=excluded.updated_at,allow_downloads=CASE WHEN ? THEN excluded.allow_downloads ELSE service_accounts.allow_downloads END,external_avatar_url=CASE WHEN ? THEN excluded.external_avatar_url ELSE coalesce(excluded.external_avatar_url,service_accounts.external_avatar_url) END,service_join_date=coalesce(excluded.service_join_date,service_accounts.service_join_date),external_user_alt_id=coalesce(excluded.external_user_alt_id,service_accounts.external_user_alt_id),external_account_id=coalesce(excluded.external_account_id,service_accounts.external_account_id)`, uuid, s.ID, account.ID, account.Name, account.Email, string(allowed), string(settings), account.Active, now, now, allowDownloads, avatar, joined, alt, cloudID, knownDownloads, avatarKnown)
					if err != nil {
						return err
					}
				}
				// How the account stands on its server is read fresh each sync; it
				// says nothing about the account's details, so it is not a change.
				if _, err := tx.ExecContext(ctx, "UPDATE service_accounts SET server_standing=nullif(?1,'') WHERE server_id=?2 AND external_user_id=?3 AND server_standing IS NOT nullif(?1,'')", account.Standing, s.ID, account.ID); err != nil {
					return err
				}
				// A removed account that is back on the server returns to its person;
				// the log says why someone without access is active again.
				if !isNew && stored.Removed {
					details, _ := json.Marshal(map[string]any{"server_id": s.ID, "service_uuid": uuid})
					if _, err := tx.ExecContext(ctx, `INSERT INTO audit_events(actor_uuid,action,details,occurred_at) SELECT nullif(?,''),'account.access.regained',?,? WHERE EXISTS(SELECT 1 FROM service_links WHERE service_uuid=? AND link_kind='owner')`, actor, string(details), now, uuid); err != nil {
						return err
					}
				}
				if listOnlyLibraries(s.Type) && !isNew {
					if err := releaseKeptAllLibraries(ctx, tx, s.ID, uuid, stored.Libraries, account.LibraryIDs); err != nil {
						return err
					}
				}
				changed, err := reconcileServiceBadges(ctx, tx, s.Type, uuid, account)
				if err != nil {
					return err
				}
				badgeChanges = append(badgeChanges, changed...)
			}
			// Accounts missing from this snapshot are marked inactive and, unless
			// they are invitations still awaiting acceptance or accounts whose
			// access MUM disabled, removed. Accounts in the snapshot are left
			// alone, so an unchanged sync changes nothing. Removed accounts keep
			// their records and history.
			missing, _ := json.Marshal(seen)
			if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET is_active=0,removed_at=CASE WHEN coalesce(json_extract(service_settings,'$.invitation_pending'),0)=1 OR EXISTS(SELECT 1 FROM service_access_suspensions x WHERE x.service_uuid=service_accounts.uuid) THEN removed_at ELSE coalesce(removed_at,?) END WHERE server_id=? AND NOT (? AND coalesce(json_extract(service_settings,'$.activity_observed'),0)=1) AND (external_user_id IS NULL OR external_user_id NOT IN (SELECT value FROM json_each(?))) AND (is_active=1 OR (removed_at IS NULL AND coalesce(json_extract(service_settings,'$.invitation_pending'),0)<>1))`, now, s.ID, sharesServer(s.Type), string(missing)); err != nil {
				return err
			}
			if err := reconcileAccessSuspensions(ctx, tx, actor, s.ID, accounts, now); err != nil {
				return err
			}
			if _, err := adoptServerAccounts(ctx, tx, actor, s.ID, now); err != nil {
				return err
			}
			// A complete member list replaces a "full" answer from the server:
			// the count decides again from here.
			if _, err := tx.ExecContext(ctx, "UPDATE media_servers SET member_limit_reached=0 WHERE id=? AND member_limit_reached=1", s.ID); err != nil {
				return err
			}
			// When accounts really changed, stream readings taken before the sync
			// no longer say who is watching; ask for a fresh reading right away
			// instead of waiting for the next scheduled check.
			if _, err := tx.ExecContext(ctx, `UPDATE activity_monitor_schedules SET next_run_at=strftime('%Y-%m-%dT%H:%M:%fZ','now'),revision=revision+1 WHERE server_id=? AND enabled=1 AND run_state<>'running' AND (SELECT mapping_revision FROM media_activity_state WHERE server_id=?)<>?`, s.ID, s.ID, mappingBefore); err != nil {
				return err
			}
			// Accounts seen only in the server's own activity are outside the
			// cloud friend list. Preserve them without claiming that an absent
			// friend is a deleted account.
			if sharesServer(s.Type) {
				var preserved int
				if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM service_accounts WHERE server_id=? AND is_active=1 AND coalesce(json_extract(service_settings,'$.activity_observed'),0)=1`, s.ID).Scan(&preserved); err != nil {
					return err
				}
				removed -= preserved
			}

		}
		if len(badgeChanges) > 0 {
			details, err := json.Marshal(struct {
				Server  int64         `json:"server_id"`
				Changes []badgeChange `json:"changes"`
			}{s.ID, badgeChanges})
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'provider.badges.reconcile',?,?)", actor, string(details), now); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE media_servers SET last_sync_at=?,updated_at=?,revision=revision+1 WHERE id=?", now, now, s.ID); err != nil {
			return err
		}
		if users {
			if _, err := tx.ExecContext(ctx, `INSERT INTO server_user_observations(server_id,config_revision,observed_at) VALUES(?,?,?)
			 ON CONFLICT(server_id) DO UPDATE SET config_revision=excluded.config_revision,observed_at=excluded.observed_at`, s.ID, s.ConfigRevision, utcTimestamp(observed)); err != nil {
				return err
			}
		}
		return auditAction(ctx, tx, actor, "server.sync")
	})
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		a.logger.Info("Provider sync updated account", "server_id", s.ID, "provider", s.Type, "external_user_id", change.ExternalID, "fields", strings.Join(change.Fields, ","))
	}
	// Platforms added to RomM are hidden from accounts MUM disabled.
	if libraries {
		a.keepPlatformsHidden(ctx, s.ID, provider)
	}
	return map[string]int{"libraries": len(libs), "users": len(accounts), "added": added, "updated": updated, "removed": removed}, nil
}

func (a *App) syncServerEndpoint(w http.ResponseWriter, r *http.Request) {
	needed := "edit_media_servers"
	if strings.HasSuffix(r.URL.Path, "/sync-libraries") {
		needed = "sync_libraries"
	}
	p, ok := a.require(w, r, needed)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	var input struct {
		Revision *int64 `json:"expected_server_revision"`
	}
	if r.ContentLength != 0 {
		if !decodeStrictBody(w, r, &input) {
			return
		}
		if input.Revision == nil || *input.Revision < 0 {
			fail(w, 400, "INVALID_REVISION", "Use a current server revision")
			return
		}
	}
	s, err := a.loadServer(r.Context(), id)
	if err != nil {
		domainError(w, err)
		return
	}
	if input.Revision != nil && *input.Revision != s.Revision {
		domainError(w, ErrConflict)
		return
	}
	if !a.syncRun.TryLock() {
		fail(w, 409, "SYNC_BUSY", "Another synchronization is running")
		return
	}
	defer a.syncRun.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	a.setSyncProgress(true, p, 1, 1, s.Name)
	defer a.setSyncProgress(false, p, 0, 0, "")
	libraries, users := true, true
	if _, supported := moduleRules(s.Type).(libraryReader); !supported && !strings.HasSuffix(r.URL.Path, "/sync-libraries") {
		libraries = false
	}
	if strings.HasSuffix(r.URL.Path, "/sync-libraries") {
		users = false
	}
	if strings.HasSuffix(r.URL.Path, "/sync-users") || !p.can("sync_libraries") {
		libraries = false
	}
	counts, err := a.syncServer(ctx, p.UUID, bearer(r), s, libraries, users)
	if err != nil {
		if errors.Is(err, ErrConflict) || errors.Is(err, ErrForbidden) {
			domainError(w, err)
		} else {
			fail(w, 502, "SYNC_FAILED", "Provider synchronization failed; previous snapshot retained")
		}
		return
	}
	scope := "all"
	if !users {
		scope = "libraries"
	} else if !libraries {
		scope = "users"
	}
	result := map[string]any{"server_id": s.ID, "source_revision": s.Revision, "revision": s.Revision + 1, "scope": scope}
	for key, value := range counts {
		result[key] = value
	}
	respond(w, 200, result)
}

func (a *App) setSyncProgress(active bool, p Principal, current, total int, name string) {
	a.syncMu.Lock()
	var started any
	if active {
		started = utcTimestamp(time.Now())
		if a.syncState != nil && a.syncState["is_syncing"] == true {
			started = a.syncState["started_at"]
		}
	}
	state := map[string]any{"is_syncing": active, "started_at": started, "started_by": p.ID, "started_by_username": p.Username, "progress": map[string]any{"current_server": current, "total_servers": total, "current_server_name": name}}
	a.syncState = state
	a.syncMu.Unlock()
	a.hub.publish("system.sync_status", "TaskProgress", state)
}
func (a *App) getSyncStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAny(w, r, "edit_media_servers", "sync_libraries"); !ok {
		return
	}
	a.syncMu.Lock()
	state := a.syncState
	a.syncMu.Unlock()
	if state == nil {
		state = map[string]any{"is_syncing": false, "progress": map[string]any{"current_server": 0, "total_servers": 0, "current_server_name": nil}}
	}
	respond(w, 200, state)
}

func (a *App) listLibraries(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_libraries"); !ok {
		return
	}
	where := " WHERE l.is_available=1"
	args := []any{}
	if raw := r.URL.Query().Get("server_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fail(w, 400, "INVALID_ID", "Invalid server ID")
			return
		}
		where += " AND l.server_id=?"
		args = append(args, id)
	}
	if kind := r.URL.Query().Get("library_type"); kind != "" {
		where += " AND l.library_type=?"
		args = append(args, kind)
	}
	if search := r.URL.Query().Get("search"); search != "" {
		where += " AND instr(lower(l.name),lower(?))>0"
		args = append(args, search)
	}
	if raw := r.PathValue("library"); raw != "" {
		id, ok := pathID(w, r, "library")
		if !ok {
			return
		}
		where += " AND l.id=?"
		args = append(args, id)
	}
	rows, err := a.store.reader.QueryContext(r.Context(), `SELECT l.id,l.internal_id,l.server_id,l.external_id,l.name,coalesce(l.library_type,''),l.item_count,coalesce(l.last_scanned,''),s.server_nickname,s.service_type,l.catalogue_revision,coalesce(l.catalogue_synced_at,''),l.catalogue_item_count FROM media_libraries l JOIN media_servers s ON s.id=l.server_id`+where+" ORDER BY l.id", args...)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, server int64
		var internal, external, name, kind, scanned, nickname, provider string
		var count, catalogueCount sql.NullInt64
		var catalogueRevision int64
		var catalogueSynced string
		if err := rows.Scan(&id, &internal, &server, &external, &name, &kind, &count, &scanned, &nickname, &provider, &catalogueRevision, &catalogueSynced, &catalogueCount); err != nil {
			domainError(w, err)
			return
		}
		var number any
		if count.Valid {
			number = count.Int64
		}
		items = append(items, map[string]any{"id": id, "internal_id": internal, "server_id": server, "external_id": external, "name": name, "library_type": kind, "item_count": number, "last_scanned": scanned, "server": map[string]any{"id": server, "server_nickname": nickname, "service_type": provider},
			"catalogue": map[string]any{"supported": catalogueLibrarySupported(provider, kind, external), "collections_supported": collectionsSupported(provider, kind, external), "episodes_supported": childCatalogueSupported(provider, episodeChildren), "tracks_supported": childCatalogueSupported(provider, trackChildren), "books_supported": childCatalogueSupported(provider, bookChildren), "revision": catalogueRevision, "synced_at": nullableText(catalogueSynced), "item_count": nullableCount(catalogueCount)}})
	}
	if rows.Err() != nil {
		domainError(w, rows.Err())
		return
	}
	if r.PathValue("library") != "" {
		if len(items) == 0 {
			domainError(w, ErrNotFound)
			return
		}
		respond(w, 200, items[0])
		return
	}
	respond(w, 200, items)
}

func nullableText(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func nullableCount(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}

// storedSyncAccount is what a user sync compares against before writing.
type storedSyncAccount struct {
	Removed, Active, Downloads                                         bool
	Name, Email, Libraries, Settings, Avatar, Joined, AltID, AccountID sql.NullString
}

// syncedAccount is one account as the provider reported it, in stored form.
type syncedAccount struct {
	Name, Email, Libraries, Settings, Avatar, Joined, AltID, AccountID string
	Active, DownloadsKnown, Downloads                                  bool
	// AvatarKnown: an empty Avatar means the account has no picture.
	AvatarKnown bool
}

// syncAccountChange names the stored details a sync changed, never values.
type syncAccountChange struct {
	ExternalID string
	Fields     []string
}

// changedFields lists the stored details the sync would change. Details the
// provider did not report (unknown downloads, an empty avatar, join date or
// second ID)
// are kept as stored, so they are never a change.
func (stored storedSyncAccount) changedFields(in syncedAccount) []string {
	var fields []string
	differs := func(field string, value sql.NullString, want string) {
		if !value.Valid || value.String != want {
			fields = append(fields, field)
		}
	}
	if stored.Removed {
		fields = append(fields, "removed_at")
	}
	differs("external_username", stored.Name, in.Name)
	differs("external_email", stored.Email, in.Email)
	differs("allowed_library_ids", stored.Libraries, in.Libraries)
	differs("service_settings", stored.Settings, in.Settings)
	if stored.Active != in.Active {
		fields = append(fields, "is_active")
	}
	if in.DownloadsKnown && stored.Downloads != in.Downloads {
		fields = append(fields, "allow_downloads")
	}
	if in.Avatar != "" {
		differs("external_avatar_url", stored.Avatar, in.Avatar)
	} else if in.AvatarKnown && stored.Avatar.Valid {
		fields = append(fields, "external_avatar_url")
	}
	if in.Joined != "" {
		differs("service_join_date", stored.Joined, in.Joined)
	}
	if in.AltID != "" {
		differs("external_user_alt_id", stored.AltID, in.AltID)
	}
	if in.AccountID != "" {
		differs("external_account_id", stored.AccountID, in.AccountID)
	}
	return fields
}
