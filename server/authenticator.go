package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// An account can add an authenticator app: after its password, media server
// or Discord sign-in is accepted, MUM asks for a time-based code (RFC 6238:
// SHA-1, 6 digits, 30 seconds, the settings every app supports) or one of the
// account's recovery codes before it starts a session.

const (
	authenticatorStep       = 30 // seconds
	authenticatorSecretSize = 20 // bytes, the size RFC 4226 recommends
	recoveryCodeCount       = 10
	recoveryCodeLength      = 8
	// Letters and digits that can't be mistaken for each other.
	recoveryCodeAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"

	codeCheckLifetime = 10 * time.Minute
	setupLifetime     = 15 * time.Minute
	// After every fifth wrong code in a row, codes wait: 15 minutes, then
	// twice as long each time, up to a day.
	wrongCodesAllowed = 5
	firstCodeWait     = 15 * time.Minute
	longestCodeWait   = 24 * time.Hour
)

var errAuthenticatorKey = errors.New("authenticator key missing or changed")

// authenticatorKeys protect what the database holds about authenticator apps.
type authenticatorKeys struct {
	seal  cipher.AEAD
	codes []byte
}

// authenticatorKeys reads authenticator.key. create makes it for the first
// authenticator app; a key that was lost or changed is never replaced.
// Call it before a transaction, never inside one.
func (s *Store) authenticatorKeys(ctx context.Context, create bool) (authenticatorKeys, error) {
	s.secretsMu.Lock()
	defer s.secretsMu.Unlock()
	var expected string
	err := s.reader.QueryRowContext(ctx, "SELECT key_hash FROM authenticator_key_metadata WHERE singleton=1").Scan(&expected)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return authenticatorKeys{}, err
	}
	path := filepath.Join(s.dataDir, "authenticator.key")
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && create && expected == "" {
		key, err = createKeyFile(path)
	}
	if err != nil || len(key) != 32 {
		return authenticatorKeys{}, errAuthenticatorKey
	}
	digest := tokenHash(string(key))
	if expected == "" && create {
		err := s.write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, "INSERT INTO authenticator_key_metadata(singleton,key_hash) VALUES(1,?)", digest)
			return err
		})
		if err != nil {
			return authenticatorKeys{}, err
		}
		expected = digest
	}
	if expected != digest {
		return authenticatorKeys{}, errAuthenticatorKey
	}
	block, err := aes.NewCipher(keyedHash(key, "authenticator.secret.v1"))
	if err != nil {
		return authenticatorKeys{}, err
	}
	seal, err := cipher.NewGCM(block)
	return authenticatorKeys{seal, keyedHash(key, "authenticator.recovery.v1")}, err
}

func newAuthenticatorSecret() []byte {
	secret := make([]byte, authenticatorSecretSize)
	if _, err := rand.Read(secret); err != nil {
		panic(err)
	}
	return secret
}

func keyedHash(key []byte, text string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(text))
	return mac.Sum(nil)
}

// sealSecret encrypts an account's authenticator secret for that account only.
func (k authenticatorKeys) sealSecret(user string, secret []byte) ([]byte, error) {
	nonce := make([]byte, k.seal.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.seal.Seal(nonce, nonce, secret, []byte(user)), nil
}

func (k authenticatorKeys) openSecret(user string, sealed []byte) ([]byte, error) {
	size := k.seal.NonceSize()
	if len(sealed) < size {
		return nil, errAuthenticatorKey
	}
	secret, err := k.seal.Open(nil, sealed[:size], sealed[size:], []byte(user))
	if err != nil {
		return nil, errAuthenticatorKey
	}
	return secret, nil
}

func (k authenticatorKeys) recoveryHash(user, code string) string {
	return hex.EncodeToString(keyedHash(k.codes, user+":"+code))
}

// authenticatorCode is the 6-digit code of one time step.
func authenticatorCode(secret []byte, step int64) string {
	mac := hmac.New(sha1.New, secret)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:at+4])&0x7fffffff)%1000000)
}

// matchAuthenticatorCode finds the time step a code belongs to: the current
// one, or the one before or after it for a clock that is a little off. Steps
// up to last were used already.
func matchAuthenticatorCode(secret []byte, code string, last int64, now time.Time) (int64, bool) {
	current, found := now.Unix()/authenticatorStep, int64(0)
	for step := current - 1; step <= current+1; step++ {
		if subtle.ConstantTimeCompare([]byte(authenticatorCode(secret, step)), []byte(code)) == 1 && step > last {
			found = step
		}
	}
	return found, found != 0
}

// authenticatorAddress is what the QR code holds.
func authenticatorAddress(app, account string, secret []byte) string {
	app = strings.TrimSpace(strings.ReplaceAll(app, ":", " "))
	if app == "" {
		app = "MUM"
	}
	return "otpauth://totp/" + url.PathEscape(app) + ":" + url.PathEscape(account) + "?secret=" + authenticatorText(secret) + "&issuer=" + url.PathEscape(app)
}

var authenticatorEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// authenticatorText is the secret as people type it into an app.
func authenticatorText(secret []byte) string {
	return authenticatorEncoding.EncodeToString(secret)
}

