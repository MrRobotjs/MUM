package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Sending notices to phones and computers. A new notice is noted in the same
// transaction that writes it. This worker then finds who may see it and wants
// it on their devices, and sends it to each. Both steps read the person's
// permissions and choices again, so a notice never reaches someone who lost
// access meanwhile. A message that may have arrived isn't sent twice.

const (
	deviceNoticeTick     = 2 * time.Second
	deviceNoticeBatch    = 50
	deviceSendsAtOnce    = 8
	deviceMaxAttempts    = 6
	deviceMessageSeconds = 3 * 24 * 60 * 60 // kept for a device that is off
	deviceTitleMax       = 100
	deviceBodyMax        = 400

	// For this long after a device was added, its push service saying that it
	// doesn't know the address isn't final.
	newDeviceTime        = 2 * time.Minute
	newDeviceTestRetries = 4
	deviceNotReady       = "DEVICE_NOT_READY"
)

const notificationSettingsLink = "/account?tab=notifications"

type notificationDevice struct {
	ID        int64
	User      string
	Endpoint  string
	PublicKey []byte
	Secret    []byte
	CreatedAt string
}

// deviceMessage is what a device shows and the page it opens.
type deviceMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

func (a *App) runDeviceNotificationsLoop(ctx context.Context) {
	ticker := time.NewTicker(deviceNoticeTick)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil {
			more, err := a.runDeviceNotifications(ctx)
			if err != nil && ctx.Err() == nil {
				a.logger.Warn("Device notifications failed", "code", consoleErrorCode(err))
			}
			if err != nil || !more {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// runDeviceNotifications queues new notices, then sends some that are due. It
// reports whether it did anything.
func (a *App) runDeviceNotifications(ctx context.Context) (bool, error) {
	queued, err := a.queueDeviceNotices(ctx)
	if err != nil {
		return false, err
	}
	sent, err := a.sendDueDeviceNotices(ctx)
	return queued || sent, err
}

// queueDeviceNotices works out which devices each new notice is for.
func (a *App) queueDeviceNotices(ctx context.Context) (bool, error) {
	type target struct {
		notice int64
		user   string
	}
	notices, targets := []int64{}, []target{}
	err := func() error {
		tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		rows, err := tx.QueryContext(ctx, `SELECT n.id,d.user_uuid FROM (SELECT notification_id FROM device_notices ORDER BY notification_id LIMIT ?) p JOIN admin_notifications n ON n.id=p.notification_id
		 LEFT JOIN (SELECT DISTINCT user_uuid FROM notification_devices) d ON n.audience='administrators' OR d.user_uuid=n.recipient_uuid ORDER BY n.id`, deviceNoticeBatch)
		if err != nil {
			return err
		}
		candidates := []target{}
		for rows.Next() {
			var notice int64
			var user sql.NullString
			if err := rows.Scan(&notice, &user); err != nil {
				rows.Close()
				return err
			}
			if len(notices) == 0 || notices[len(notices)-1] != notice {
				notices = append(notices, notice)
			}
			if user.Valid {
				candidates = append(candidates, target{notice, user.String})
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		viewers := map[string]notificationViewer{}
		for _, c := range candidates {
			viewer, known := viewers[c.user]
			if !known {
				if viewer, err = deviceNoticeViewer(ctx, tx, c.user); err != nil {
					return err
				}
				viewers[c.user] = viewer
			}
			var wanted bool
			if viewer.UUID == "" {
				continue
			}
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1"+notificationFrom+unreadNoticeSQL+" AND n.id=?)", viewer.args(c.notice)...).Scan(&wanted); err != nil {
				return err
			}
			if wanted {
				targets = append(targets, c)
			}
		}
		return nil
	}()
	if err != nil || len(notices) == 0 {
		return false, err
	}
	return true, a.store.write(ctx, func(tx *sql.Tx) error {
		now := utcTimestamp(time.Now())
		for _, t := range targets {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO device_deliveries(notification_id,device_id,next_attempt_at)
			 SELECT n.id,d.id,? FROM admin_notifications n JOIN notification_devices d ON d.user_uuid=? WHERE n.id=?`, now, t.user, t.notice); err != nil {
				return err
			}
		}
		for _, notice := range notices {
			if _, err := tx.ExecContext(ctx, "DELETE FROM device_notices WHERE notification_id=?", notice); err != nil {
				return err
			}
		}
		return nil
	})
}

const unreadNoticeSQL = " AND n.resolved=0 AND coalesce(r.is_read,0)=0"

// deviceNoticeViewer is what the person may see and wants on their devices.
// Without a UUID the account can't use MUM now.
func deviceNoticeViewer(ctx context.Context, tx *sql.Tx, user string) (notificationViewer, error) {
	if _, err := loadPrincipal(ctx, tx, user); errors.Is(err, ErrForbidden) {
		return notificationViewer{}, nil
	} else if err != nil {
		return notificationViewer{}, err
	}
	return readNotificationViewer(ctx, tx, user, true)
}

type deviceDelivery struct {
	Notice, Device int64
	Attempts       int
	result         deliveryResult
}

// sendDueDeviceNotices takes some due messages off the queue and sends them.
// Only one that surely didn't arrive goes back.
func (a *App) sendDueDeviceNotices(ctx context.Context) (bool, error) {
	var due bool
	now := time.Now()
	if err := a.store.reader.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM device_deliveries WHERE next_attempt_at<=?)", utcTimestamp(now)).Scan(&due); err != nil || !due {
		return false, err
	}
	deliveries := []*deviceDelivery{}
	err := a.store.write(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `DELETE FROM device_deliveries WHERE (notification_id,device_id) IN (
		  SELECT notification_id,device_id FROM device_deliveries WHERE next_attempt_at<=? ORDER BY next_attempt_at,notification_id,device_id LIMIT ?) RETURNING notification_id,device_id,attempts`, utcTimestamp(now), deviceSendsAtOnce)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d deviceDelivery
			if err := rows.Scan(&d.Notice, &d.Device, &d.Attempts); err != nil {
				return err
			}
			deliveries = append(deliveries, &d)
		}
		return rows.Err()
	})
	if err != nil {
		return false, err
	}
	var wg sync.WaitGroup
	for _, d := range deliveries {
		wg.Go(func() {
			sendCtx, cancel := context.WithTimeout(ctx, deliveryTimeout)
			defer cancel()
			d.result = a.sendDeviceNotice(sendCtx, d)
		})
	}
	wg.Wait()
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return true, a.store.write(finishCtx, func(tx *sql.Tx) error {
		for _, d := range deliveries {
			if d.result.Code == deliveryInvalid {
				if err := forgetDevice(finishCtx, tx, d.Device); err != nil {
					return err
				}
				continue
			}
			attempts := d.Attempts + 1
			if !d.result.Retry || attempts >= deviceMaxAttempts {
				if d.result.Code != deliverySent && d.result.Code != "" {
					a.logger.Warn("A device notification wasn't delivered", "device_id", d.Device, "code", d.result.Code)
				}
				continue
			}
			wait := d.result.Wait
			if wait == 0 {
				wait = deliveryBackoff[attempts-1]
			}
			if _, err := tx.ExecContext(finishCtx, `INSERT OR IGNORE INTO device_deliveries(notification_id,device_id,attempts,next_attempt_at)
			 SELECT n.id,d.id,?,? FROM admin_notifications n JOIN notification_devices d ON d.id=? WHERE n.id=?`, attempts, utcTimestamp(time.Now().Add(wait)), d.Device, d.Notice); err != nil {
				return err
			}
		}
		return nil
	})
}

// sendDeviceNotice words the notice for the device's owner as things stand
// now and sends it. An empty result means there is nothing left to send.
func (a *App) sendDeviceNotice(ctx context.Context, d *deviceDelivery) deliveryResult {
	device, message, err := a.readDeviceNotice(ctx, d.Notice, d.Device)
	if errors.Is(err, sql.ErrNoRows) {
		return deliveryResult{}
	}
	if err != nil {
		return deliveryResult{Code: deliveryUnreachable, Retry: true}
	}
	return a.sendToDevice(ctx, device, message)
}

func (a *App) readDeviceNotice(ctx context.Context, notice, id int64) (notificationDevice, deviceMessage, error) {
	var d notificationDevice
	var m deviceMessage
	tx, err := a.store.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return d, m, err
	}
	defer tx.Rollback()
	var hide bool
	if err := tx.QueryRowContext(ctx, `SELECT d.id,d.user_uuid,d.endpoint,d.public_key,d.auth_secret,d.created_at,u.hide_notification_details FROM notification_devices d JOIN user_accounts u ON u.uuid=d.user_uuid WHERE d.id=?`, id).
		Scan(&d.ID, &d.User, &d.Endpoint, &d.PublicKey, &d.Secret, &d.CreatedAt, &hide); err != nil {
		return d, m, err
	}
	viewer, err := deviceNoticeViewer(ctx, tx, d.User)
	if err != nil {
		return d, m, err
	}
	if viewer.UUID == "" {
		return d, m, sql.ErrNoRows
	}
	items, err := readNotices(ctx, tx, viewer, nil, unreadNoticeSQL+" AND n.id=?", notice)
	if err != nil {
		return d, m, err
	}
	if len(items) == 0 {
		return d, m, sql.ErrNoRows
	}
	m = deviceMessage{Title: clip(items[0].Title, deviceTitleMax), Body: clip(items[0].Message, deviceBodyMax), URL: "/", Tag: "mum-" + strconv.FormatInt(notice, 10)}
	if items[0].Link != nil {
		m.URL = *items[0].Link
	}
	if hide {
		m.Title, m.Body = "MUM", "New notification in MUM"
	}
	return d, m, nil
}

// sendToDevice encrypts a message and hands it to the device's push service.
func (a *App) sendToDevice(ctx context.Context, d notificationDevice, m deviceMessage) deliveryResult {
	endpoint, ok := webPushEndpoint(d.Endpoint)
	if !ok {
		return deliveryResult{Code: deliveryInvalid}
	}
	key, err := a.deviceMessageKey(ctx)
	if err != nil {
		return deliveryResult{Code: deliveryUnreachable, Retry: true}
	}
	encoded, err := json.Marshal(m)
	if err != nil || len(encoded) > webPushMaxText {
		return deliveryResult{Code: deliveryRejected}
	}
	sealed, err := encryptWebPush(encoded, d.PublicKey, d.Secret)
	if err != nil {
		return deliveryResult{Code: deliveryRejected}
	}
	authorization, err := webPushAuthorization(key, endpoint, time.Now())
	if err != nil {
		return deliveryResult{Code: deliveryRejected}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(sealed))
	if err != nil {
		return deliveryResult{Code: deliveryRejected}
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Content-Encoding", "aes128gcm")
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("TTL", strconv.Itoa(deviceMessageSeconds))
	request.Header.Set("Urgency", "high")
	response, err := a.pushHTTP.Do(request)
	if err != nil {
		if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "dial" {
			return deliveryResult{Code: deliveryUnreachable, Retry: true}
		}
		return deliveryResult{Code: deliveryUnconfirmed}
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	switch status := response.StatusCode; {
	case status >= 200 && status < 300:
		return deliveryResult{Code: deliverySent}
	case status == 404 || status == 410:
		// A push service can need some seconds before it knows a new address.
		if added, err := time.Parse(time.RFC3339, d.CreatedAt); err == nil && time.Since(added) < newDeviceTime {
			return deliveryResult{Code: deviceNotReady, Retry: true}
		}
		// The device turned notifications off or no longer exists.
		return deliveryResult{Code: deliveryInvalid}
	case status == 429:
		return deliveryResult{Code: deliveryRateLimited, Retry: true, Wait: retryAfter(response.Header.Get("Retry-After"))}
	case status >= 500:
		return deliveryResult{Code: "PUSH_SERVICE_ERROR", Retry: true}
	}
	return deliveryResult{Code: deliveryRejected}
}

// forgetDevice removes a device whose address no longer works. Its browser may
// still hold that address; the next time MUM opens there it gets a new one.
func forgetDevice(ctx context.Context, tx *sql.Tx, id int64) error {
	var endpoint, user string
	if err := tx.QueryRowContext(ctx, "DELETE FROM notification_devices WHERE id=? RETURNING endpoint,user_uuid", id).Scan(&endpoint, &user); errors.Is(err, sql.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	return keepDeviceOff(ctx, tx, endpoint, user, true)
}
