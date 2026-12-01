package tofa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const cloudOrigin = "https://api.tofa.tv"
const cloudResponseLimit = 1 << 20

// CloudClient communicates only with the Tofa cloud API.
type CloudClient struct{ client *http.Client }

func NewCloudClient(client *http.Client) *CloudClient {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	copy := *client
	copy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if copy.Timeout == 0 {
		copy.Timeout = 15 * time.Second
	}
	return &CloudClient{client: &copy}
}

type CloudDeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int64  `json:"expires_in"`
	Interval                int64  `json:"interval"`
}
type CloudToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}
type CloudServer struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Role           string  `json:"role"`
	Online         bool    `json:"online"`
	ConnectionType string  `json:"connection_type"`
	ConnectURL     *string `json:"connect_url"`
}
type CloudPollState string

const (
	CloudPollComplete CloudPollState = "complete"
	CloudPollPending  CloudPollState = "pending"
	CloudPollSlowDown CloudPollState = "slow_down"
)

func cloudSecretValid(s string) bool {
	return len(s) > 0 && len(s) <= 8192 && !strings.ContainsAny(s, "\r\n")
}
func cloudUserCodeValid(s string) bool {
	if len(s) == 0 || len(s) > 64 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}
func (c *CloudClient) request(ctx context.Context, method, path, contentType, bearer string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, cloudOrigin+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, errors.New("invalid Tofa cloud request")
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return 0, nil, errors.New("Tofa cloud request failed")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, cloudResponseLimit+1))
	if err != nil || len(data) > cloudResponseLimit {
		return 0, nil, errors.New("invalid Tofa cloud response")
	}
	return resp.StatusCode, data, nil
}
func (c *CloudClient) Begin(ctx context.Context) (CloudDeviceCode, error) {
	var result CloudDeviceCode
	status, data, err := c.request(ctx, http.MethodPost, "/device/code", "application/json", "", []byte(`{"client_name":"MUM","client_type":"dashboard"}`))
	if err != nil {
		return result, err
	}
	if status != http.StatusOK || json.Unmarshal(data, &result) != nil || !cloudSecretValid(result.DeviceCode) || !cloudUserCodeValid(result.UserCode) || result.ExpiresIn <= 0 || result.ExpiresIn > 900 || result.Interval <= 0 || result.Interval > 300 || result.VerificationURI != "https://app.tofa.tv/link" || !validCloudVerificationURI(result.VerificationURIComplete) {
		return CloudDeviceCode{}, errors.New("invalid Tofa cloud device response")
	}
	return result, nil
}
func validCloudVerificationURI(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host == "app.tofa.tv" && u.User == nil && len(raw) <= 2048
}
func validCloudToken(t CloudToken) bool {
	return cloudSecretValid(t.AccessToken) && cloudSecretValid(t.RefreshToken) && strings.EqualFold(t.TokenType, "Bearer") && t.ExpiresIn > 0
}
func (c *CloudClient) Poll(ctx context.Context, code string) (CloudToken, CloudPollState, error) {
	if !cloudSecretValid(code) {
		return CloudToken{}, "", errors.New("invalid Tofa device code")
	}
	form := url.Values{"device_code": {code}, "grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}
	status, data, err := c.request(ctx, http.MethodPost, "/device/token", "application/x-www-form-urlencoded", "", []byte(form.Encode()))
	if err != nil {
		return CloudToken{}, "", err
	}
	if status == http.StatusBadRequest {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &e) == nil {
			switch e.Error {
			case "authorization_pending":
				return CloudToken{}, CloudPollPending, nil
			case "slow_down":
				return CloudToken{}, CloudPollSlowDown, nil
			}
		}
		return CloudToken{}, "", errors.New("Tofa device authorization failed")
	}
	var token CloudToken
	if status != http.StatusOK || json.Unmarshal(data, &token) != nil || !validCloudToken(token) {
		return CloudToken{}, "", errors.New("invalid Tofa cloud token response")
	}
	return token, CloudPollComplete, nil
}
func (c *CloudClient) Servers(ctx context.Context, token string) ([]CloudServer, error) {
	if !cloudSecretValid(token) {
		return nil, errors.New("invalid Tofa cloud authorization")
	}
	result := make([]CloudServer, 0)
	seen := map[string]bool{}
	total := -1
	for offset := 0; offset < 10000; {
		status, data, err := c.request(ctx, http.MethodGet, fmt.Sprintf("/servers?limit=100&offset=%d", offset), "", token, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items  []CloudServer `json:"items"`
			Total  int           `json:"total"`
			Limit  int           `json:"limit"`
			Offset int           `json:"offset"`
		}
		if status != http.StatusOK || json.Unmarshal(data, &page) != nil || page.Items == nil || page.Offset != offset || page.Total < 0 || page.Total > 10000 || page.Limit <= 0 || len(page.Items) > 100 || offset+len(page.Items) > page.Total {
			return nil, errors.New("invalid Tofa server list")
		}
		if total < 0 {
			total = page.Total
		} else if total != page.Total {
			return nil, errors.New("Tofa server list changed during sign-in")
		}
		for _, s := range page.Items {
			id := strings.ToLower(s.ID)
			if !uuid.MatchString(s.ID) || !cloudSecretValid(s.Name) || len(s.Name) > 255 || seen[id] {
				return nil, errors.New("invalid Tofa server list")
			}
			seen[id] = true
			result = append(result, s)
		}
		offset += len(page.Items)
		if offset == page.Total {
			return result, nil
		}
		if len(page.Items) == 0 {
			return nil, errors.New("incomplete Tofa server list")
		}
	}
	return nil, errors.New("invalid Tofa server list")
}
func (c *CloudClient) ServerSession(ctx context.Context, token, serverID string) (CloudToken, error) {
	if !cloudSecretValid(token) || !uuid.MatchString(serverID) {
		return CloudToken{}, errors.New("invalid Tofa server session request")
	}
	status, data, err := c.request(ctx, http.MethodPost, "/servers/"+serverID+"/server-session", "", token, nil)
	if err != nil {
		return CloudToken{}, err
	}
	var result CloudToken
	if status != http.StatusOK || json.Unmarshal(data, &result) != nil || !validCloudToken(result) {
		return CloudToken{}, errors.New("invalid Tofa server session response")
	}
	return result, nil
}