// replaceRecoveryCodes gives an account new recovery codes; earlier ones stop working.
func replaceRecoveryCodes(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, user string) ([]string, error) {
	if _, err := tx.ExecContext(ctx, "DELETE FROM account_recovery_codes WHERE user_uuid=?", user); err != nil {
		return nil, err
	}
	codes := make([]string, 0, recoveryCodeCount)
	for len(codes) < recoveryCodeCount {
		var code strings.Builder
		for range recoveryCodeLength {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(recoveryCodeAlphabet))))
			if err != nil {
				return nil, err
			}
			code.WriteByte(recoveryCodeAlphabet[n.Int64()])
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO account_recovery_codes(user_uuid,code_hash) VALUES(?,?)", user, keys.recoveryHash(user, code.String())); err != nil {
			return nil, err
		}
		codes = append(codes, code.String()[:recoveryCodeLength/2]+"-"+code.String()[recoveryCodeLength/2:])
	}
	return codes, nil
}

// codeCheck is how an entered code turned out.
type codeCheck struct {
	Right    bool
	Recovery bool
	// Wait is when codes are taken again after too many wrong ones.
	Wait time.Time
}

// checkAuthenticatorCode checks a 6-digit code or a recovery code and uses it
// up. A wrong one is counted, so the caller must commit the transaction
// whatever the outcome.
func checkAuthenticatorCode(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, user, code string, now time.Time) (codeCheck, error) {
	var sealed []byte
	var last int64
	var wrong int
	var locked string
	err := tx.QueryRowContext(ctx, "SELECT secret,last_step,wrong_codes,coalesce(locked_until,'') FROM account_authenticators WHERE user_uuid=?", user).Scan(&sealed, &last, &wrong, &locked)
	if errors.Is(err, sql.ErrNoRows) {
		return codeCheck{}, errAuthenticatorOff
	}
	if err != nil {
		return codeCheck{}, err
	}
	if locked > utcTimestamp(now) {
		until, err := time.Parse(time.RFC3339, locked)
		return codeCheck{Wait: until}, err
	}
	secret, err := keys.openSecret(user, sealed)
	if err != nil {
		return codeCheck{}, err
	}
	code = strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(code))
	check := codeCheck{}
	if len(code) == recoveryCodeLength {
		result, err := tx.ExecContext(ctx, "DELETE FROM account_recovery_codes WHERE user_uuid=? AND code_hash=?", user, keys.recoveryHash(user, code))
		if err != nil {
			return check, err
		}
		used, _ := result.RowsAffected()
		check.Right, check.Recovery = used == 1, used == 1
	} else if step, ok := matchAuthenticatorCode(secret, code, last, now); ok {
		last, check.Right = step, true
	}
	if check.Right {
		if check.Recovery {
			if err := notifyAuthenticator(ctx, tx, user, noticeRecoveryCodeUsed); err != nil {
				return check, err
			}
		}
		_, err := tx.ExecContext(ctx, "UPDATE account_authenticators SET last_step=?,wrong_codes=0,locked_until=NULL WHERE user_uuid=?", last, user)
		return check, err
	}
	wrong++
	if wrong%wrongCodesAllowed == 0 {
		wait := firstCodeWait
		for range wrong/wrongCodesAllowed - 1 {
			if wait *= 2; wait >= longestCodeWait {
				wait = longestCodeWait
				break
			}
		}
		check.Wait = now.Add(wait)
		if err := notifyAuthenticator(ctx, tx, user, noticeWrongCodes); err != nil {
			return check, err
		}
	}
	var until any
	if !check.Wait.IsZero() {
		until = utcTimestamp(check.Wait)
	}
	_, err = tx.ExecContext(ctx, "UPDATE account_authenticators SET wrong_codes=?,locked_until=? WHERE user_uuid=?", wrong, until, user)
	return check, err
}

func authenticatorOn(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	var on bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_authenticators WHERE user_uuid=?)", user).Scan(&on)
	return on, err
}

// removeAuthenticator turns an account's authenticator app off and reports
// whether it was on.
func removeAuthenticator(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	result, err := tx.ExecContext(ctx, "DELETE FROM account_authenticators WHERE user_uuid=?", user)
	if err != nil {
		return false, err
	}
	for _, table := range []string{"account_recovery_codes", "authenticator_setups", "sign_in_code_checks"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE user_uuid=?", user); err != nil {
			return false, err
		}
	}
	removed, err := result.RowsAffected()
	return removed == 1, err
}

// startCodeCheck holds an accepted sign-in until its code is entered. No
// session exists before that.
func startCodeCheck(ctx context.Context, tx *sql.Tx, user string, origin sessionOrigin, remember bool) (sessionTokens, error) {
	now := time.Now()
	if _, err := tx.ExecContext(ctx, "DELETE FROM sign_in_code_checks WHERE token_hash IN (SELECT token_hash FROM sign_in_code_checks WHERE expires_at<=? LIMIT 100)", utcTimestamp(now)); err != nil {
		return sessionTokens{}, err
	}
	tokens := sessionTokens{CodeCheck: randomToken(), CodeExpires: now.Add(codeCheckLifetime)}
	_, err := tx.ExecContext(ctx, "INSERT INTO sign_in_code_checks(token_hash,user_uuid,sign_in_origin,via_service_uuid,via_discord_id,audit_action,remember_device,expires_at) VALUES(?,?,?,nullif(?,''),nullif(?,''),?,?,?)",
		tokenHash(tokens.CodeCheck), user, origin.Kind, origin.Service, origin.Discord, origin.Action, remember, utcTimestamp(tokens.CodeExpires))
	return tokens, err
}

