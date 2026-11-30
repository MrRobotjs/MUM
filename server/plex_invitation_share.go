package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"app/server/providers/plex"
	"app/server/providers/provider"
)

// Plex invitations: the
// invitee signs in with Plex in the invite wizard, and MUM shares the invited
// libraries with that verified Plex account using the server owner's token.
// MUM then accepts the share as the invitee, with the token from that same
// sign-in (acceptPlexInvitationAsInvitee); if that can't be done safely the
// share stays pending and the invitee accepts it from Plex's email.
//
// The plex.tv requests:
//   - not yet sharing this server: a POST to
//     plex.tv/api/servers/{machine}/shared_servers with invited_email and
//     sharing_settings;
//   - already sharing it: a PUT to .../shared_servers/{share id} with the
//     invited library sections;
//   - a friend who does not share this server: the server is added to the
//     friend's account by account ID, which Plex applies without a new
//     invitation to accept.

var (
	errPlexAuthRequired = errors.New("sign in with Plex for this invitation first")
	errPlexAccountOwned = errors.New("this Plex account already belongs to another MUM user")
)

// plexShareError is errPlexShare with plex.tv's HTTP status (0 when no
// response arrived) or the read check that failed, for the administrator log
// only.
type plexShareError struct {
	Status int
	Reason string
}

// plexShareInvalid reports which read-only check rejected plex.tv's data.
func plexShareInvalid(reason string) error { return &plexShareError{Reason: reason} }

func (e *plexShareError) Error() string        { return errPlexShare.Error() }
func (e *plexShareError) Is(target error) bool { return target == errPlexShare }

func plexShareFailure(err error) error {
	if status, ok := errors.AsType[*providerHTTPError](err); ok {
		return &plexShareError{Status: status.StatusCode}
	}
	return &plexShareError{}
}

// invitationFailureLog reduces a provisioning failure to a short code and an
// upstream HTTP status for the log; no tokens, addresses or bodies.
func invitationFailureLog(err error) (string, int) {
	if share, ok := errors.AsType[*plexShareError](err); ok {
		if share.Reason != "" {
			return "PLEX_SHARE_CHECK_" + share.Reason, 0
		}
		if share.Status == http.StatusUnprocessableEntity {
			return "PLEX_SERVER_FULL", share.Status
		}
		return "PLEX_SHARE_FAILED", share.Status
	}
	if status, ok := errors.AsType[*providerHTTPError](err); ok {
		return "PROVIDER_HTTP_ERROR", status.StatusCode
	}
	switch {
	case errors.Is(err, errPlexShare):
		return "PLEX_SHARE_UNVERIFIED", 0
	case errors.Is(err, errPlexAccountOwned):
		return "PLEX_ACCOUNT_IN_USE", 0
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return "TIMEOUT", 0
	case errors.Is(err, ErrConflict):
		return "CONFLICT", 0
	}
	return "PROVIDER_ERROR", 0
}

type plexInviteBody struct {
	Server string `json:"server_id"`
	Share  struct {
		Libraries []int64 `json:"library_section_ids"`
		Invited   string  `json:"invited_email,omitempty"`
	} `json:"shared_server"`
	Settings *plexSharingSettings `json:"sharing_settings,omitempty"`
}
type plexSharingSettings struct {
	AllowSync         string `json:"allowSync"`
	AllowCameraUpload string `json:"allowCameraUpload"`
	AllowChannels     string `json:"allowChannels"`
	FilterMovies      string `json:"filterMovies"`
	FilterTelevision  string `json:"filterTelevision"`
	FilterMusic       string `json:"filterMusic"`
}

