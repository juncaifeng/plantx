// Package grpc implements the AuthService gRPC handlers.
package grpc

import (
	"context"

	"github.com/plantx/platform/auth-service/api"
	"github.com/plantx/platform/auth-service/internal/app"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler implements the AuthService gRPC server.
type Handler struct {
	api.UnimplementedAuthServiceServer
	app *app.AuthService
}

// NewHandler creates a new Handler.
func NewHandler(app *app.AuthService) *Handler {
	return &Handler{app: app}
}

// Register handles user registration.
func (h *Handler) Register(ctx context.Context, req *api.RegisterRequest) (*api.RegisterResponse, error) {
	iamUser, token, err := h.app.Register(ctx, req.GetUsername(), req.GetPassword(), req.GetTenantId(), req.GetEmail(), req.GetDisplayName())
	if err != nil {
		return nil, err
	}
	return &api.RegisterResponse{
		User: &api.User{
			Id:          iamUser.GetId(),
			Username:    iamUser.GetUsername(),
			TenantId:    iamUser.GetTenantId(),
			RoleIds:     iamUser.GetRoleIds(),
			Email:       iamUser.GetEmail(),
			DisplayName: iamUser.GetDisplayName(),
			Status:      iamUser.GetStatus(),
			ExternalId:  iamUser.GetExternalId(),
			Provider:    iamUser.GetProvider(),
		},
		AccessToken: token.AccessToken,
		ExpiresIn:   token.ExpiresIn,
	}, nil
}

// Login handles user login.
func (h *Handler) Login(ctx context.Context, req *api.LoginRequest) (*api.LoginResponse, error) {
	token, err := h.app.Login(ctx, req.GetUsername(), req.GetPassword())
	if err != nil {
		return nil, err
	}
	return &api.LoginResponse{
		AccessToken: token.AccessToken,
		ExpiresIn:   token.ExpiresIn,
	}, nil
}

// ChangePassword handles password changes.
func (h *Handler) ChangePassword(ctx context.Context, req *api.ChangePasswordRequest) (*emptypb.Empty, error) {
	if err := h.app.ChangePassword(ctx, req.GetOldPassword(), req.GetNewPassword()); err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}