// heldCodeCheck is an accepted sign-in that waits for its code.
type heldCodeCheck struct {
	User     string
	Origin   sessionOrigin
	Remember bool
}

// readCodeCheck reads a held sign-in; one that was stopped on a phone has ended.
func readCodeCheck(ctx context.Context, tx *sql.Tx, token string, now time.Time) (heldCodeCheck, error) {
	var h heldCodeCheck
	err := tx.QueryRowContext(ctx, `SELECT user_uuid,sign_in_origin,coalesce(via_service_uuid,''),coalesce(via_discord_id,''),audit_action,remember_device FROM sign_in_code_checks
	 WHERE token_hash=?1 AND expires_at>?2 AND NOT EXISTS(SELECT 1 FROM sign_in_approvals WHERE code_check=?1 AND state='stopped')`, tokenHash(token), utcTimestamp(now)).
		Scan(&h.User, &h.Origin.Kind, &h.Origin.Service, &h.Origin.Discord, &h.Origin.Action, &h.Remember)
	if errors.Is(err, sql.ErrNoRows) {
		err = errCodeCheckEnded
	}
	return h, err
}

// finishHeldSignIn starts the session of a held sign-in. The account and its
// way of signing in are checked again.
func finishHeldSignIn(ctx context.Context, tx *sql.Tx, token string, h heldCodeCheck) (sessionTokens, error) {
	if _, err := tx.ExecContext(ctx, "DELETE FROM sign_in_code_checks WHERE token_hash=?", tokenHash(token)); err != nil {
		return sessionTokens{}, err
	}
	return startSession(ctx, tx, h.User, h.Origin, h.Remember)
}

// finishCodeCheck checks the code of a held sign-in and, when it is right,
// starts the session.
func finishCodeCheck(ctx context.Context, tx *sql.Tx, keys authenticatorKeys, token, code string, now time.Time) (codeCheck, sessionTokens, string, error) {
	held, err := readCodeCheck(ctx, tx, token, now)
	if err != nil {
		return codeCheck{}, sessionTokens{}, "", err
	}
	check, err := checkAuthenticatorCode(ctx, tx, keys, held.User, code, now)
	if err != nil || !check.Right {
		return check, sessionTokens{}, held.User, err
	}
	held.Origin.PassedCode = true
	tokens, err := finishHeldSignIn(ctx, tx, token, held)
	return check, tokens, held.User, err
}

const (
	noticeAuthenticatorOn      = "AUTHENTICATOR_ON"
	noticeAuthenticatorOff     = "AUTHENTICATOR_OFF"
	noticeAuthenticatorRemoved = "AUTHENTICATOR_REMOVED"
	noticeRecoveryCodeUsed     = "RECOVERY_CODE_USED"
	noticeRecoveryCodesMade    = "RECOVERY_CODES_MADE"
	noticeWrongCodes           = "WRONG_SIGN_IN_CODES"
)

// authenticatorNoticesSQL lists the kinds of authenticatorNotices.
const authenticatorNoticesSQL = `'AUTHENTICATOR_ON','AUTHENTICATOR_OFF','AUTHENTICATOR_REMOVED','RECOVERY_CODE_USED','RECOVERY_CODES_MADE','WRONG_SIGN_IN_CODES'`

// authenticatorNotices words the notices about someone's own authenticator app.
var authenticatorNotices = map[string][2]string{
	noticeAuthenticatorOn:      {"Authenticator app turned on", "Signing in to your account now asks for a code. If this wasn’t you, change your password and tell the person who runs MUM."},
	noticeAuthenticatorOff:     {"Authenticator app turned off", "Its codes and your recovery codes no longer work. If this wasn’t you, change your password and set it up again."},
	noticeAuthenticatorRemoved: {"Authenticator app turned off for you", "The owner turned off your authenticator app and signed you out everywhere. You can set it up again."},
	noticeRecoveryCodeUsed:     {"Recovery code used", "Someone used one of your recovery codes. If this wasn’t you, change your password and make new recovery codes."},
	noticeRecoveryCodesMade:    {"New recovery codes", "Your earlier recovery codes stopped working. If you didn’t make new ones, change your password."},
	noticeWrongCodes:           {"Wrong sign-in codes", "Someone entered 5 wrong codes for your account, so codes have to wait a while. If this wasn’t you, someone else can use one of your logins: change its password."},
}

func notifyAuthenticator(ctx context.Context, tx *sql.Tx, user, kind string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_notifications(notification_type,audience,recipient_uuid) VALUES(?,'recipient',?)", kind, user)
	return err
}