// sharePlexInvitation gives the verified Plex account the invited libraries and
// reports whether the account has already accepted a share of this server. A
// lost invitation response is resolved by reading plex.tv's sent invitations;
// it is never sent a second time.
func (p *serverConnection) sharePlexInvitation(ctx context.Context, account, username string, grant InvitationGrant, checkpoint func(stage, remoteID string) error) (bool, error) {
	if p.config.Type != "plex" || !plexNumericID(account) || username == "" {
		return false, errPlexShare
	}
	plan, err := p.inspectPlexShare(ctx, account, grant)
	if err != nil {
		return false, err
	}
	if grant.InvitesToHome() {
		if err := p.invitePlexHome(ctx, account, username, plan, checkpoint); err != nil {
			return false, err
		}
	}
	sections := []int64{}
	for _, section := range plan.Sections {
		id, err := strconv.ParseInt(section.CloudID, 10, 64)
		if err != nil {
			return false, errPlexShare
		}
		sections = append(sections, id)
	}
	var body plexInviteBody
	body.Server = plan.Machine
	body.Share.Libraries = sections
	if plan.ShareID != "" {
		// Already sharing this server (accepted or awaiting acceptance): update
		// the libraries.
		if err := checkpoint("plex_share_update", account); err != nil {
			return false, err
		}
		if err := p.plexServer().UpdateShare(ctx, plan.Machine, plan.ShareID, body); err != nil {
			return false, plexShareFailure(err)
		}
		return plan.State == "accepted", checkpoint("remote_completed", account)
	}
	if plan.Friend {
		// A friend who does not share this server (for example after leaving
		// it): the server is added back by account ID. The
		// email-style invitation is only for people who are not friends.
		if err := checkpoint("plex_share_adding", account); err != nil {
			return false, err
		}
		id, _ := strconv.ParseInt(account, 10, 64)
		friendBody := map[string]any{"server_id": plan.Machine, "shared_server": map[string]any{"library_section_ids": sections, "invited_id": id}}
		if sendErr := p.plexServer().CreateShare(ctx, plan.Machine, friendBody); sendErr != nil {
			// A lost response is resolved by reading the share, never by resending.
			after, err := p.inspectPlexShare(ctx, account, grant)
			if err != nil || after.ShareID == "" {
				return false, plexShareFailure(sendErr)
			}
			return after.State == "accepted", checkpoint("remote_completed", account)
		}
		return false, checkpoint("remote_completed", account)
	}
	sent, err := p.plexSentInvitations(ctx)
	if err != nil {
		var invalid *plexShareError
		if errors.As(err, &invalid) && (invalid.Reason == "SENT_INVITE_ID_MISSING" || invalid.Reason == "SENT_INVITE_ID_INVALID" || invalid.Reason == "SENT_INVITE_ID_DUPLICATE") && ctx.Err() == nil {
			// This is still read-only preflight: no send intent or POST exists.
			// A fresh complete snapshot may replace an inconsistent response;
			// a second invalid response fails closed. Never retry a mutation.
			sent, err = p.plexSentInvitations(ctx)
		}
	}
	if err != nil {
		return false, err
	}
	if hasPlexSentInviteForServer(sent, account, plan.Machine) {
		// An invitation is already waiting for this account; it is not resent.
		return false, checkpoint("remote_completed", account)
	}
	// Durable intent before the request, so an interrupted send is inspected
	// rather than repeated.
	if err := checkpoint("plex_invite_sending", account); err != nil {
		return false, err
	}
	allow := "0"
	if grant.AllowDownloads {
		allow = "1"
	}
	body.Share.Invited = username
	body.Settings = &plexSharingSettings{AllowSync: allow, AllowCameraUpload: "0", AllowChannels: "0"}
	if sendErr := p.plexServer().CreateShare(ctx, plan.Machine, body); sendErr != nil {
		sent, err := p.plexSentInvitations(ctx)
		if err != nil || !hasPlexSentInviteForServer(sent, account, plan.Machine) {
			return false, plexShareFailure(sendErr)
		}
	}
	return false, checkpoint("remote_completed", account)
}

// invitePlexHome invites the verified Plex account into the owner's Plex Home
// before its libraries are shared. A member already in Home, or one with a
// Home invitation waiting, is not invited again; a lost response is resolved
// by reading the sent invitations, never by sending a second invitation.
func (p *serverConnection) invitePlexHome(ctx context.Context, account, username string, plan plexSharePreflight, checkpoint func(stage, remoteID string) error) error {
	if plan.Home {
		return nil
	}
	sent, err := p.plexSentInvitations(ctx)
	if err != nil {
		return err
	}
	if hasPlexSentHomeInvite(sent, account) {
		return nil
	}
	// Durable intent before the request, so an interrupted send is inspected
	// rather than repeated.
	if err := checkpoint("plex_home_inviting", account); err != nil {
		return err
	}
	if sendErr := p.plexServer().InviteToHome(ctx, username); sendErr != nil {
		after, err := p.plexSentInvitations(ctx)
		if err != nil || !hasPlexSentHomeInvite(after, account) {
			return plexShareFailure(sendErr)
		}
	}
	return nil
}

func hasPlexSentHomeInvite(invites []plexSentInvitation, account string) bool {
	for _, invite := range invites {
		if invite.Account == account && invite.Home {
			return true
		}
	}
	return false
}

// plexInviteeKey is the invitee's sealed Plex sign-in, handed from the
// sign-in this redemption consumed to this redemption's request alone. It is
// opened only after the reservation commits, used to accept this invitation's
// share, then dropped; nothing stores it again. Its purpose binds it to that
// one sign-in (its ID, the invitation and grants, and the invitee's browser),
// so it cannot be opened as any other person's.
type plexInviteeKey struct {
	sealed  []byte
	purpose string
	account string
}

