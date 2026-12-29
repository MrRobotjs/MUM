package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"app/server/providers/provider"
)

// Stopping a stream, from the Streams page or from Discord. It takes the Stop
// Streams permission. MUM asks the stream's server
// to stop it once, never retries, and records every attempt with its outcome
// in the audit log. The server is contacted outside any transaction.

// sessionTerminator is the module feature that stops a stream.
type sessionTerminator interface {
	TerminateSession(ctx context.Context, session, message string) error
}

// streamStopProblem is why a stream wasn't stopped, in the words people see.
type streamStopProblem struct {
	status        int
	code, message string
}

func (e *streamStopProblem) Error() string { return e.message }

// startStreamOperation admits one provider request for a stream action and
// tracks it so shutdown waits for it and cancels it.
func (a *App) startStreamOperation(ctx context.Context) (context.Context, func(), error) {
	a.provisionMu.Lock()
	if a.provisionClosing {
		a.provisionMu.Unlock()
		return nil, nil, &streamStopProblem{503, "SHUTTING_DOWN", "MUM is shutting down"}
	}
	a.provisionWG.Add(1)
	a.provisionMu.Unlock()
	select {
	case a.provisionSlots <- struct{}{}:
	default:
		a.provisionWG.Done()
		return nil, nil, &streamStopProblem{503, "SERVER_BUSY", "MUM is busy with other server requests. Try again shortly."}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	stop := context.AfterFunc(a.provisionCtx, cancel)
	return ctx, func() { stop(); cancel(); <-a.provisionSlots; a.provisionWG.Done() }, nil
}

// terminateOutcome names the result of one stop request for the audit log.
func terminateOutcome(err error) string {
	switch {
	case err == nil:
		return "terminated"
	case errors.Is(err, provider.ErrSessionGone):
		return "already_ended"
	case errors.Is(err, provider.ErrTerminateRefused):
		return "refused"
	}
	return "failed"
}

// validTerminateMessage accepts an optional message of printable text.
func validTerminateMessage(message string) bool {
	if !utf8.ValidString(message) || utf8.RuneCountInString(message) > provider.MaxTerminateMessage {
		return false
	}
	for _, c := range message {
		if unicode.IsControl(c) && c != '\n' {
			return false
		}
	}
	return true
}

// checkStreamReach lets administrators stop any stream, and other holders of
// Stop Streams only their own and those of people who rank below them.
func checkStreamReach(ctx context.Context, tx *sql.Tx, actor, viewer string) error {
	reach, err := readAdminRoleHierarchyActor(ctx, tx, actor, "stop_streams")
	if err != nil || viewer == actor || reach.Owner || reach.holds("admin") {
		return err
	}
	return checkAdminRoleHierarchyTarget(ctx, tx, reach, viewer)
}

func (a *App) terminateStream(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.require(w, r, "stop_streams")
	if !ok {
		return
	}
	var input struct {
		Message string `json:"message"`
	}
	if !decodeStrictBody(w, r, &input) {
		return
	}
	message := strings.TrimSpace(input.Message)
	if !validTerminateMessage(message) {
		fail(w, 400, "INVALID_MESSAGE", "The message must be plain text of at most 500 characters")
		return
	}
	history, err := strconv.ParseInt(r.PathValue("observation"), 10, 64)
	if err != nil || history < 1 {
		fail(w, 400, "INVALID_ID", "Invalid stream")
		return
	}
	err = a.stopStream(r.Context(), actor.UUID, history, streamStop{message: message, authority: func(ctx context.Context) (*sql.Tx, error) {
		return a.beginPermittedRead(ctx, actor.UUID, bearer(r), "stop_streams")
	}})
	if problem, ok := errors.AsType[*streamStopProblem](err); ok {
		fail(w, problem.status, problem.code, problem.message)
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": strconv.FormatInt(history, 10), "status": "terminated"})
}

// streamStop is how a stream is stopped.
type streamStop struct {
	message string
	// optional leaves the message out where the server can't show one, instead
	// of refusing.
	optional bool
	// from is where it was asked, for the audit log; empty for MUM itself.
	from string
	// authority opens the read that proves who asks may stop streams now.
	authority func(ctx context.Context) (*sql.Tx, error)
}

// stopStream asks a stream's server once to stop it, if the actor may, and
// records how that went.
func (a *App) stopStream(ctx context.Context, actor string, history int64, stop streamStop) error {
	tx, err := stop.authority(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var serverID int64
	var session, kind, viewer string
	err = tx.QueryRowContext(ctx, `SELECT c.server_id,c.external_session_id,s.service_type,
	 coalesce((SELECT l.user_uuid FROM service_links l WHERE l.service_uuid=h.service_uuid AND l.link_kind='owner'),h.service_uuid)
	 FROM media_activity_current c JOIN media_activity_history h ON h.id=c.history_id
	 JOIN media_servers s ON s.id=c.server_id WHERE c.history_id=? AND s.is_active=1`, history).Scan(&serverID, &session, &kind, &viewer)
	if errors.Is(err, sql.ErrNoRows) {
		return &streamStopProblem{404, "STREAM_NOT_FOUND", "This stream has ended or is no longer shown."}
	}
	if err != nil {
		return err
	}
	if err := checkStreamReach(ctx, tx, actor, viewer); err != nil {
		if errors.Is(err, ErrForbidden) {
			return &streamStopProblem{403, "FORBIDDEN", "You can only stop the streams of people whose highest role is below yours."}
		}
		return err
	}
	// The server is asked outside the read.
	tx.Rollback()
	message := stop.message
	if !terminateMessages(kind) && message != "" {
		if !stop.optional {
			return &streamStopProblem{400, "MESSAGE_UNSUPPORTED", moduleDefinition(kind).Name + " does not support a message when stopping a stream."}
		}
		message = ""
	}
	ctx, done, err := a.startStreamOperation(ctx)
	if err != nil {
		return err
	}
	defer done()
	unavailable := &streamStopProblem{409, "SERVER_UNAVAILABLE", "This stream's server is not available."}
	server, err := a.loadServer(ctx, serverID)
	if err != nil || !server.EffectiveActive {
		return unavailable
	}
	connection, err := newServerConnection(ProviderConfig{server.Type, server.URL, server.apiKey}, a.ProviderHTTP)
	if err != nil {
		return unavailable
	}
	terminator, supported := connection.module().(sessionTerminator)
	if !supported {
		return &streamStopProblem{409, "TERMINATE_UNSUPPORTED", "This server type cannot stop streams from MUM."}
	}
	outcome := terminateOutcome(terminator.TerminateSession(ctx, session, message))
	// The attempt is recorded whatever happened; it is never retried.
	record := map[string]any{"server_id": serverID, "history_id": history, "provider": kind, "outcome": outcome, "message_sent": message != ""}
	if stop.from != "" {
		record["from"] = stop.from
	}
	details, _ := json.Marshal(record)
	keep := context.WithoutCancel(ctx)
	if auditErr := a.store.write(keep, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(keep, "INSERT INTO audit_events(actor_uuid,action,details,occurred_at) VALUES(?,'stream.terminate',?,?)", actor, string(details), utcTimestamp(time.Now()))
		return err
	}); auditErr != nil && outcome == "terminated" {
		return auditErr
	}
	switch outcome {
	case "terminated":
		return nil
	case "already_ended":
		return &streamStopProblem{409, "STREAM_ENDED", "This stream has already ended."}
	case "refused":
		hint := "The server refused to stop this stream."
		if r, ok := moduleRules(kind).(terminateHintRule); ok {
			hint += " " + r.TerminateRefusedHint()
		}
		return &streamStopProblem{409, "TERMINATE_REFUSED", hint}
	}
	return &streamStopProblem{502, "TERMINATE_FAILED", "MUM could not reach the server. The stream may still be playing."}
}
