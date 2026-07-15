package maxkey

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/plantx/kit/kit-go/auth"
)

func TestIntrospection_ActiveToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); !strings.HasPrefix(got, "Basic ") {
			t.Errorf("expected Basic auth, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"active":true,"sub":"admin","username":"admin"}`))
	}))
	defer srv.Close()

	a := NewIntrospection(IntrospectionOptions{IntrospectionURL: srv.URL, ClientID: "c", ClientSecret: "s"})
	u, err := a.Authenticate(context.Background(), "Bearer opaque-token-xyz")
	if err != nil {
		t.Fatalf("expected ok, got %v", err)
	}
	if u.ID != "admin" || u.Username != "admin" {
		t.Fatalf("userinfo=%+v want admin/admin", u)
	}
}

func TestIntrospection_InactiveTokenRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"active":false}`))
	}))
	defer srv.Close()

	a := NewIntrospection(IntrospectionOptions{IntrospectionURL: srv.URL})
	if _, err := a.Authenticate(context.Background(), "opaque"); err == nil {
		t.Fatal("expected error for inactive token")
	}
}

func TestIntrospection_MissingURL(t *testing.T) {
	a := NewIntrospection(IntrospectionOptions{})
	if _, err := a.Authenticate(context.Background(), "opaque"); err == nil {
		t.Fatal("expected error when IntrospectionURL empty")
	}
}

var _ auth.Authenticator = (*IntrospectionAuthenticator)(nil)
