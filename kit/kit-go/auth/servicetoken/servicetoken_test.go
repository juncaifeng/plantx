package servicetoken

import (
	"context"
	"errors"
	"testing"

	"github.com/plantx/kit/kit-go/auth"
)

type stubAuth struct {
	called bool
	u      *auth.UserInfo
	err    error
}

func (s *stubAuth) Authenticate(_ context.Context, _ string) (*auth.UserInfo, error) {
	s.called = true
	return s.u, s.err
}

func TestServiceToken_RecognizedAsPrivileged(t *testing.T) {
	stub := &stubAuth{}
	a := New("svc-tok", stub)
	u, err := a.Authenticate(context.Background(), "svc-tok")
	if err != nil {
		t.Fatalf("expected ok, got %v", err)
	}
	if u.ID != "service-account" {
		t.Fatalf("id=%s want service-account", u.ID)
	}
	if len(u.Permissions) == 0 || u.Permissions[0] != "*:*" {
		t.Fatalf("permissions=%v want [*:*]", u.Permissions)
	}
	if stub.called {
		t.Fatal("primary must not be called for the service token")
	}
}

func TestServiceToken_FallsThroughToPrimary(t *testing.T) {
	stub := &stubAuth{u: &auth.UserInfo{ID: "user1", Username: "alice"}}
	a := New("svc-tok", stub)
	u, err := a.Authenticate(context.Background(), "user-token")
	if err != nil {
		t.Fatalf("expected ok, got %v", err)
	}
	if u.ID != "user1" {
		t.Fatalf("id=%s want user1", u.ID)
	}
	if !stub.called {
		t.Fatal("primary should be called for non-service tokens")
	}
}

func TestServiceToken_PrimaryError(t *testing.T) {
	stub := &stubAuth{err: errors.New("introspect failed")}
	a := New("svc-tok", stub)
	if _, err := a.Authenticate(context.Background(), "x"); err == nil {
		t.Fatal("expected error from primary")
	}
}

var _ auth.Authenticator = (*ServiceTokenAuthenticator)(nil)
