package main

import (
	"context"
	"log"
	"os"
	"strings"

	"github.com/plantx/kit/kit-go/auth"
	authmaxkey "github.com/plantx/kit/kit-go/auth/maxkey"
	"github.com/plantx/kit/kit-go/authz"
	authzopa "github.com/plantx/kit/kit-go/authz/opa"
	"github.com/plantx/kit/kit-go/config/env"
	"github.com/plantx/kit/kit-go/gateway"
	kitlog "github.com/plantx/kit/kit-go/log"
	zaplog "github.com/plantx/kit/kit-go/log/zap"
	"github.com/plantx/kit/kit-go/server"
	"github.com/plantx/platform/auth-service/api"
	"github.com/plantx/platform/auth-service/internal/app"
	"github.com/plantx/platform/auth-service/internal/infra/idp"
	grpcsrv "github.com/plantx/platform/auth-service/internal/interfaces/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	stdLogger := log.New(os.Stderr, "auth-service: ", log.LstdFlags)

	logger, err := zaplog.New()
	if err != nil {
		stdLogger.Printf("failed to create logger: %v", err)
		os.Exit(1)
	}

	cfg := env.New("AUTH")
	grpcPort := cfg.GetInt("grpc_port")
	if grpcPort == 0 {
		grpcPort = 8080
	}
	httpPort := cfg.GetInt("http_port")
	if httpPort == 0 {
		httpPort = 8081
	}

	var authenticator auth.Authenticator
	maxkeyOpts := authmaxkey.EnvOptions("MAXKEY")
	if maxkeyOpts.Issuer != "" || maxkeyOpts.JWKSURL != "" || maxkeyOpts.PublicKeyPEM != "" {
		authenticator = authmaxkey.New(maxkeyOpts)
		logger.Info("maxkey authentication enabled")
	} else {
		logger.Warn("authentication disabled: configure MAXKEY_ISSUER, MAXKEY_JWKS_URL or MAXKEY_PUBLIC_KEY_PEM")
	}

	var authorizer authz.Authorizer
	opaCfg := env.New("OPA")
	authorizer = authzopa.New(authzopa.Options{
		URL:          opaCfg.GetString("url"),
		DecisionPath: opaCfg.GetString("decision_path"),
		IAMURL:       cfg.GetString("iam_url"),
	})

	// Select identity provider client. Default to mock-auth for local dev.
	idpProvider := strings.ToLower(cfg.GetString("idp_provider"))
	mockAuthURL := cfg.GetString("mock_auth_url")
	if mockAuthURL == "" {
		mockAuthURL = os.Getenv("MOCK_AUTH_URL")
	}
	if mockAuthURL == "" {
		mockAuthURL = "http://mock-auth:8080"
	}

	var idpClient idp.Client
	switch idpProvider {
	case "maxkey":
		idpClient = idp.NewMaxKeyClient(idp.MaxKeyConfig{
			BaseURL:       firstNonEmpty(cfg.GetString("maxkey_url"), os.Getenv("MAXKEY_URL")),
			ClientID:      firstNonEmpty(cfg.GetString("maxkey_client_id"), os.Getenv("MAXKEY_CLIENT_ID")),
			ClientSecret:  firstNonEmpty(cfg.GetString("maxkey_client_secret"), os.Getenv("MAXKEY_CLIENT_SECRET")),
			AdminUsername: firstNonEmpty(cfg.GetString("maxkey_admin_username"), os.Getenv("MAXKEY_ADMIN_USERNAME")),
			AdminPassword: firstNonEmpty(cfg.GetString("maxkey_admin_password"), os.Getenv("MAXKEY_ADMIN_PASSWORD")),
		})
	default:
		idpClient = idp.NewMockClient(mockAuthURL)
	}

	iamAddr := cfg.GetString("iam_service_grpc_addr")
	if iamAddr == "" {
		iamAddr = os.Getenv("IAM_SERVICE_GRPC_ADDR")
	}
	if iamAddr == "" {
		iamAddr = "iam-service:8080"
	}

	authApp, err := app.NewAuthService(idpClient, authenticator, iamAddr)
	if err != nil {
		logger.Error("failed to create auth service", kitlog.F("error", err))
		os.Exit(1)
	}
	defer func() {
		if err := authApp.Close(); err != nil {
			logger.Error("failed to close iam connection", kitlog.F("error", err))
		}
	}()

	srv := server.New(server.Options{
		ServiceName:   "auth-service",
		GRPCPort:      grpcPort,
		HTTPPort:      httpPort,
		Authenticator: authenticator,
		Authorizer:    authorizer,
		Logger:        logger,
		Config:        cfg,
		AuthExcludedMethods: []string{
			"/plantx.auth.v1.AuthService/Register",
			"/plantx.auth.v1.AuthService/Login",
			"/plantx.auth.v1.AuthService/ChangePassword",
		},
		GatewayRegistrar: gateway.AutoRegister("auth-service"),
		Tracing: server.TracingOptions{
			Enabled:     cfg.GetBool("tracing_enabled"),
			ServiceName: "auth-service",
		},
	})

	handler := grpcsrv.NewHandler(authApp)
	api.RegisterAuthServiceServer(srv.GRPC(), handler)
	reflection.Register(srv.GRPC())

	if err := srv.RegisterGateway(context.Background(), api.RegisterAuthServiceHandler); err != nil {
		logger.Error("failed to register gateway", kitlog.F("error", err))
		os.Exit(1)
	}
	logger.Info("auth gateway registered")

	logger.Info("auth service starting",
		kitlog.F("grpc_port", grpcPort),
		kitlog.F("http_port", httpPort),
		kitlog.F("idp_provider", idpClient.Provider()),
		kitlog.F("iam_addr", iamAddr),
	)
	if err := srv.Run(context.Background()); err != nil {
		logger.Error("server failed", kitlog.F("error", err))
		os.Exit(1)
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
