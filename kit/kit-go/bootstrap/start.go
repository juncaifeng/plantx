// Package bootstrap provides an opinionated service entrypoint that wires up
// logger, config, database, event bus, authentication, authorization, tenant
// resolution, and gateway registration from declarative configuration.
//
// Services using MustStart typically reduce their main.go to ~20 lines.
package bootstrap

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/plantx/kit/kit-go/auth"
	authmaxkey "github.com/plantx/kit/kit-go/auth/maxkey"
	"github.com/plantx/kit/kit-go/auth/servicetoken"
	"github.com/plantx/kit/kit-go/authz"
	"github.com/plantx/kit/kit-go/authz/iamresolver"
	authzopa "github.com/plantx/kit/kit-go/authz/opa"
	"github.com/plantx/kit/kit-go/config/env"
	"github.com/plantx/kit/kit-go/db"
	"github.com/plantx/kit/kit-go/db/postgres"
	"github.com/plantx/kit/kit-go/event"
	eventnats "github.com/plantx/kit/kit-go/event/nats"
	"github.com/plantx/kit/kit-go/gateway"
	kitlog "github.com/plantx/kit/kit-go/log"
	zaplog "github.com/plantx/kit/kit-go/log/zap"
	"github.com/plantx/kit/kit-go/server"
	"github.com/plantx/kit/kit-go/tenant"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// Registrar is passed to the Register callback to register gRPC handlers
// and the HTTP gateway.
type Registrar struct {
	srv *server.Server
}

// GRPC returns the underlying gRPC server for registering service implementations.
func (r *Registrar) GRPC() *grpc.Server { return r.srv.GRPC() }

// Server returns the underlying server.Server for advanced use cases.
func (r *Registrar) Server() *server.Server { return r.srv }

// RegisterGateway registers the grpc-gateway reverse proxy.
// The register function should be the generated api.RegisterXxxHandler function.
func (r *Registrar) RegisterGateway(register func(ctx context.Context, mux *runtime.ServeMux, conn *grpc.ClientConn) error) error {
	return r.srv.RegisterGateway(context.Background(), register)
}

// HandleHTTP registers an additional HTTP handler on the server's mux.
func (r *Registrar) HandleHTTP(pattern string, handler http.Handler) {
	r.srv.HandleHTTP(pattern, handler)
}

// HandleHTTPFunc registers an additional HTTP handler function on the server's mux.
func (r *Registrar) HandleHTTPFunc(pattern string, handler http.HandlerFunc) {
	r.srv.HandleHTTPFunc(pattern, handler)
}

// RegisterFunc registers gRPC service implementations and the HTTP gateway.
type RegisterFunc func(r *Registrar, deps *Deps) error

// Options configures MustStart.
type Options struct {
	EnvPrefix string

	GRPCPort int
	HTTPPort int

	ConfigPath string

	DefaultGRPCPort int
	DefaultHTTPPort int

	DisableDB             bool
	DisableEventBus       bool
	DisableTenantResolver bool
	DisableAuth           bool
	DisableRegistrar      bool

	NewDB           func(dsn string) (db.DB, error)
	NewEventBus     func(natsURL string) (event.Bus, error)
	NewAuthenticator func() (auth.Authenticator, error)
	NewAuthorizer   func(permResolver authz.PermissionResolver) (authz.Authorizer, error)
	NewRepo         func(d db.DB) (any, error)
	NewInMemoryRepo func() any
	MigrateUp       func(ctx context.Context, d db.DB, migrationsDir string) error

	Register RegisterFunc

	ExtraAuthExcluded  []string
	ExtraAuthzExcluded []string

	ExtraHTTPHandlers func(s *server.Server)

	OnReady func(s *server.Server, deps *Deps)
}

// Deps exposes resolved infrastructure dependencies to the Register callback.
type Deps struct {
	Config   *gateway.Config
	DB       db.DB
	EventBus event.Bus
	Repo     any
	Logger   kitlog.Logger
}