// consumePlexInvitationShareProof spends the invitee's confirmed Plex sign-in
// for this invitation inside the reservation transaction. It must be bound to
// this browser, this invitation and its current grants. The verified account is
// returned with the sign-in's sealed token, which the database no longer keeps.
func consumePlexInvitationShareProof(ctx context.Context, tx *sql.Tx, digest, id, browser string, inviteID int64, job string) (string, string, plexInviteeKey, error) {
	if !validProvisionedID(id) || len(browser) != 43 {
		return "", "", plexInviteeKey{}, errPlexAuthRequired
	}
	row, err := scanPlexInvitationAuthorization(tx.QueryRowContext(ctx, plexInvitationSelect, id, digest))
	if err != nil {
		return "", "", plexInviteeKey{}, ErrForbidden
	}
	if row.Status != "confirmed" || row.InviteID != inviteID || !plexAuthorizationBound(row.plexAuthorization, browser) || !plexNumericID(row.AccountID) || row.Username == "" {
		return "", "", plexInviteeKey{}, ErrForbidden
	}
	if row.Expires <= utcTimestamp(time.Now()) {
		return "", "", plexInviteeKey{}, ErrConflict
	}
	if err := verifyPlexInvitationScope(ctx, tx, row, job); err != nil {
		return "", "", plexInviteeKey{}, err
	}
	key := plexInviteeKey{sealed: slices.Clone(row.Secret), purpose: plexInvitationPurpose(row), account: row.AccountID}
	result, err := tx.ExecContext(ctx, `UPDATE plex_invitation_authorizations SET status='consumed',secret=NULL,revision=revision+1,updated_at=? WHERE id=? AND invite_digest=? AND revision=? AND status='confirmed' AND operation_token IS NULL`, utcTimestamp(time.Now()), row.ID, digest, row.Revision)
	if err != nil {
		return "", "", plexInviteeKey{}, err
	}
	if count, _ := result.RowsAffected(); count != 1 {
		return "", "", plexInviteeKey{}, ErrConflict
	}
	return row.AccountID, row.Username, key, auditAction(ctx, tx, "", "plex.invitation.proof.consume")
}

// plexAcceptanceReads bounds the read-back after accepting: plex.tv can take a
// moment to show the share as accepted.
const plexAcceptanceReads = 3

// acceptPlexInvitationAsInvitee accepts, as the invitee, the share this
// redemption just sent, and reports whether the share is now accepted. Every
// check must pass before anything is accepted:
//   - the sealed token opens under this sign-in's purpose and names the
//     account the invitation verified;
//   - plex.tv says the token belongs to that same account;
//   - the pending invitation comes from this server's owner account and shares
//     this server, and asks to join a Plex Home only if this invitation's grant
//     does.
//
// Anything else leaves the share pending, to be accepted from Plex's email.
// The token is never logged, stored or sent anywhere but plex.tv.
func (a *App) acceptPlexInvitationAsInvitee(ctx context.Context, p *serverConnection, key plexInviteeKey, grant InvitationGrant) bool {
	if len(key.sealed) == 0 || !plexNumericID(key.account) {
		return false
	}
	secret, err := a.store.openPlexCredential(ctx, key.purpose, key.sealed)
	if err != nil || secret.AccountID != key.account || !plex.JWTShape(secret.Token) {
		a.logger.Warn("Plex invitation not accepted: the invitee's sign-in could not be used")
		return false
	}
	invitee := plex.New(provider.Config{APIKey: secret.Token, Transport: p.transport(), ClientID: secret.ClientID})
	me, err := invitee.Account(ctx)
	if err != nil || me.ID != key.account {
		a.logger.Warn("Plex invitation not accepted: the sign-in is not the invited account")
		return false
	}
	owner, err := p.plexServer().Account(ctx)
	if err != nil || !plexNumericID(owner.ID) || owner.ID == key.account {
		return false
	}
	plan, err := p.inspectPlexShare(ctx, key.account, grant)
	if err != nil {
		return false
	}
	if plan.State == "accepted" {
		return true
	}
	received, err := invitee.ReceivedInvitations(ctx)
	if err != nil {
		return false
	}
	var invite *plex.Invite
	for n := range received.Invites {
		if received.Invites[n].ID == owner.ID {
			if invite != nil {
				return false
			}
			invite = &received.Invites[n]
		}
	}
	if invite == nil {
		// Nothing to accept, as when an existing friend is given the server.
		return a.plexShareAccepted(ctx, p, key.account, grant)
	}
	// Each part of the invitation must be stated plainly; an unclear one is not
	// accepted.
	friend, fok := plex.ExplicitBool(invite.Friend)
	server, sok := plex.ExplicitBool(invite.Server)
	home, hok := plex.ExplicitBool(invite.Home)
	shares := server && slices.ContainsFunc(invite.Servers, func(s plex.FriendServer) bool { return s.Machine == plan.Machine })
	if !fok || !sok || !hok || !shares || home && !grant.InvitesToHome() {
		a.logger.Warn("Plex invitation not accepted: the pending invitation is not this one")
		return false
	}
	if err := invitee.AcceptInvitation(ctx, owner.ID, friend, true, home); err != nil {
		a.logger.Warn("Plex invitation not accepted: plex.tv refused", "code", consoleErrorCode(err))
		return false
	}
	return a.plexShareAccepted(ctx, p, key.account, grant)
}

