package opa

import (
	"context"
	"errors"
	"testing"

	"github.com/plantx/kit/kit-go/auth"
	"github.com/plantx/kit/kit-go/authz"
)

// When the JWT carries no permissions but a resolver is configured, the
// resolver's permissions must be used (MaxKey path). Local RBAC fallback
// (OPA URL empty) then admits order:read.
func TestAuthorize_BackfillsPermissionsViaResolver(t *testing.T) {
	resolver := func(context.Context, auth.UserInfo) ([]string, error) {
		return []string{"order:read"}, nil
	}
	a := New(Options{PermissionResolver: resolver})
	dec, err := a.Authorize(context.Background(), authz.Request{
		User:   auth.UserInfo{ID: "u1"}, // Permissions intentionally empty
		Action: authz.Action{Resource: "order", Operation: "read"},
	})
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if !dec.Allowed {
		t.Fatalf("expected allow after resolver backfill, got %+v", dec)
	}
}

// Resolver errors must fail closed as a deny decision (403), never escalate to
// a request error that would surface as a 500.
func TestAuthorize_ResolverErrorFailsClosed(t *testing.T) {
	resolver := func(context.Context, auth.UserInfo) ([]string, error) {
		return nil, errors.New("iam unreachable")
	}
	a := New(Options{PermissionResolver: resolver})
	dec, err := a.Authorize(context.Background(), authz.Request{
		User:   auth.UserInfo{ID: "u1"},
		Action: authz.Action{Resource: "order", Operation: "read"},
	})
	if err != nil {
		t.Fatalf("expected deny decision not error, got %v", err)
	}
	if dec.Allowed {
		t.Fatal("expected deny on resolver error, got allow")
	}
}

// Without a resolver, empty permissions stay empty and RBAC denies (ABAC
// override path is skipped because IAMURL is empty).
func TestAuthorize_NoResolverNoPermissionsDenies(t *testing.T) {
	a := New(Options{})
	dec, err := a.Authorize(context.Background(), authz.Request{
		User:   auth.UserInfo{ID: "u1"},
		Action: authz.Action{Resource: "order", Operation: "read"},
	})
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if dec.Allowed {
		t.Fatal("expected deny when no permissions and no resolver")
	}
}
