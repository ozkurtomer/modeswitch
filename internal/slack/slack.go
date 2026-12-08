// Package slack sets and restores the user's Slack status through the Web API.
package slack

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is Slack's Web API endpoint.
const DefaultBaseURL = "https://slack.com/api/"

// Status is a Slack profile status.
type Status struct {
	Text       string `json:"status_text"`
	Emoji      string `json:"status_emoji"`
	Expiration int64  `json:"status_expiration"`
}

// Client talks to Slack with a user token (xoxp-…).
type Client struct {
	Token   string
	BaseURL string
	HTTP    *http.Client
}

// New returns a client with sensible defaults.
func New(token string) *Client {
	return &Client{Token: token, BaseURL: DefaultBaseURL, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// ErrNoToken is returned when no token is configured.
var ErrNoToken = errors.New("no Slack token")

type apiResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	Profile Status `json:"profile"`
}

func (c *Client) call(ctx context.Context, method string, form url.Values) (*apiResponse, error) {
	if c.Token == "" {
		return nil, ErrNoToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("slack %s: %s", method, resp.Status)
	}
	if !out.OK {
		return nil, fmt.Errorf("slack %s: %s", method, out.Error)
	}
	return &out, nil
}

// Get returns the current status.
func (c *Client) Get(ctx context.Context) (Status, error) {
	r, err := c.call(ctx, "users.profile.get", url.Values{})
	if err != nil {
		return Status{}, err
	}
	return r.Profile, nil
}

// Set replaces the current status.
func (c *Client) Set(ctx context.Context, s Status) error {
	profile, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = c.call(ctx, "users.profile.set", url.Values{"profile": {string(profile)}})
	return err
}
