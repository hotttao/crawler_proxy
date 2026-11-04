package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

var ErrIdentityRequired = errors.New("identity required")
var ErrIdentityUnavailable = errors.New("identity unavailable")

// Identity uses media_agent's public verified user endpoint, not its database.
type Identity struct {
	BaseURL string
	HTTP    *http.Client
}

func NewIdentity(baseURL, dialAddress string) *Identity {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if dialAddress != "" {
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, dialAddress)
		}
	}
	transport.Proxy = nil // Keep user credentials on the configured direct auth path.
	return &Identity{BaseURL: strings.TrimRight(baseURL, "/"), HTTP: &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (a *Identity) Authenticate(ctx context.Context, authorization, cookie string) (string, error) {
	if authorization == "" && cookie == "" {
		return "", ErrIdentityRequired
	}
	req, err := http.NewRequestWithContext(ctx, "GET", a.BaseURL+"/api/auth/me", nil)
	if err != nil {
		return "", ErrIdentityUnavailable
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	} else {
		req.Header.Set("Cookie", cookie)
	}
	response, err := a.HTTP.Do(req)
	if err != nil {
		return "", ErrIdentityUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode == 401 || response.StatusCode == 403 {
		return "", ErrIdentityRequired
	}
	if response.StatusCode != 200 {
		return "", ErrIdentityUnavailable
	}
	var user struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&user); err != nil || user.ID == "" {
		return "", ErrIdentityUnavailable
	}
	return user.ID, nil
}
