package tofa

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"app/server/providers/provider"
)

// SignInServerID identifies the configured server for cloud authorization.
func (s *Server) SignInServerID(ctx context.Context) (string, error) {
	var status struct {
		Claimed bool   `json:"claimed"`
		ID      string `json:"server_id"`
	}
	if err := s.transport.JSON(ctx, http.MethodGet, s.url+"/api/v1/auth/status", nil, nil, &status); err != nil {
		return "", err
	}
	if !status.Claimed || !uuid.MatchString(status.ID) {
		return "", errors.New("server has no cloud identity")
	}
	return strings.ToLower(status.ID), nil
}

// SignInCurrentUser identifies the account authorized by a server-scoped token.
func (s *Server) SignInCurrentUser(ctx context.Context, token string) (provider.VerifiedLogin, error) {
	if token == "" || len(token) > 8192 || strings.ContainsAny(token, "\r\n") {
		return provider.VerifiedLogin{}, errors.New("invalid server authorization")
	}
	var user struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Disabled *bool  `json:"disabled"`
	}
	if err := s.transport.JSON(ctx, http.MethodGet, s.url+"/api/v1/users/me", func(h http.Header) { h.Set("Authorization", "Bearer "+token) }, nil, &user); err != nil {
		return provider.VerifiedLogin{}, err
	}
	if !uuid.MatchString(user.ID) || !provider.ValidText(user.Username, 255) || user.Disabled == nil || *user.Disabled {
		return provider.VerifiedLogin{}, errors.New("server login answer lacks an active user identity")
	}
	return provider.VerifiedLogin{ID: strings.ToLower(user.ID), Name: user.Username}, nil
}
