// Package iamresolver backfills a user's effective permissions from the IAM
// service at decision time. Use it for identity providers (e.g. MaxKey) whose
// tokens carry identity/role claims but not the platform permission list.
//
// It reads IAM's existing ListUsers/ListRoles/ListPermissions HTTP endpoints
// and aggregates user -> roles -> permission names, mirroring the logic mock-auth
// used to embed permissions into JWTs. A ServiceToken (typically a privileged
// service account) authorizes the internal calls.
package iamresolver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/plantx/kit/kit-go/auth"
)

// Options configures the resolver.
type Options struct {
	// IAMURL is the IAM HTTP gateway base, e.g. http://iam-service:8081.
	IAMURL string
	// ServiceToken authorizes reading IAM users/roles/permissions. In mock-auth
	// dev it can be an admin token; in MaxKey it should be a dedicated service
	// account token. Callers should leave the resolver nil when this is empty.
	ServiceToken string
	// HTTPClient allows injecting a test client. Defaults to a 5s client.
	HTTPClient *http.Client
}

// Resolver implements authz.PermissionResolver against IAM.
type Resolver struct {
	opts   Options
	client *http.Client
}

// New creates a Resolver. Returns nil when IAMURL is empty so callers can keep
// their zero-value default without an extra nil check.
func New(opts Options) *Resolver {
	if opts.IAMURL == "" {
		return nil
	}
	c := opts.HTTPClient
	if c == nil {
		c = &http.Client{Timeout: 5 * time.Second}
	}
	return &Resolver{opts: opts, client: c}
}

// Resolve returns the effective permission names for the given user, looked up
// by username, id, or external id. A user not present in IAM yields nil (no
// permissions); the caller will then decide based on JWT/RBAC.
func (r *Resolver) Resolve(ctx context.Context, user auth.UserInfo) ([]string, error) {
	if user.Username == "" && user.ID == "" {
		return nil, nil
	}
	base := strings.TrimRight(r.opts.IAMURL, "/")

	target, err := r.findUser(ctx, base, user)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, nil
	}

	roles, err := r.listRoles(ctx, base)
	if err != nil {
		return nil, err
	}
	rolePerms := make(map[string][]string, len(roles)*2)
	for _, role := range roles {
		rolePerms[role.ID] = role.Permissions
		// Also index by name: some user records carry role names rather than
		// IDs (e.g. users provisioned from JWTs before name→ID mapping existed).
		rolePerms[role.Name] = role.Permissions
	}

	perms, err := r.listPermissions(ctx, base)
	if err != nil {
		return nil, err
	}
	permName := make(map[string]string, len(perms))
	for _, p := range perms {
		permName[p.ID] = p.Name
	}

	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, rid := range target.RoleIDs {
		for _, pid := range rolePerms[rid] {
			if _, ok := seen[pid]; ok {
				continue
			}
			seen[pid] = struct{}{}
			if name := permName[pid]; name != "" {
				out = append(out, name)
			}
		}
	}
	return out, nil
}

func (r *Resolver) get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if r.opts.ServiceToken != "" {
		req.Header.Set("Authorization", "Bearer "+r.opts.ServiceToken)
	}
	return r.client.Do(req)
}

type iamUser struct {
	ID         string   `json:"id"`
	Username   string   `json:"username"`
	RoleIDs    []string `json:"roleIds"`
	ExternalID string   `json:"externalId"`
}

type iamRole struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

type iamPermission struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (r *Resolver) findUser(ctx context.Context, base string, user auth.UserInfo) (*iamUser, error) {
	resp, err := r.get(ctx, base+"/api/iam/v1/users")
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list users returned %d", resp.StatusCode)
	}
	var wrap struct {
		Users []iamUser `json:"users"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrap); err != nil {
		return nil, fmt.Errorf("decode users: %w", err)
	}
	for i := range wrap.Users {
		u := &wrap.Users[i]
		if (user.Username != "" && (u.Username == user.Username || u.ExternalID == user.Username)) ||
			(user.ID != "" && (u.ID == user.ID || u.ExternalID == user.ID)) {
			return u, nil
		}
	}
	return nil, nil
}

func (r *Resolver) listRoles(ctx context.Context, base string) ([]iamRole, error) {
	resp, err := r.get(ctx, base+"/api/iam/v1/roles")
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list roles returned %d", resp.StatusCode)
	}
	var wrap struct {
		Roles []iamRole `json:"roles"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrap); err != nil {
		return nil, fmt.Errorf("decode roles: %w", err)
	}
	return wrap.Roles, nil
}

func (r *Resolver) listPermissions(ctx context.Context, base string) ([]iamPermission, error) {
	resp, err := r.get(ctx, base+"/api/iam/v1/permissions")
	if err != nil {
		return nil, fmt.Errorf("list permissions: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list permissions returned %d", resp.StatusCode)
	}
	var wrap struct {
		Permissions []iamPermission `json:"permissions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrap); err != nil {
		return nil, fmt.Errorf("decode permissions: %w", err)
	}
	return wrap.Permissions, nil
}
