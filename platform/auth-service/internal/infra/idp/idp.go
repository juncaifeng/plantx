// Package idp abstracts the identity provider used by auth-service.
package idp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TokenResponse is the token returned by an identity provider.
type TokenResponse struct {
	AccessToken string
	TokenType   string
	ExpiresIn   int64
}

// Client exchanges username/password credentials for an access token and can
// optionally manage accounts lifecycle for the configured identity provider.
type Client interface {
	// ExchangeCredentials validates the credentials and returns a token.
	ExchangeCredentials(ctx context.Context, username, password string) (*TokenResponse, error)
	// CreateUser creates a new account at the identity provider.
	CreateUser(ctx context.Context, username, password, email, displayName, tenantID string) error
	// ChangePassword changes an existing user's password.
	ChangePassword(ctx context.Context, username, oldPassword, newPassword string) error
	// Provider identifies the identity provider (e.g. "mock-auth", "maxkey").
	Provider() string
}

// MockClient talks to the local mock-auth server.
type MockClient struct {
	BaseURL string
	client  *http.Client
}

// NewMockClient creates a mock-auth client. BaseURL defaults to http://mock-auth:8080.
func NewMockClient(baseURL string) *MockClient {
	if baseURL == "" {
		baseURL = "http://mock-auth:8080"
	}
	return &MockClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

// Provider returns the provider name used when syncing users to IAM.
func (c *MockClient) Provider() string { return "mock-auth" }

// ExchangeCredentials calls mock-auth /oauth/token.
func (c *MockClient) ExchangeCredentials(ctx context.Context, username, password string) (*TokenResponse, error) {
	if username == "" || password == "" {
		return nil, fmt.Errorf("username and password are required")
	}

	form := url.Values{}
	form.Set("grant_type", "password")
	form.Set("username", username)
	form.Set("password", password)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mock-auth request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mock-auth returned %d", resp.StatusCode)
	}

	var raw struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode mock-auth response: %w", err)
	}
	if raw.AccessToken == "" {
		return nil, fmt.Errorf("mock-auth response missing access_token")
	}
	return &TokenResponse{
		AccessToken: raw.AccessToken,
		TokenType:   raw.TokenType,
		ExpiresIn:   raw.ExpiresIn,
	}, nil
}

// CreateUser is a no-op for the mock identity provider; mock-auth accepts any credentials.
func (c *MockClient) CreateUser(ctx context.Context, username, password, email, displayName, tenantID string) error {
	return nil
}

// ChangePassword is a no-op for the mock identity provider.
func (c *MockClient) ChangePassword(ctx context.Context, username, oldPassword, newPassword string) error {
	return nil
}

// MaxKeyConfig holds the configuration for the MaxKey identity provider.
type MaxKeyConfig struct {
	BaseURL       string
	ClientID      string
	ClientSecret  string
	AdminUsername string
	AdminPassword string
	// TokenPath overrides the OAuth token endpoint. Defaults to MaxKey's
	// "/sign/authz/oauth/v20/token"; other MaxKey versions/deployments differ.
	TokenPath string
	// ScimUsersPath overrides the SCIM users endpoint used for account
	// lifecycle. Defaults to "/api/idm/Users".
	ScimUsersPath string
	HTTPTimeout   time.Duration
}

// MaxKeyClient talks to a real MaxKey server using OAuth 2.0 password grant for
// authentication and SCIM /api/idm/Users for account lifecycle management.
type MaxKeyClient struct {
	cfg    MaxKeyConfig
	client *http.Client
}

// NewMaxKeyClient creates a MaxKey client from configuration.
func NewMaxKeyClient(cfg MaxKeyConfig) *MaxKeyClient {
	if cfg.HTTPTimeout == 0 {
		cfg.HTTPTimeout = 10 * time.Second
	}
	if cfg.TokenPath == "" {
		cfg.TokenPath = "/sign/authz/oauth/v20/token"
	}
	if cfg.ScimUsersPath == "" {
		cfg.ScimUsersPath = "/api/idm/Users"
	}
	return &MaxKeyClient{
		cfg:    cfg,
		client: &http.Client{Timeout: cfg.HTTPTimeout},
	}
}

// Provider returns the provider name used when syncing users to IAM.
func (c *MaxKeyClient) Provider() string { return "maxkey" }

