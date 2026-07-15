package grpc

import (
	"context"
	"testing"

	"github.com/plantx/kit/kit-go/auth"
	kitctx "github.com/plantx/kit/kit-go/context"
	"github.com/plantx/platform/iam-service/api"
	"github.com/plantx/platform/iam-service/internal/app"
	"github.com/plantx/platform/iam-service/internal/infra/repo"
)

// JWT roles often carry role names (mock-auth, MaxKey). SyncUserFromJWT must
// translate them to iam role IDs so the user record matches the CreateUser
// path, and derive provider from the JWT `iss` claim instead of hardcoding it.
func TestSyncUserFromJWT_MapsRoleNamesToIDsAndProviderFromIssuer(t *testing.T) {
	r := repo.NewInMemoryRepo()
	seeded, err := r.CreateRole(context.Background(), "admin", "admin role", nil)
	if err != nil {
		t.Fatalf("seed role: %v", err)
	}
	// Also seed a role whose name equals the JWT role; plus an unrelated role.
	if _, err := r.CreateRole(context.Background(), "user", "user role", nil); err != nil {
		t.Fatalf("seed user role: %v", err)
	}

	h := NewHandler(app.NewIAMService(r))

	ctx := kitctx.WithUser(context.Background(), &auth.UserInfo{
		ID:       "ext-alice",
		Username: "alice",
		Roles:    []string{"admin"}, // name, not id
		Claims:   map[string]string{"iss": "http://maxkey/sign"},
	})

	resp, err := h.SyncUserFromJWT(ctx, &api.SyncUserFromJWTRequest{})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if resp.Provider != "http://maxkey/sign" {
		t.Fatalf("provider=%q want http://maxkey/sign (from iss)", resp.Provider)
	}
	if len(resp.RoleIds) != 1 || resp.RoleIds[0] != seeded.ID {
		t.Fatalf("roleIds=%v want [%s] (mapped name→id)", resp.RoleIds, seeded.ID)
	}
}

// An explicit provider request overrides the JWT issuer.
func TestSyncUserFromJWT_ExplicitProviderOverridesIssuer(t *testing.T) {
	r := repo.NewInMemoryRepo()
	h := NewHandler(app.NewIAMService(r))
	ctx := kitctx.WithUser(context.Background(), &auth.UserInfo{
		ID: "ext1", Username: "bob", Claims: map[string]string{"iss": "http://idp"},
	})
	resp, err := h.SyncUserFromJWT(ctx, &api.SyncUserFromJWTRequest{Provider: "mock-auth"})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if resp.Provider != "mock-auth" {
		t.Fatalf("provider=%q want mock-auth", resp.Provider)
	}
}

// A role value that is already an ID must pass through unchanged.
func TestSyncUserFromJWT_PreservesExistingRoleIDs(t *testing.T) {
	r := repo.NewInMemoryRepo()
	seeded, _ := r.CreateRole(context.Background(), "admin", "admin role", nil)
	h := NewHandler(app.NewIAMService(r))
	ctx := kitctx.WithUser(context.Background(), &auth.UserInfo{
		ID: "ext1", Username: "carol", Roles: []string{seeded.ID}, // already an ID
	})
	resp, err := h.SyncUserFromJWT(ctx, &api.SyncUserFromJWTRequest{})
	if err != nil {
		t.Fatalf("sync: %v", err)
	}
	if len(resp.RoleIds) != 1 || resp.RoleIds[0] != seeded.ID {
		t.Fatalf("roleIds=%v want [%s]", resp.RoleIds, seeded.ID)
	}
}
