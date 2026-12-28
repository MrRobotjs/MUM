package main

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// A notification device is a browser or installed app someone turned
// notifications on for. The browser gives MUM an address at its maker's push
// service and two keys; MUM treats all three as secrets and never shows them.
// A device belongs to one account, and signing it out ends it.

// notificationDeviceLimit is how many devices one account keeps; adding
// another drops the one that hasn't opened MUM for the longest time.
const notificationDeviceLimit = 20

type notificationDeviceView struct {
	ID         int64   `json:"id"`
	UserAgent  *string `json:"user_agent"`
	ThisDevice bool    `json:"this_device"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt string  `json:"last_used_at"`
}

func readNotificationDevices(ctx context.Context, tx *sql.Tx, user, session string) ([]notificationDeviceView, error) {
	devices := []notificationDeviceView{}
	rows, err := tx.QueryContext(ctx, "SELECT id,user_agent,session_id=?,created_at,last_used_at FROM notification_devices WHERE user_uuid=? ORDER BY session_id=? DESC,last_used_at DESC,id DESC", session, user, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d notificationDeviceView
		if err := rows.Scan(&d.ID, &d.UserAgent, &d.ThisDevice, &d.CreatedAt, &d.LastUsedAt); err != nil {
			return nil, err
		}
		devices = append(devices, d)
	}
	return devices, rows.Err()
}

// deviceMessageKey is the key pair MUM signs device messages with. It is made
// the first time it is needed and kept: browsers tie each device to it.
func (a *App) deviceMessageKey(ctx context.Context) (*ecdsa.PrivateKey, error) {
	const query = "SELECT private_key FROM device_message_key WHERE singleton=1"
	var raw []byte
	err := a.store.reader.QueryRowContext(ctx, query).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		fresh, err := key.Bytes()
		if err != nil {
			return nil, err
		}
		if err := a.store.write(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, "INSERT INTO device_message_key(singleton,private_key) VALUES(1,?) ON CONFLICT DO NOTHING", fresh); err != nil {
				return err
			}
			return tx.QueryRowContext(ctx, query).Scan(&raw)
		}); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
}

// addNotificationDevice serves POST /api/account/notification-devices: turns
// notifications on for the browser that asks or, to renew, records that it is
// still in use unless it was turned off meanwhile. An address that belonged to
// another account moves to this one, because a browser has one address for
// everyone who signs in on it.
func (a *App) addNotificationDevice(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	var in struct {
		Endpoint string `json:"endpoint"`
		P256DH   string `json:"p256dh"`
		Auth     string `json:"auth"`
		Renew    bool   `json:"renew"`
	}
	if !decodeStrictBody(w, r, &in) {
		return
	}
	_, known := webPushEndpoint(in.Endpoint)
	public, publicErr := base64.RawURLEncoding.DecodeString(in.P256DH)
	secret, secretErr := base64.RawURLEncoding.DecodeString(in.Auth)
	if publicErr == nil {
		_, publicErr = ecdh.P256().NewPublicKey(public)
	}
	if !known || publicErr != nil || secretErr != nil || len(secret) != 16 {
		fail(w, 400, "INVALID_DEVICE", "This browser's notifications can't be used")
		return
	}
	var id int64
	removed, gone := false, false
	err := a.store.write(r.Context(), func(tx *sql.Tx) error {
		ctx := r.Context()
		if err := accountPreferenceAuthority(ctx, tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		session, err := currentSessionID(ctx, tx, bearer(r))
		if err != nil {
			return err
		}
		if in.Renew {
			err := tx.QueryRowContext(ctx, "SELECT gone FROM removed_notification_devices WHERE endpoint_hash=? AND user_uuid=?", tokenHash(in.Endpoint), actor.UUID).Scan(&gone)
			if removed = err == nil; removed {
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, "DELETE FROM removed_notification_devices WHERE endpoint_hash=?", tokenHash(in.Endpoint)); err != nil {
			return err
		}
		now := utcTimestamp(time.Now())
		var owner string
		err = tx.QueryRowContext(ctx, "SELECT user_uuid FROM notification_devices WHERE endpoint=?", in.Endpoint).Scan(&owner)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// One browser keeps one address: an earlier one of this sign-in, or
		// another person's use of this browser, is over.
		if _, err := tx.ExecContext(ctx, "DELETE FROM notification_devices WHERE endpoint=?1 AND user_uuid<>?2 OR session_id=?3 AND endpoint<>?1", in.Endpoint, actor.UUID, session); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO notification_devices(user_uuid,session_id,endpoint,public_key,auth_secret,user_agent,created_at,last_used_at) VALUES(?,?,?,?,?,nullif(?,''),?,?)
		 ON CONFLICT(endpoint) DO UPDATE SET session_id=excluded.session_id,public_key=excluded.public_key,auth_secret=excluded.auth_secret,user_agent=excluded.user_agent,last_used_at=excluded.last_used_at RETURNING id`,
			actor.UUID, session, in.Endpoint, public, secret, deviceFrom(ctx).userAgent, now, now).Scan(&id); err != nil {
			return err
		}
		if owner == actor.UUID {
			return nil
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM notification_devices WHERE user_uuid=?1 AND id NOT IN (SELECT id FROM notification_devices WHERE user_uuid=?1 ORDER BY id=?2 DESC,last_used_at DESC,id DESC LIMIT ?3)", actor.UUID, id, notificationDeviceLimit); err != nil {
			return err
		}
		return auditDetails(ctx, tx, actor.UUID, "account.notification_device_on", map[string]any{"device_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	if gone {
		fail(w, 410, "DEVICE_GONE", "This device's address stopped working; it needs a new one")
		return
	}
	if removed {
		fail(w, 409, "DEVICE_OFF", "Notifications were turned off for this device")
		return
	}
	respond(w, 200, map[string]any{"id": id})
}