// ExchangeCredentials calls MaxKey OAuth 2.0 password grant token endpoint.
func (c *MaxKeyClient) ExchangeCredentials(ctx context.Context, username, password string) (*TokenResponse, error) {
	if username == "" || password == "" {
		return nil, fmt.Errorf("username and password are required")
	}

	form := url.Values{}
	form.Set("grant_type", "password")
	form.Set("username", username)
	form.Set("password", password)
	form.Set("client_id", c.cfg.ClientID)
	form.Set("client_secret", c.cfg.ClientSecret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("maxkey token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read maxkey token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("maxkey token returned %d: %s", resp.StatusCode, string(body))
	}

	var raw struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode maxkey token response: %w", err)
	}
	if raw.AccessToken == "" {
		return nil, fmt.Errorf("maxkey response missing access_token")
	}
	return &TokenResponse{
		AccessToken: raw.AccessToken,
		TokenType:   raw.TokenType,
		ExpiresIn:   raw.ExpiresIn,
	}, nil
}

// CreateUser creates a user in MaxKey via the SCIM Users endpoint.
func (c *MaxKeyClient) CreateUser(ctx context.Context, username, password, email, displayName, tenantID string) error {
	if username == "" || password == "" {
		return fmt.Errorf("username and password are required")
	}

	token, err := c.adminToken(ctx)
	if err != nil {
		return fmt.Errorf("obtain admin token: %w", err)
	}

	emails := []map[string]any{}
	if email != "" {
		emails = append(emails, map[string]any{"value": email, "primary": true})
	}

	payload := map[string]any{
		"schemas":     []string{"urn:ietf:params:scim:schemas:core:2.0:User"},
		"userName":    username,
		"password":    password,
		"displayName": displayName,
		"emails":      emails,
		"active":      true,
		"externalId":  username,
		"name": map[string]any{
			"givenName":  username,
			"familyName": "",
		},
	}
	if tenantID != "" {
		payload["tenantId"] = tenantID
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal scim user: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.scimUsersURL(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build scim create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("scim create request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("maxkey create user returned %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// ChangePassword validates the old password then updates the user's password via SCIM.
func (c *MaxKeyClient) ChangePassword(ctx context.Context, username, oldPassword, newPassword string) error {
	if username == "" || oldPassword == "" || newPassword == "" {
		return fmt.Errorf("username, old_password and new_password are required")
	}
	if _, err := c.ExchangeCredentials(ctx, username, oldPassword); err != nil {
		return fmt.Errorf("old password verification failed: %w", err)
	}

	userID, err := c.findUserIDByUsername(ctx, username)
	if err != nil {
		return fmt.Errorf("find user: %w", err)
	}

	token, err := c.adminToken(ctx)
	if err != nil {
		return fmt.Errorf("obtain admin token: %w", err)
	}

	payload := map[string]any{
		"password": newPassword,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal password update: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.scimUserURL(userID), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build password update request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("password update request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("maxkey change password returned %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

func (c *MaxKeyClient) tokenURL() string {
	return strings.TrimRight(c.cfg.BaseURL, "/") + c.cfg.TokenPath
}

func (c *MaxKeyClient) scimUsersURL() string {
	return strings.TrimRight(c.cfg.BaseURL, "/") + c.cfg.ScimUsersPath
}

func (c *MaxKeyClient) scimUserURL(id string) string {
	return strings.TrimRight(c.cfg.BaseURL, "/") + c.cfg.ScimUsersPath + "/" + id
}

func (c *MaxKeyClient) adminToken(ctx context.Context) (string, error) {
	if c.cfg.AdminUsername == "" || c.cfg.AdminPassword == "" {
		return "", fmt.Errorf("maxkey admin credentials not configured")
	}
	token, err := c.ExchangeCredentials(ctx, c.cfg.AdminUsername, c.cfg.AdminPassword)
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

func (c *MaxKeyClient) findUserIDByUsername(ctx context.Context, username string) (string, error) {
	token, err := c.adminToken(ctx)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.scimUsersURL()+"/.search?userName="+url.QueryEscape(username), nil)
	if err != nil {
		return "", fmt.Errorf("build search request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("search request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("maxkey search returned %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Resources []struct {
			ID       string `json:"id"`
			UserName string `json:"userName"`
		} `json:"Resources"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("decode search response: %w", err)
	}
	for _, r := range result.Resources {
		if r.UserName == username {
			return r.ID, nil
		}
	}
	return "", fmt.Errorf("user %q not found in maxkey", username)
}
