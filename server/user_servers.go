package main

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

// userServer is what the Users screens show of a media server: enough to name
// it, colour it and offer the changes its accounts can take. Its address, key
// and state stay with whoever manages media servers.
type userServer struct {
	ID           int64    `json:"id"`
	Name         string   `json:"server_nickname"`
	Type         string   `json:"service_type"`
	Color        string   `json:"color"`
	Active       bool     `json:"effective_active"`
	Capabilities []string `json:"capabilities"`
}

// userServerLibrary is a library someone can be given on a server.
type userServerLibrary struct {
	ID       int64  `json:"id"`
	External string `json:"external_id"`
	Name     string `json:"name"`
	Kind     string `json:"library_type"`
}

func (a *App) listUserServers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "view_users"); !ok {
		return
	}
	rows, err := a.store.reader.QueryContext(r.Context(), `SELECT s.id,s.server_nickname,s.service_type,s.color,s.is_active=1 AND coalesce(p.enabled,0)=1
 FROM media_servers s LEFT JOIN provider_settings p ON p.provider_id=s.service_type ORDER BY s.id`)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	servers := []userServer{}
	for rows.Next() {
		s := userServer{Capabilities: []string{}}
		if err = rows.Scan(&s.ID, &s.Name, &s.Type, &s.Color, &s.Active); err != nil {
			domainError(w, err)
			return
		}
		if m, ok := findMediaModule(s.Type); ok && s.Active {
			// Only what can be done with the accounts, not with the server.
			s.Capabilities = append(s.Capabilities, slices.DeleteFunc(moduleCapabilities(m), func(c string) bool {
				return !strings.HasPrefix(c, "users.") || !strings.HasSuffix(c, ".update")
			})...)
		}
		servers = append(servers, s)
	}
	if err = rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, servers)
}

func (a *App) listUserServerLibraries(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.require(w, r, "edit_users"); !ok {
		return
	}
	id, ok := pathID(w, r, "server")
	if !ok {
		return
	}
	tx, err := a.store.reader.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		domainError(w, err)
		return
	}
	defer tx.Rollback()
	var known bool
	if err = tx.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM media_servers WHERE id=?)", id).Scan(&known); err == nil && !known {
		err = ErrNotFound
	}
	if err != nil {
		domainError(w, err)
		return
	}
	rows, err := tx.QueryContext(r.Context(), "SELECT id,external_id,name,coalesce(library_type,'') FROM media_libraries WHERE server_id=? AND is_available=1 ORDER BY name COLLATE NOCASE,id", id)
	if err != nil {
		domainError(w, err)
		return
	}
	defer rows.Close()
	libraries := []userServerLibrary{}
	for rows.Next() {
		var l userServerLibrary
		if err = rows.Scan(&l.ID, &l.External, &l.Name, &l.Kind); err != nil {
			domainError(w, err)
			return
		}
		libraries = append(libraries, l)
	}
	if err = rows.Err(); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, libraries)
}
