// Package maxkey introspection authenticator.
//
// MaxKey's OAuth2 password grant issues OPAQUE access tokens (stored in
// InMemoryTokenStore), not JWTs. plantx services must therefore validate those
// tokens via MaxKey's RFC 7662 introspection endpoint rather than by verifying
// a JWT signature locally. This authenticator does that: it forwards the bearer
// token to MaxKey /introspect, and on active=true maps the response fields to
// auth.UserInfo. Permission/role backfill is handled downstream by iamresolver
// (kit-go/authz/iamresolver) keyed on UserInfo.Username.
package maxkey

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/plantx/kit/kit-go/auth"
)

// IntrospectionOptions configures an introspection-based authenticator.
type IntrospectionOptions struct {
	// IntrospectionURL is the MaxKey token introspection endpoint, e.g.
	// http://maxkey-nginx/sign/authz/oauth/v20/introspect.
	IntrospectionURL string
	// ClientID + ClientSecret authenticate the introspection call (confidential
	// client). When empty the request is sent unauthenticated.
	ClientID     string
	ClientSecret string
	// HTTPClient allows injecting a test client. Defaults to a 5s client.
	HTTPClient *http.Client
}

// IntrospectionAuthenticator validates opaque MaxKey tokens via introspection.
type IntrospectionAuthenticator struct {
	opts   IntrospectionOptions
	client *http.Client
}

// NewIntrospection creates an introspection authenticator.
func NewIntrospection(opts IntrospectionOptions) *IntrospectionAuthenticator {
	c := opts.HTTPClient
	if c == nil {
		c = &http.Client{Timeout: 5 * time.Second}
	}
	return &IntrospectionAuthenticator{opts: opts, client: c}
}

type introspectResponse struct {
	Active    bool   `json:"active"`
	Sub       string `json:"sub"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	GivenName string `json:"given_name"`
	FamilyName string `json:"family_name"`
	OrgID     string `json:"org_id"`
	TenantID  string `json:"tenant_id"`
	// Roles may come as a JSON array of strings or a comma-separated string
	// depending on MaxKey claim mapper configuration.
	Roles json.RawMessage `json:"roles"`
	Scope string          `json:"scope"`
}

// Authenticate introspects the bearer token and returns the caller identity.
func (a *IntrospectionAuthenticator) Authenticate(ctx context.Context, credential string) (*auth.UserInfo, error) {
	if a.opts.IntrospectionURL == "" {
		return nil, fmt.Errorf("maxkey introspection URL not configured")
	}
	token := strings.TrimPrefix(credential, "Bearer ")
	form := url.Values{}
	form.Set("token", token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.opts.IntrospectionURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if a.opts.ClientID != "" {
		req.SetBasicAuth(a.opts.ClientID, a.opts.ClientSecret)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("introspect request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("introspect returned %d", resp.StatusCode)
	}
	var r introspectResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("decode introspect response: %w", err)
	}
	if !r.Active {
		return nil, fmt.Errorf("token not active")
	}
	username := r.Username
	if username == "" {
		username = r.Sub
	}

	tenantID := r.TenantID
	if tenantID == "" {
		tenantID = r.OrgID
	}

	displayName := r.Name
	if displayName == "" {
		displayName = r.GivenName + " " + r.FamilyName
		displayName = strings.TrimSpace(displayName)
	}

	roles := parseRoles(r.Roles)

	return &auth.UserInfo{
		ID:          r.Sub,
		Username:    username,
		Email:       r.Email,
		DisplayName: displayName,
		TenantID:    tenantID,
		Roles:       roles,
	}, nil
}

func parseRoles(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	// Try JSON array first.
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr
	}
	// Try as a comma-separated string.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		parts := strings.Split(s, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return nil
}
