package main

import (
	"os"
	"strings"

	"github.com/plantx/kit/kit-go/auth"
	authmaxkey "github.com/plantx/kit/kit-go/auth/maxkey"
	"github.com/plantx/kit/kit-go/authz"
	"github.com/plantx/kit/kit-go/authz/iamresolver"
	authzopa "github.com/plantx/kit/kit-go/authz/opa"
	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/kit/kit-go/config/env"
	kitlog "github.com/plantx/kit/kit-go/log"
	"github.com/plantx/platform/auth-service/api"
	"github.com/plantx/platform/auth-service/internal/app"
	"github.com/plantx/platform/auth-service/internal/infra/idp"
	"github.com/plantx/platform/auth-service/internal/infra/jwt"
	grpcsrv "github.com/plantx/platform/auth-service/internal/interfaces/grpc"
)

func main() {
	var sharedAuthenticator auth.Authenticator

	bootstrap.MustStart("auth-service", bootstrap.Options{
		DisableDB:             true,
		DisableTenantResolver: true,

		ExtraAuthExcluded: []string{
			"/plantx.auth.v1.AuthService/Register",
			"/plantx.auth.v1.AuthService/Login",
		},

		NewAuthenticator: func() (auth.Authenticator, error) {
			var authenticator auth.Authenticator
			maxkeyOpts := authmaxkey.EnvOptions("MAXKEY")
			if maxkeyOpts.Issuer != "" || maxkeyOpts.JWKSURL != "" || maxkeyOpts.PublicKeyPEM != "" {
				authenticator = authmaxkey.New(maxkeyOpts)
			}
			sharedAuthenticator = authenticator
			return authenticator, nil
		},

		NewAuthorizer: func(resolver authz.PermissionResolver) (authz.Authorizer, error) {
			opaCfg := env.New("OPA")
			return authzopa.New(authzopa.Options{
				URL:                opaCfg.GetString("url"),
				DecisionPath:       opaCfg.GetString("decision_path"),
				IAMURL:             env.New("IAM").GetString("url"),
				PermissionResolver: resolver,
			}), nil
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			logger := deps.Logger
			cfg := env.New("AUTH")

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
					TokenPath:     firstNonEmpty(cfg.GetString("maxkey_token_path"), os.Getenv("MAXKEY_TOKEN_PATH")),
					ScimUsersPath: firstNonEmpty(cfg.GetString("maxkey_scim_users_path"), os.Getenv("MAXKEY_SCIM_USERS_PATH")),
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

			var introspection auth.Authenticator
			if u := os.Getenv("MAXKEY_INTROSPECTION_URL"); u != "" {
				introspection = authmaxkey.NewIntrospection(authmaxkey.IntrospectionOptions{
					IntrospectionURL: u,
					ClientID:         os.Getenv("MAXKEY_INTROSPECTION_CLIENT_ID"),
					ClientSecret:     os.Getenv("MAXKEY_INTROSPECTION_CLIENT_SECRET"),
				})
				logger.Info("maxkey introspection enabled for login token conversion")
			}
			var signer *jwt.Signer
			if keyPath := os.Getenv("JWT_SIGNING_KEY_PATH"); keyPath != "" {
				var err error
				signer, err = jwt.NewSignerFromFile(keyPath, os.Getenv("JWT_SIGNING_KID"), os.Getenv("JWT_ISSUER"), os.Getenv("JWT_AUDIENCE"))
				if err != nil {
					logger.Error("failed to init jwt signer", kitlog.F("error", err))
					signer = nil
				} else {
					logger.Info("jwt signer configured", kitlog.F("kid", signer.Kid()))
				}
			}

			var permResolver authz.PermissionResolver
			iamCfg := env.New("IAM")
			if iamURL := iamCfg.GetString("url"); iamURL != "" && os.Getenv("IAM_SERVICE_TOKEN") != "" {
				permResolver = iamresolver.New(iamresolver.Options{
					IAMURL:       iamURL,
					ServiceToken: os.Getenv("IAM_SERVICE_TOKEN"),
				}).Resolve
			}

			authApp, err := app.NewAuthService(idpClient, sharedAuthenticator, introspection, permResolver, signer, iamAddr)
			if err != nil {
				return err
			}

			if signer != nil {
				r.HandleHTTP("/.well-known/jwks.json", signer.JWKSHandler())
				logger.Info("jwks endpoint registered at /.well-known/jwks.json")
			}

			handler := grpcsrv.NewHandler(authApp)
			api.RegisterAuthServiceServer(r.GRPC(), handler)

			logger.Info("auth service starting",
				kitlog.F("idp_provider", idpClient.Provider()),
				kitlog.F("iam_addr", iamAddr),
			)

			return r.RegisterGateway(api.RegisterAuthServiceHandler)
		},
	})
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