// keepDeviceOff remembers an address that was turned off or is gone, so opening
// MUM there doesn't add it again.
func keepDeviceOff(ctx context.Context, tx *sql.Tx, endpoint, user string, gone bool) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO removed_notification_devices(endpoint_hash,user_uuid,gone) VALUES(?,?,?) ON CONFLICT(endpoint_hash) DO UPDATE SET user_uuid=excluded.user_uuid,gone=excluded.gone", tokenHash(endpoint), user, gone)
	return err
}

// removeNotificationDevice serves DELETE /api/account/notification-devices/{device}.
func (a *App) removeNotificationDevice(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("device"), 10, 64)
	if err != nil || id < 1 {
		fail(w, 404, "NOT_FOUND", "Device not found")
		return
	}
	err = a.store.write(r.Context(), func(tx *sql.Tx) error {
		if err := accountPreferenceAuthority(r.Context(), tx, actor.UUID, bearer(r)); err != nil {
			return err
		}
		var endpoint string
		if err := tx.QueryRowContext(r.Context(), "DELETE FROM notification_devices WHERE id=? AND user_uuid=? RETURNING endpoint", id, actor.UUID).Scan(&endpoint); errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := keepDeviceOff(r.Context(), tx, endpoint, actor.UUID, false); err != nil {
			return err
		}
		return auditDetails(r.Context(), tx, actor.UUID, "account.notification_device_off", map[string]any{"device_id": id})
	})
	if err != nil {
		domainError(w, err)
		return
	}
	respond(w, 200, map[string]any{"removed": true})
}

// testNotificationDevice serves POST /api/account/notification-devices/test:
// sends one message to the device that asks and waits for the answer.
func (a *App) testNotificationDevice(w http.ResponseWriter, r *http.Request) {
	actor, ok := a.principal(w, r)
	if !ok {
		return
	}
	if !a.deviceTestLimits.allow(actor.UUID, time.Now()) {
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "TOO_MANY_TESTS", "Too many tests; wait a minute and try again")
		return
	}
	var d notificationDevice
	err := a.store.reader.QueryRowContext(r.Context(), `SELECT d.id,d.user_uuid,d.endpoint,d.public_key,d.auth_secret,d.created_at FROM notification_devices d
	 JOIN session_access_tokens t ON t.session_id=d.session_id WHERE t.token_hash=? AND d.user_uuid=? ORDER BY d.id DESC LIMIT 1`, tokenHash(bearer(r)), actor.UUID).
		Scan(&d.ID, &d.User, &d.Endpoint, &d.PublicKey, &d.Secret, &d.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 409, "DEVICE_OFF", "Turn notifications on for this device first")
		return
	}
	if err != nil {
		domainError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), deliveryTimeout)
	defer cancel()
	test := deviceMessage{Title: "MUM", Body: "Notifications work on this device.", URL: notificationSettingsLink, Tag: "mum-test"}
	result := a.sendToDevice(ctx, d, test)
	for range newDeviceTestRetries {
		if result.Code != deviceNotReady {
			break
		}
		time.Sleep(a.newDeviceWait)
		result = a.sendToDevice(ctx, d, test)
	}
	switch result.Code {
	case deliverySent:
		respond(w, 200, map[string]any{"sent": true})
	case deliveryInvalid:
		if err := a.store.write(r.Context(), func(tx *sql.Tx) error { return forgetDevice(r.Context(), tx, d.ID) }); err != nil {
			domainError(w, err)
			return
		}
		fail(w, 409, "DEVICE_OFF", "This device stopped accepting notifications; turn them on again")
	case deviceNotReady:
		fail(w, 502, "PUSH_REFUSED", "This device isn't ready for notifications yet; try again in a minute")
	case deliveryUnreachable, deliveryUnconfirmed:
		fail(w, 502, "PUSH_UNREACHABLE", "MUM couldn't reach the notification service of this device; check that your server can reach the internet")
	default:
		fail(w, 502, "PUSH_REFUSED", "The notification service of this device refused the message; try again later")
	}
}
