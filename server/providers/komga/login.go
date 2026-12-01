package komga

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"app/server/providers/provider"
)

// VerifyLogin checks the current user using their credentials without using
// the administrator API key or creating a persistent browser session.
func (s *Server) VerifyLogin(ctx context.Context, username, password string) (provider.VerifiedLogin, error) {
	if strings.Contains(username, ":") {
		return provider.VerifiedLogin{}, provider.ErrInvalidLogin
	}
	var user struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	}
	authorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
	if err := s.transport.JSON(ctx, http.MethodGet, s.url+"/api/v2/users/me", func(h http.Header) { h.Set("Authorization", authorization) }, nil, &user); err != nil {
		return provider.VerifiedLogin{}, provider.LoginRefused(err)
	}
	if !provider.ValidText(user.ID, 255) || !provider.ValidText(user.Email, 255) {
		return provider.VerifiedLogin{}, errors.New("server login answer lacks a user identity")
	}
	return provider.VerifiedLogin{ID: user.ID, Name: user.Email}, nil
}
