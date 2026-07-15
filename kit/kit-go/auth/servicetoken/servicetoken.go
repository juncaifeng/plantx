// Package servicetoken recognizes a static shared service token and grants it a
// privileged identity, falling through to a primary authenticator for all other
// tokens.
//
// It exists to break the introspection/permission-resolver loop in the MaxKey
// integration: MaxKey's introspection returns only `sub` (no permissions), so
// iamresolver must query iam for the user's effective permissions; but that
// query is itself an authenticated request. With ServiceTokenAuthenticator
// wrapping the real authenticator, iamresolver calls iam carrying
// IAM_SERVICE_TOKEN, iam recognizes it as an internal service call and grants
// administrative rights, and ListUsers/ListRoles/ListPermissions succeed.
package servicetoken

import (
	"context"
	"fmt"

	"github.com/plantx/kit/kit-go/auth"
)

// ServiceTokenAuthenticator recognizes a configured service token and delegates
// everything else to primary.
type ServiceTokenAuthenticator struct {
	serviceToken string
	primary      auth.Authenticator
}

// New wraps primary with service-token recognition. When serviceToken is empty
// the wrapper is a pass-through to primary.
func New(serviceToken string, primary auth.Authenticator) *ServiceTokenAuthenticator {
	return &ServiceTokenAuthenticator{serviceToken: serviceToken, primary: primary}
}

// Authenticate returns a privileged service identity for the service token, or
// delegates to the primary authenticator otherwise.
func (a *ServiceTokenAuthenticator) Authenticate(ctx context.Context, credential string) (*auth.UserInfo, error) {
	if a.serviceToken != "" && credential == a.serviceToken {
		return &auth.UserInfo{
			ID:          "service-account",
			Username:    "service-account",
			Roles:       []string{"admin"},
			Permissions: []string{"*:*"},
			Claims:      map[string]string{"service": "true"},
		}, nil
	}
	if a.primary == nil {
		return nil, fmt.Errorf("no primary authenticator configured")
	}
	return a.primary.Authenticate(ctx, credential)
}
