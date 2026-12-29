package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

// A secret another service gave MUM is stored sealed with a key kept in a file
// of its own beside the database. Without that file it has to be entered again.
type sealedSecret struct {
	file  string
	label []byte
}

var (
	stripeSecret     = sealedSecret{"stripe.key", []byte("stripe.v1")}
	discordBotSecret = sealedSecret{"discord.key", []byte("discord.bot.v1")}
)

var errSecretKeyLost = errors.New("the file that protects this secret is missing or doesn't match")

func (s *Store) secretAEAD(kind sealedSecret, create bool) (cipher.AEAD, error) {
	s.secretsMu.Lock()
	defer s.secretsMu.Unlock()
	path := filepath.Join(s.dataDir, kind.file)
	key, err := os.ReadFile(path)
	if create && (errors.Is(err, os.ErrNotExist) || err == nil && len(key) != 32) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err == nil {
			err = os.WriteFile(path, key, 0600)
		}
	}
	if err != nil || len(key) != 32 {
		return nil, errors.Join(errSecretKeyLost, err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (s *Store) sealSecret(kind sealedSecret, secret string) ([]byte, error) {
	aead, err := s.secretAEAD(kind, true)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, []byte(secret), kind.label), nil
}

func (s *Store) openSecret(kind sealedSecret, sealed []byte) (string, error) {
	aead, err := s.secretAEAD(kind, false)
	if err != nil {
		return "", err
	}
	if len(sealed) < aead.NonceSize() {
		return "", errSecretKeyLost
	}
	plain, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], kind.label)
	if err != nil {
		return "", errSecretKeyLost
	}
	return string(plain), nil
}
