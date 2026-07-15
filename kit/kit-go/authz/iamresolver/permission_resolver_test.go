package iamresolver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"

	"github.com/plantx/kit/kit-go/auth"
)

func TestResolve_AggregatesEffectivePermissions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer svc-token" {
			t.Errorf("Authorization=%q want Bearer svc-token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings_HasSuffix(r.URL.Path, "/users"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"users": []map[string]any{
					{"id": "u1", "username": "alice", "roleIds": []string{"r1"}},
					{"id": "u2", "username": "bob", "roleIds": []string{"r2"}},
				},
			})
		case strings_HasSuffix(r.URL.Path, "/roles"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"roles": []map[string]any{
					{"id": "r1", "name": "admin", "permissions": []string{"p1", "p2"}},
					{"id": "r2", "name": "user", "permissions": []string{"p2"}},
				},
			})
		case strings_HasSuffix(r.URL.Path, "/permissions"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"permissions": []map[string]any{
					{"id": "p1", "name": "order:read"},
					{"id": "p2", "name": "order:list"},
				},
			})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	r := New(Options{IAMURL: srv.URL, ServiceToken: "svc-token"})
	perms, err := r.Resolve(context.Background(), auth.UserInfo{Username: "alice"})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	sort.Strings(perms)
	want := []string{"order:list", "order:read"}
	if !reflect.DeepEqual(perms, want) {
		t.Fatalf("got %v want %v", perms, want)
	}
}

func TestResolve_UserNotFoundReturnsNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"users": []map[string]any{
			{"id": "u1", "username": "alice", "roleIds": []string{"r1"}},
		}})
	}))
	defer srv.Close()

	r := New(Options{IAMURL: srv.URL})
	perms, err := r.Resolve(context.Background(), auth.UserInfo{Username: "ghost"})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if perms != nil {
		t.Fatalf("expected nil perms for unknown user, got %v", perms)
	}
}

func TestResolve_EmptyIdentitReturnsNil(t *testing.T) {
	r := New(Options{IAMURL: "http://x"})
	perms, err := r.Resolve(context.Background(), auth.UserInfo{})
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if perms != nil {
		t.Fatalf("expected nil, got %v", perms)
	}
}

// strings_HasSuffix avoids importing strings just for one call while keeping
// the test self-contained.
func strings_HasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}
