// Package authz defines the authorization policy decision abstraction.
package authz

import (
	"context"

	"github.com/plantx/kit/kit-go/auth"
)

// Action identifies a resource operation in a policy decision.
type Action struct {
	Service   string
	Resource  string
	Operation string
}

// Request carries all inputs for an authorization decision.
type Request struct {
	User            auth.UserInfo
	Action          Action
	ResourceContext map[string]any
}

// Decision is the result of an authorization check.
type Decision struct {
	Allowed bool
	Reason  string
}

// Authorizer decides whether a request is allowed.
type Authorizer interface {
	Authorize(ctx context.Context, req Request) (Decision, error)
}

// PermissionResolver fetches effective permissions for a user at decision time
// when the JWT does not embed them (e.g. MaxKey-issued tokens that carry only
// identity/role claims). Returning nil/empty without error means "no extra
// permissions". A non-nil error fails closed (deny).
type PermissionResolver func(ctx context.Context, user auth.UserInfo) ([]string, error)