// plexShareAccepted reads, as the owner, whether the account's share of this
// server is accepted, allowing plex.tv a moment to show it.
func (a *App) plexShareAccepted(ctx context.Context, p *serverConnection, account string, grant InvitationGrant) bool {
	for n := range plexAcceptanceReads {
		if n > 0 {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(time.Second):
			}
		}
		if plan, err := p.inspectPlexShare(ctx, account, grant); err == nil && plan.State == "accepted" {
			return true
		}
	}
	return false
}

// plexAccountOwnedByOther reports whether the Plex account on this server is
// already the primary account of another MUM user.
func plexAccountOwnedByOther(ctx context.Context, tx *sql.Tx, server int64, account string) (bool, error) {
	var owned bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM service_accounts a JOIN service_links l ON l.service_uuid=a.uuid AND l.link_kind='owner' WHERE a.server_id=? AND a.external_user_id=?)`, server, account).Scan(&owned)
	return owned, err
}

// commitPlexInvitationStep records the shared Plex account for the new MUM
// user. An account already known from user sync is linked rather than
// duplicated; a new one is created inactive until the invitee accepts, which
// the regular Plex user sync then records.
func (a *App) commitPlexInvitationStep(ctx context.Context, jobID, userUUID string, inviteID int64, s ManagedServer, g InvitationGrant, username string, accepted bool) error {
	return a.store.write(ctx, func(tx *sql.Tx) error {
		if err := provisionStillAllowed(ctx, tx, inviteID, s); err != nil {
			return err
		}
		var account string
		if err := tx.QueryRowContext(ctx, "SELECT remote_id FROM provisioning_steps WHERE job_id=? AND server_id=? AND stage='remote_completed' AND status='running'", jobID, s.ID).Scan(&account); err != nil {
			return err
		}
		owned, err := plexAccountOwnedByOther(ctx, tx, s.ID, account)
		if err != nil {
			return err
		}
		if owned {
			return errPlexAccountOwned
		}
		now := utcTimestamp(time.Now())
		ids, _ := json.Marshal(g.LibraryIDs)
		// An invitation still awaiting acceptance is never treated as removed by
		// the next sync; the sync replaces these settings once Plex lists the user.
		settings, _ := json.Marshal(map[string]bool{"all_libraries": g.AllLibraries, "library_policy_known": true, "invitation_pending": !accepted})
		var uuid string
		err = tx.QueryRowContext(ctx, "SELECT uuid FROM service_accounts WHERE server_id=? AND external_user_id=?", s.ID, account).Scan(&uuid)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			uuid = newUUID()
			if _, err := tx.ExecContext(ctx, "INSERT INTO identities(uuid,kind) VALUES(?,'service')", uuid); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO service_accounts(uuid,server_id,external_user_id,external_username,allowed_library_ids,allow_downloads,service_settings,is_active,used_invite_id,created_at,updated_at,allow_4k_transcode,is_purge_whitelisted) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, uuid, s.ID, account, username, string(ids), g.AllowDownloads, string(settings), accepted, inviteID, now, now, g.Allows4KTranscode(), g.Protected()); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			// A returning (removed) account is restored with its history.
			if _, err := tx.ExecContext(ctx, `UPDATE service_accounts SET external_username=?,allowed_library_ids=?,service_settings=?,used_invite_id=?,removed_at=NULL,is_active=CASE WHEN ? THEN 1 ELSE is_active END,updated_at=? WHERE uuid=?`, username, string(ids), string(settings), inviteID, accepted, now, uuid); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO service_links(user_uuid,service_uuid,link_kind,created_at) VALUES(?,?,'owner',?)", userUUID, uuid, now); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE provisioning_steps SET status='completed',stage='completed' WHERE job_id=? AND server_id=?", jobID, s.ID)
		return err
	})
}