// MustStart is the opinionated service entrypoint. It wires up all infrastructure
// from environment variables and config/service.yaml, then runs the server until
// SIGINT/SIGTERM. Calls os.Exit(1) on fatal errors.
func MustStart(serviceName string, opts Options) {
	stdLogger := log.New(os.Stderr, serviceName+": ", log.LstdFlags)

	logger, err := zaplog.New()
	if err != nil {
		stdLogger.Printf("failed to create logger: %v", err)
		os.Exit(1)
	}

	envPrefix := opts.EnvPrefix
	if envPrefix == "" {
		envPrefix = envPrefixFromService(serviceName)
	}
	cfg := env.New(envPrefix)

	grpcPort := resolvePort(opts.GRPCPort, cfg.GetInt("grpc_port"), opts.DefaultGRPCPort, 8080)
	httpPort := resolvePort(opts.HTTPPort, cfg.GetInt("http_port"), opts.DefaultHTTPPort, 8081)

	configPath := opts.ConfigPath
	if configPath == "" {
		configPath = cfg.GetString("config_path")
	}
	if configPath == "" {
		configPath = "config/service.yaml"
	}
	setup := gateway.SetupFromConfig(configPath, serviceName)
	if setup.ConfigLoadErr != nil {
		logger.Warn("failed to load service.yaml, using defaults", kitlog.F("error", setup.ConfigLoadErr))
	}
	if setup.RegistrarBuildErr != nil {
		logger.Warn("failed to build registrar from config, using default", kitlog.F("error", setup.RegistrarBuildErr))
	}

	deps := &Deps{
		Config: setup.Config,
		Logger: logger,
	}

	var sqldb db.DB
	if !opts.DisableDB {
		if dsn := cfg.GetString("database_dsn"); dsn != "" {
			dbInit := opts.NewDB
			if dbInit == nil {
				dbInit = postgres.New
			}
			sqldb, err = dbInit(dsn)
			if err != nil {
				logger.Error("failed to connect to database", kitlog.F("error", err))
				os.Exit(1)
			}
			deps.DB = sqldb

			migrationDir := cfg.GetString("migrations_dir")
			if migrationDir == "" {
				migrationDir = setup.Config.Infrastructure.Database.MigrationsDir
			}
			if opts.MigrateUp != nil && migrationDir != "" {
				if err := opts.MigrateUp(context.Background(), sqldb, migrationDir); err != nil {
					logger.Error("failed to run migrations", kitlog.F("error", err))
					os.Exit(1)
				}
			}
			logger.Info("database connected")

			if opts.NewRepo != nil {
				repo, repoErr := opts.NewRepo(sqldb)
				if repoErr != nil {
					logger.Error("failed to create repository", kitlog.F("error", repoErr))
					os.Exit(1)
				}
				deps.Repo = repo
			}
		} else if opts.NewInMemoryRepo != nil {
			deps.Repo = opts.NewInMemoryRepo()
			logger.Info("using in-memory repository")
		}
	}

	var eventBus event.Bus = eventnats.NewInMemory()
	if !opts.DisableEventBus {
		if natsURL := cfg.GetString("nats_url"); natsURL != "" {
			busInit := opts.NewEventBus
			if busInit == nil {
				busInit = func(url string) (event.Bus, error) {
					return eventnats.New(eventnats.Options{URL: url})
				}
			}
			b, berr := busInit(natsURL)
			if berr != nil {
				logger.Warn("failed to connect to nats; using in-memory bus", kitlog.F("error", berr))
			} else {
				eventBus = b
				logger.Info("nats event bus connected")
			}
		}
	}
	deps.EventBus = eventBus
	defer eventBus.Close()

	var authenticator auth.Authenticator
	var authorizer authz.Authorizer
	if !opts.DisableAuth {
		if opts.NewAuthenticator != nil {
			authenticator, err = opts.NewAuthenticator()
			if err != nil {
				logger.Error("failed to create authenticator", kitlog.F("error", err))
				os.Exit(1)
			}
		} else {
			authenticator = buildDefaultAuthenticator(logger)
		}

		var resolver authz.PermissionResolver
		iamCfg := env.New("IAM")
		if iamURL := iamCfg.GetString("url"); iamURL != "" && os.Getenv("IAM_SERVICE_TOKEN") != "" {
			resolver = iamresolver.New(iamresolver.Options{
				IAMURL:       iamURL,
				ServiceToken: os.Getenv("IAM_SERVICE_TOKEN"),
			}).Resolve
		}

		if opts.NewAuthorizer != nil {
			authorizer, err = opts.NewAuthorizer(resolver)
			if err != nil {
				logger.Error("failed to create authorizer", kitlog.F("error", err))
				os.Exit(1)
			}
		} else {
			opaCfg := env.New("OPA")
			authorizer = authzopa.New(authzopa.Options{
				URL:                opaCfg.GetString("url"),
				DecisionPath:       opaCfg.GetString("decision_path"),
				IAMURL:             iamCfg.GetString("url"),
				PermissionResolver: resolver,
			})
		}
	}

	var tenantResolver tenant.Resolver
	if !opts.DisableTenantResolver {
		tenantResolver = tenant.NewResolver()
	}

	readiness := func(ctx context.Context) error {
		if sqldb != nil {
			return sqldb.PingContext(ctx)
		}
		return nil
	}

	authExcluded := append([]string{}, setup.AuthExcluded...)
	authExcluded = append(authExcluded, opts.ExtraAuthExcluded...)
	authzExcluded := append([]string{}, setup.AuthzExcluded...)
	authzExcluded = append(authzExcluded, opts.ExtraAuthzExcluded...)

	tracingEnabled := cfg.GetBool("tracing_enabled")

	var registrar server.GatewayRegistrar
	disableRegistrar := opts.DisableRegistrar || os.Getenv("PLANTX_DISABLE_REGISTRAR") == "true"
	if !disableRegistrar {
		registrar = setup.Registrar
	}

	srv := server.New(server.Options{
		ServiceName:          serviceName,
		GRPCPort:             grpcPort,
		HTTPPort:             httpPort,
		Authenticator:        authenticator,
		Authorizer:           authorizer,
		TenantResolver:       tenantResolver,
		Logger:               logger,
		Config:               cfg,
		DB:                   sqldb,
		EventBus:             eventBus,
		Readiness:            readiness,
		AuthExcludedMethods:  authExcluded,
		AuthzExcludedMethods: authzExcluded,
		GatewayRegistrar:     registrar,
		Tracing: server.TracingOptions{
			Enabled:     tracingEnabled,
			ServiceName: serviceName,
		},
	})

	if opts.ExtraHTTPHandlers != nil {
		opts.ExtraHTTPHandlers(srv)
	}

	if opts.Register != nil {
		reflection.Register(srv.GRPC())
		reg := &Registrar{srv: srv}
		if err := opts.Register(reg, deps); err != nil {
			logger.Error("failed to register handlers", kitlog.F("error", err))
			os.Exit(1)
		}
	}

	if opts.OnReady != nil {
		opts.OnReady(srv, deps)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	logger.Info("service starting",
		kitlog.F("service", serviceName),
		kitlog.F("grpc_port", grpcPort),
		kitlog.F("http_port", httpPort),
	)
	if err := srv.Run(ctx); err != nil {
		logger.Error("server failed", kitlog.F("error", err))
		os.Exit(1)
	}
}

func resolvePort(explicit, envVal, defaultVal, fallback int) int {
	if explicit != 0 {
		return explicit
	}
	if envVal != 0 {
		return envVal
	}
	if defaultVal != 0 {
		return defaultVal
	}
	return fallback
}

func buildDefaultAuthenticator(logger kitlog.Logger) auth.Authenticator {
	var authenticator auth.Authenticator
	if introspectURL := os.Getenv("MAXKEY_INTROSPECTION_URL"); introspectURL != "" {
		authenticator = authmaxkey.NewIntrospection(authmaxkey.IntrospectionOptions{
			IntrospectionURL: introspectURL,
			ClientID:         os.Getenv("MAXKEY_INTROSPECTION_CLIENT_ID"),
			ClientSecret:     os.Getenv("MAXKEY_INTROSPECTION_CLIENT_SECRET"),
		})
		logger.Info("maxkey introspection authentication enabled")
	} else {
		maxkeyOpts := authmaxkey.EnvOptions("MAXKEY")
		if maxkeyOpts.Issuer != "" || maxkeyOpts.JWKSURL != "" || maxkeyOpts.PublicKeyPEM != "" {
			authenticator = authmaxkey.New(maxkeyOpts)
			logger.Info("maxkey JWT authentication enabled")
		} else {
			logger.Warn("authentication disabled: configure MAXKEY_ISSUER, MAXKEY_JWKS_URL or MAXKEY_PUBLIC_KEY_PEM")
		}
	}
	if svcToken := os.Getenv("IAM_SERVICE_TOKEN"); svcToken != "" && authenticator != nil {
		authenticator = servicetoken.New(svcToken, authenticator)
	}
	return authenticator
}

func envPrefixFromService(name string) string {
	b := make([]byte, 0, len(name))
	for _, r := range name {
		if r == '-' {
			b = append(b, '_')
		} else {
			if r >= 'a' && r <= 'z' {
				b = append(b, byte(r-32))
			} else {
				b = append(b, byte(r))
			}
		}
	}
	return string(b)
}
