package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"
)

type publicReceiptInput struct {
	JobID     string `json:"job_id"`
	RequestID string `json:"request_id"`
}

// publicProvisioningReceipt shows an invitation attempt's progress to the
// browser that made it: the job ID with the request ID, a random secret only
// that browser kept. Receipts show progress only, never remote identities or
// profile IDs. Expired or revoked invitations still answer for their history.
func (a *App) publicProvisioningReceipt(w http.ResponseWriter, r *http.Request) {
	var input publicReceiptInput
	if !decodeStrictBody(w, r, &input) {
		return
	}
	if !validInvitationCode(r.PathValue("token")) || !validProvisionedID(input.JobID) || len(input.RequestID) < 32 || len(input.RequestID) > 128 {
		fail(w, 400, "INVALID_RECEIPT_REFERENCE", "Provide the job and request reference")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	var job string
	err := a.store.reader.QueryRowContext(ctx, `SELECT j.id FROM provisioning_jobs j JOIN invites i ON i.id=j.invite_id WHERE i.token=? AND j.request_hash=? AND j.id=?`, tokenHash(r.PathValue("token")), tokenHash(input.RequestID), input.JobID).Scan(&job)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 403, "RECEIPT_UNAVAILABLE", "Receipt reference could not be verified")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	receipt, err := a.loadRedemption(ctx, job)
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, publicRedemption(receipt))
}
