package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
)

// shareableServer is what the screens of Invites and Subscriptions show of a
// media server: enough to name it, colour it and choose what someone gets
// there. Its address, key and state stay with whoever manages media servers.
type shareableServer struct {
	ID              int64  `json:"id"`
	Name            string `json:"server_nickname"`
	Type            string `json:"service_type"`
	Color           string `json:"color"`
	Active          bool   `json:"is_active"`
	ProviderEnabled bool   `json:"provider_enabled"`
	EffectiveActive bool   `json:"effective_active"`
	// TakesInvites is whether an invite can create accounts there.
	TakesInvites bool               `json:"takes_invites"`
	Capacity     *serverCapacity    `json:"member_capacity"`
	Libraries    []shareableLibrary `json:"libraries"`
}

type shareableLibrary struct {
	External string `json:"external_id"`
	Name     string `json:"name"`
	Kind     string `json:"library_type"`
}

// listShareableServers serves GET /api/shareable-servers.
func (a *App) listShareableServers(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAny(w, r, "view_invites", "view_subscriptions"); !ok {
		return
	}
	managed, err := a.readServers(r.Context(), "")
	if err != nil {
		domainError(w, err)
		return
	}
	servers, at := []shareableServer{}, map[int64]int{}
	for _, s := range managed {
		m, known := findMediaModule(s.Type)
		at[s.ID] = len(servers)
		servers = append(servers, shareableServer{ID: s.ID, Name: s.Name, Type: s.Type, Color: s.Color, Active: s.Active, ProviderEnabled: s.ProviderEnabled, EffectiveActive: s.EffectiveActive,
			TakesInvites: known && slices.Contains(moduleCapabilities(m), "invitations.redeem"), Capacity: s.Capacity, Libraries: []shareableLibrary{}})
	}
	if err := a.fillShareableLibraries(r.Context(), servers, at); err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, servers)
}

func (a *App) fillShareableLibraries(ctx context.Context, servers []shareableServer, at map[int64]int) error {
	rows, err := a.store.reader.QueryContext(ctx, "SELECT server_id,external_id,name,coalesce(library_type,'') FROM media_libraries WHERE is_available=1 ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var server int64
		var l shareableLibrary
		if err := rows.Scan(&server, &l.External, &l.Name, &l.Kind); err != nil {
			return err
		}
		if i, ok := at[server]; ok {
			servers[i].Libraries = append(servers[i].Libraries, l)
		}
	}
	return rows.Err()
}

// invitationDiscord says whether an invite can require Discord, and what new
// invites start with.
type invitationDiscord struct {
	Ready           bool `json:"invite_ready"`
	MembershipReady bool `json:"membership_ready"`
	DefaultAuth     bool `json:"default_require_discord_auth"`
	DefaultGuild    bool `json:"default_require_discord_guild_membership"`
}

// invitationChoices serves GET /api/invitations/options: what the invite form
// offers besides servers. Plans is null while Subscriptions is off.
func (a *App) invitationChoices(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAny(w, r, "create_invites", "edit_invites"); !ok {
		return
	}
	ctx := r.Context()
	out := struct {
		Discord  invitationDiscord `json:"discord"`
		Plans    []plan            `json:"plans"`
		PayFirst []int64           `json:"pay_first"`
	}{PayFirst: []int64{}}
	err := a.readTx(ctx, func(tx *sql.Tx) error {
		s, err := readDiscordSettings(ctx, tx)
		if err != nil {
			return err
		}
		ready := discordReady(s) && discordRedirectProblem(a.discordRedirect(ctx, s)) == nil
		out.Discord = invitationDiscord{Ready: ready, MembershipReady: ready && s.GuildID != "", DefaultAuth: s.DefaultAuth, DefaultGuild: s.DefaultGuild}
		if err := requireSubscriptions(ctx, tx); errors.Is(err, errSubscriptionsOff) {
			return nil
		} else if err != nil {
			return err
		}
		if out.Plans, err = readPlans(ctx, tx, 0); err != nil {
			return err
		}
		out.PayFirst, err = plansPaidFirst(ctx, tx, out.Plans)
		return err
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, out)
}
