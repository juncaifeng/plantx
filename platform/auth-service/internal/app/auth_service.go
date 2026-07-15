// Package app implements the auth-service use cases.
package app

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/plantx/kit/kit-go/auth"
	"github.com/plantx/platform/auth-service/internal/infra/idp"
	"github.com/plantx/platform/auth-service/internal/infra/jwt"
	iamapi "github.com/plantx/platform/iam-service/api"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// AuthService implements registration, login and password change.
type AuthService struct {
	idp           idp.Client
	authenticator auth.Authenticator
	// introspection verifies the IdP opaque token at login so its subject can be
	// re-issued as a plantx-internal JWT. Nil in mock-auth (JWT) mode.
	introspection auth.Authenticator
	resolver      func(context.Context, auth.UserInfo) ([]string, error)
	signer        *jwt.Signer
	iam           iamapi.IAMServiceClient
	iamConn       *grpc.ClientConn
	registered    map[string]struct{}
	mu            sync.Mutex
}

// NewAuthService creates an AuthService connected to IAM at iamAddr.
// introspection + resolver + signer are optional; when all three are set,
// Login converts the IdP opaque token into a plantx-internal JWT.
func NewAuthService(idpClient idp.Client, authenticator auth.Authenticator, introspection auth.Authenticator, resolver func(context.Context, auth.UserInfo) ([]string, error), signer *jwt.Signer, iamAddr string) (*AuthService, error) {
	conn, err := grpc.NewClient(iamAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial iam-service %s: %w", iamAddr, err)
	}
	return &AuthService{
		idp:           idpClient,
		authenticator: authenticator,
		introspection: introspection,
		resolver:      resolver,
		signer:        signer,
		iam:           iamapi.NewIAMServiceClient(conn),
		iamConn:       conn,
		registered:    make(map[string]struct{}),
	}, nil
}

// Close closes the IAM connection.
func (s *AuthService) Close() error {
	if s.iamConn != nil {
		return s.iamConn.Close()
	}
	return nil
}

// Register creates a new user via the identity provider and syncs the profile to IAM.
func (s *AuthService) Register(ctx context.Context, username, password, tenantID, email, displayName string) (*iamapi.User, *idp.TokenResponse, error) {
	if username == "" || password == "" {
		return nil, nil, status.Errorf(codes.InvalidArgument, "username and password are required")
	}
	if len(password) < 6 {
		return nil, nil, status.Errorf(codes.InvalidArgument, "password must be at least 6 characters")
	}

	s.mu.Lock()
	if _, exists := s.registered[username]; exists {
		s.mu.Unlock()
		return nil, nil, status.Errorf(codes.AlreadyExists, "user %q already exists", username)
	}
	s.mu.Unlock()

	if err := s.idp.CreateUser(ctx, username, password, email, displayName, tenantID); err != nil {
		return nil, nil, status.Errorf(codes.Internal, "failed to create user at identity provider: %v", err)
	}

	token, err := s.idp.ExchangeCredentials(ctx, username, password)
	if err != nil {
		return nil, nil, status.Errorf(codes.Internal, "failed to obtain token: %v", err)
	}

	iamUser, err := s.syncUserToIAM(ctx, token.AccessToken)
	if err != nil {
		return nil, nil, status.Errorf(codes.Internal, "failed to sync user to IAM: %v", err)
	}

	// Enrich the IAM response with registration input when the IdP token does not carry it.
	if tenantID != "" {
		iamUser.TenantId = tenantID
	}
	if email != "" {
		iamUser.Email = email
	}
	if displayName != "" {
		iamUser.DisplayName = displayName
	}
	if iamUser.Status == "" {
		iamUser.Status = "ACTIVE"
	}
	if iamUser.Provider == "" {
		iamUser.Provider = s.idp.Provider()
	}

	s.mu.Lock()
	s.registered[username] = struct{}{}
	s.mu.Unlock()

	return iamUser, token, nil
}

// Login authenticates the user and syncs the profile to IAM.
func (s *AuthService) Login(ctx context.Context, username, password string) (*idp.TokenResponse, error) {
	if username == "" || password == "" {
		return nil, status.Errorf(codes.InvalidArgument, "username and password are required")
	}

	token, err := s.idp.ExchangeCredentials(ctx, username, password)
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "invalid credentials: %v", err)
	}

	if _, err := s.syncUserToIAM(ctx, token.AccessToken); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to sync user to IAM: %v", err)
	}

	// Convert the IdP opaque token into a plantx-internal JWT so portal and
	// services can read identity/permissions from JWT claims. No-op when
	// introspection+signer are not configured (mock-auth JWT path returns the
	// IdP token directly).
	if s.signer != nil && s.introspection != nil {
		if user, err := s.introspection.Authenticate(ctx, token.AccessToken); err == nil {
			var perms []string
			if s.resolver != nil {
				perms, _ = s.resolver(ctx, *user)
			}
			// Promote to admin role when the user holds the wildcard permission,
			// so portal's isAdmin check (roles.includes('admin')) shows all menus.
			if containsString(perms, "*:*") && !containsString(user.Roles, "admin") {
				user.Roles = append(user.Roles, "admin")
			}
			if jwtStr, err := s.signer.Sign(*user, perms, token.ExpiresIn); err == nil {
				return &idp.TokenResponse{AccessToken: jwtStr, TokenType: "Bearer", ExpiresIn: token.ExpiresIn}, nil
			}
		}
	}

	return token, nil
}

// ChangePassword validates the request and updates the password at the identity provider.
func (s *AuthService) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	if oldPassword == "" || newPassword == "" {
		return status.Errorf(codes.InvalidArgument, "old_password and new_password are required")
	}
	if len(newPassword) < 6 {
		return status.Errorf(codes.InvalidArgument, "new_password must be at least 6 characters")
	}
	user, err := s.requireUser(ctx)
	if err != nil {
		return err
	}
	if err := s.idp.ChangePassword(ctx, user.Username, oldPassword, newPassword); err != nil {
		return status.Errorf(codes.Internal, "failed to change password: %v", err)
	}
	return nil
}

// requireUser extracts and validates the bearer token from the incoming gRPC context.
func (s *AuthService) requireUser(ctx context.Context) (*auth.UserInfo, error) {
	if s.authenticator == nil {
		return nil, status.Error(codes.Unauthenticated, "authentication is not configured")
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing authorization metadata")
	}
	token := ""
	for _, k := range []string{"authorization", "Authorization"} {
		if vals := md.Get(k); len(vals) > 0 {
			token = strings.TrimSpace(vals[0])
			break
		}
	}
	if strings.HasPrefix(strings.ToLower(token), "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	if token == "" {
		return nil, status.Error(codes.Unauthenticated, "missing bearer token")
	}
	return s.authenticator.Authenticate(ctx, token)
}

// syncUserToIAM forwards the bearer token to IAM SyncUserFromJWT.
func (s *AuthService) syncUserToIAM(ctx context.Context, accessToken string) (*iamapi.User, error) {
	md := metadata.New(map[string]string{"authorization": "Bearer " + accessToken})
	ctx = metadata.NewOutgoingContext(ctx, md)
	resp, err := s.iam.SyncUserFromJWT(ctx, &iamapi.SyncUserFromJWTRequest{Provider: s.idp.Provider()})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

func containsString(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
