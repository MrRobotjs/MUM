package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Notifications on phones and computers travel through the push service of the
// browser's maker (Web Push, RFC 8030). MUM encrypts each message for the one
// device it is for (RFC 8291), so the service can't read it, and signs the
// request with its own key (VAPID, RFC 8292), so nobody else can use the
// device's address.

const (
	webPushRecordSize = 4096
	// webPushMaxText leaves room for the header, padding mark and tag in the
	// 4096 bytes every push service accepts.
	webPushMaxText = 3900
	// webPushContact tells a push service who runs the sending software.
	webPushContact = "https://github.com/MrRobotjs/MUM"
)

var (
	webPushHosts    = []string{"fcm.googleapis.com", "jmt17.google.com", "updates.push.services.mozilla.com"}
	webPushSuffixes = []string{".push.apple.com", ".push.services.mozilla.com", ".notify.windows.com"}
)

// webPushEndpoint checks a device's address. MUM only ever connects to the
// push services of the browser makers, never to an address someone made up.
func webPushEndpoint(raw string) (*url.URL, bool) {
	if len(raw) > 1024 {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Path == "" || u.Path == "/" || u.Host != u.Hostname() {
		return nil, false
	}
	host := strings.ToLower(u.Host)
	known := slices.Contains(webPushHosts, host) || slices.ContainsFunc(webPushSuffixes, func(suffix string) bool { return strings.HasSuffix(host, suffix) })
	return u, known
}

// sealWebPush encrypts a message for one device: device is its public key,
// auth the secret it shared, once a key pair made for this message only.
func sealWebPush(message []byte, device *ecdh.PublicKey, auth []byte, once *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	shared, err := once.ECDH(device)
	if err != nil {
		return nil, err
	}
	sender := once.PublicKey().Bytes()
	ikm, err := hkdf.Key(sha256.New, shared, auth, "WebPush: info\x00"+string(device.Bytes())+string(sender), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	body := slices.Clone(salt)
	body = binary.BigEndian.AppendUint32(body, webPushRecordSize)
	body = append(body, byte(len(sender)))
	body = append(body, sender...)
	// 2 marks the last record.
	return gcm.Seal(body, nonce, append(slices.Clone(message), 2), nil), nil
}

// encryptWebPush seals a message with a fresh key pair and salt.
func encryptWebPush(message, devicePublic, auth []byte) ([]byte, error) {
	device, err := ecdh.P256().NewPublicKey(devicePublic)
	if err != nil {
		return nil, err
	}
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return sealWebPush(message, device, auth, once, salt)
}

// webPushAuthorization is the signed proof that the request comes from this
// MUM, good for one push service and twelve hours.
func webPushAuthorization(key *ecdsa.PrivateKey, endpoint *url.URL, now time.Time) (string, error) {
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(struct {
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Contact  string `json:"sub"`
	}{"https://" + endpoint.Host, now.Add(12 * time.Hour).Unix(), webPushContact})
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return "vapid t=" + signed + "." + encode(signature) + ", k=" + encode(public), nil
}
