package main

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"
)

func decode64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The worked example of RFC 8291, appendix A.
func TestWebPushMatchesTheStandardsExample(t *testing.T) {
	once, err := ecdh.P256().NewPrivateKey(decode64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	device, err := ecdh.P256().NewPublicKey(decode64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := sealWebPush([]byte("When I grow up, I want to be a watermelon"), device, decode64(t, "BTBZMqHH6r4Tts7J_aSIgg"), once, decode64(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if got := base64.RawURLEncoding.EncodeToString(sealed); got != want {
		t.Fatal(got)
	}
}

func TestWebPushOnlyReachesPushServices(t *testing.T) {
	for _, good := range []string{"https://fcm.googleapis.com/fcm/send/abc:def", "https://web.push.apple.com/QAbc", "https://updates.push.services.mozilla.com/wpush/v2/x", "https://wns2-par02p.notify.windows.com/w/?token=x"} {
		if _, ok := webPushEndpoint(good); !ok {
			t.Error("refused", good)
		}
	}
	for _, bad := range []string{"", "http://fcm.googleapis.com/fcm/send/a", "https://127.0.0.1/a", "https://fcm.googleapis.com.evil.example/a", "https://evilpush.apple.com/a", "https://fcm.googleapis.com:8443/a",
		"https://user@fcm.googleapis.com/a", "https://fcm.googleapis.com/", "https://fcm.googleapis.com/a#b", "https://web.push.apple.com/" + strings.Repeat("a", 1024)} {
		if _, ok := webPushEndpoint(bad); ok {
			t.Error("accepted", bad)
		}
	}
}

func TestWebPushRequestIsSignedForItsService(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	endpoint, _ := webPushEndpoint("https://web.push.apple.com/QAbc")
	now := time.Now()
	header, err := webPushAuthorization(key, endpoint, now)
	if err != nil {
		t.Fatal(err)
	}
	token, public, _ := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	raw, _ := key.PublicKey.Bytes()
	if public != base64.RawURLEncoding.EncodeToString(raw) {
		t.Fatal("the public key isn't the signer's")
	}
	parts := strings.Split(token, ".")
	var claims map[string]any
	if json.Unmarshal(decode64(t, parts[1]), &claims) != nil || claims["aud"] != "https://web.push.apple.com" || claims["sub"] != webPushContact || int64(claims["exp"].(float64)) > now.Add(24*time.Hour).Unix() {
		t.Fatal(claims)
	}
	digest, signature := sha256.Sum256([]byte(parts[0]+"."+parts[1])), decode64(t, parts[2])
	if len(signature) != 64 || !ecdsa.Verify(&key.PublicKey, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Fatal("the signature doesn't verify")
	}
}
