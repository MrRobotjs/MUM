package main

import (
	"context"
	"database/sql"
)

// The counts follow the server's Libraries page. A missing scan is not an empty library.
type includedLibrary struct {
	Name        string  `json:"name"`
	LibraryType *string `json:"library_type"`
	ItemCount   *int64  `json:"item_count"`
}

type invitationLibrary struct {
	ID string `json:"id"`
	includedLibrary
}

type planLibrary struct {
	ServerID int64 `json:"server_id"`
	includedLibrary
}

// Read each server once per invitation, even when several plans share it.
type invitationLibraries map[int64][]invitationLibrary

func (libraries invitationLibraries) forGrant(ctx context.Context, db *sql.DB, g InvitationGrant) ([]invitationLibrary, bool, error) {
	all, ok := libraries[g.ServerID]
	if !ok {
		rows, err := db.QueryContext(ctx, `SELECT external_id,name,library_type,
			coalesce(item_count,CASE WHEN catalogue_synced_at IS NOT NULL THEN catalogue_item_count END)
			FROM media_libraries WHERE server_id=? AND is_available=1 ORDER BY id`, g.ServerID)
		if err != nil {
			return nil, false, err
		}
		defer rows.Close()
		all = []invitationLibrary{}
		for rows.Next() {
			var l invitationLibrary
			if err := rows.Scan(&l.ID, &l.Name, &l.LibraryType, &l.ItemCount); err != nil {
				return nil, false, err
			}
			all = append(all, l)
		}
		if err := rows.Err(); err != nil {
			return nil, false, err
		}
		libraries[g.ServerID] = all
	}
	if g.AllLibraries {
		return all, true, nil
	}
	selected := make(map[string]bool, len(g.LibraryIDs))
	for _, id := range g.LibraryIDs {
		selected[id] = true
	}
	result := []invitationLibrary{}
	for _, l := range all {
		if selected[l.ID] {
			result = append(result, l)
			delete(selected, l.ID)
		}
	}
	return result, len(selected) == 0, nil
}

// Plan cards remain available when the guest goes back to compare plans.
// Match each plan by server and library ID, never by the displayed name.
func (a *App) includePlanLibraries(ctx context.Context, plans []invitedPlanOffer, invited map[int64]ManagedServer, libraries invitationLibraries) error {
	closed := map[int64]bool{}
	for i := range plans {
		p := &plans[i]
		p.IncludedLibraries = []planLibrary{}
		if p.Full {
			continue
		}
		for _, g := range p.source.grants() {
			unavailable, checked := closed[g.ServerID]
			if !checked {
				s, ok := invited[g.ServerID]
				if !ok {
					var err error
					s, err = a.loadServer(ctx, g.ServerID)
					if err != nil {
						return err
					}
				}
				reason, err := a.serverClosedReason(ctx, a.store.reader, s, g)
				if err != nil {
					return err
				}
				unavailable = reason != ""
				closed[g.ServerID] = unavailable
			}
			if unavailable {
				continue
			}
			list, complete, err := libraries.forGrant(ctx, a.store.reader, g)
			if err != nil {
				return err
			}
			if !complete {
				continue
			}
			for _, l := range list {
				p.IncludedLibraries = append(p.IncludedLibraries, planLibrary{g.ServerID, l.includedLibrary})
			}
		}
	}
	return nil
}
