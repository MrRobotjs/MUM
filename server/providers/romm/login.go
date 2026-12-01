package romm

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"app/server/providers/provider"
)

// VerifyLogin checks the current user with their own credentials without
// sending the administrator API key or creating a persistent session.
func (s *Server) VerifyLogin(ctx context.Context, username, password string) (provider.VerifiedLogin, error) {
	if strings.Contains(username, ":") {
		return provider.VerifiedLogin{}, provider.ErrInvalidLogin
	}
	var user struct {
		ID      *int64 `json:"id"`
		Name    string `json:"username"`
		Enabled *bool  `json:"enabled"`
	}
	authorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
	if err := s.transport.JSON(ctx, http.MethodGet, s.url+"/api/users/me", func(h http.Header) { h.Set("Authorization", authorization) }, nil, &user); err != nil {
		return provider.VerifiedLogin{}, provider.LoginRefused(err)
	}
	if user.ID == nil || *user.ID < 1 || !provider.ValidText(user.Name, 255) || user.Enabled == nil || !*user.Enabled {
		return provider.VerifiedLogin{}, errors.New("server login answer lacks an active user identity")
	}
	return provider.VerifiedLogin{ID: strconv.FormatInt(*user.ID, 10), Name: user.Name}, nil
}
