package gateway

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/plantx/kit/kit-go/server"
	registryapi "github.com/plantx/platform/registry-service/api"
	"gopkg.in/yaml.v3"
)

// ServiceConfig describes the service itself.
type ServiceConfig struct {
	Name         string `yaml:"name"`
	Version      string `yaml:"version"`
	GRPCPort     int    `yaml:"grpc_port"`
	HTTPPort     int    `yaml:"http_port"`
	GRPCHost     string `yaml:"grpc_host"`
	RESTPrefix   string `yaml:"rest_prefix"`
	RESTHost     string `yaml:"rest_host"`
	RegistryAddr string `yaml:"registry_addr"`
	IAMAddr      string `yaml:"iam_addr"`
}

// ApplicationConfig describes the product application.
type ApplicationConfig struct {
	Key         string `yaml:"key"`
	Name        string `yaml:"name"`
	LabelKey    string `yaml:"label_key"`
	Icon        string `yaml:"icon"`
	Description string `yaml:"description"`
	SortOrder   int32  `yaml:"sort_order"`
	Status      string `yaml:"status"`
}

// MicroAppConfig describes a qiankun micro-frontend manifest.
type MicroAppConfig struct {
	Name              string `yaml:"name"`
	Route             string `yaml:"route"`
	BundleURL         string `yaml:"bundle_url"`
	MenuLabelKey      string `yaml:"menu_label_key"`
	RequirePermission string `yaml:"require_permission"`
	Upstream          string `yaml:"upstream"`
}

// MenuNodeConfig describes a menu entry, possibly with nested children.
// When loading, children are flattened and linked via ParentLabelKey for backwards
// compatibility with the registry API.
type MenuNodeConfig struct {
	Key               string            `yaml:"key"`
	LabelKey          string            `yaml:"label_key"`
	Route             string            `yaml:"route"`
	Icon              string            `yaml:"icon"`
	SortOrder         int32             `yaml:"sort_order"`
	MicroAppName      string            `yaml:"micro_app_name"`
	RequirePermission string            `yaml:"require_permission"`
	Children          []MenuNodeConfig  `yaml:"children"`
}

// MenuConfig is the flat menu representation used after loading.
type MenuConfig struct {
	Key               string
	LabelKey          string
	Route             string
	Icon              string
	ParentID          string
	ParentLabelKey    string
	SortOrder         int32
	MicroAppName      string
	RequirePermission string
}

// PermissionConfig describes an RBAC permission exposed by the service.
type PermissionConfig struct {
	Name        string `yaml:"name"`
	Resource    string `yaml:"resource"`
	Operation   string `yaml:"operation"`
	LabelKey    string `yaml:"label_key"`
	Description string `yaml:"description"`
}

// RoleConfig describes a default role declared by the service.
type RoleConfig struct {
	Name        string   `yaml:"name"`
	LabelKey    string   `yaml:"label_key"`
	Description string   `yaml:"description"`
	Permissions []string `yaml:"permissions"`
}

// DatabaseConfig holds optional database infrastructure settings.
type DatabaseConfig struct {
	Enabled       bool   `yaml:"enabled"`
	Driver        string `yaml:"driver"`
	DSN           string `yaml:"dsn"`
	MigrationsDir string `yaml:"migrations_dir"`
}

// EventBusConfig holds optional event bus settings.
type EventBusConfig struct {
	Enabled bool   `yaml:"enabled"`
	Driver  string `yaml:"driver"`
	Addr    string `yaml:"addr"`
}

// InfrastructureConfig groups infrastructure dependencies.
type InfrastructureConfig struct {
	Database DatabaseConfig `yaml:"database"`
	EventBus EventBusConfig `yaml:"event_bus"`
}

// BackstageLinkConfig describes a link in Backstage entity metadata.
type BackstageLinkConfig struct {
	URL   string `yaml:"url"`
	Title string `yaml:"title"`
	Icon  string `yaml:"icon"`
}

// BackstageConfig describes optional Backstage catalog metadata for this service.
// Fields here supplement (override) what can be auto-derived from the service config.
// Only organizational/operational metadata is configured here; API specs, dependency
// relationships, and component types are auto-derived from proto/infrastructure/runtime.
type BackstageConfig struct {
	Namespace   string                `yaml:"namespace"`
	Lifecycle   string                `yaml:"lifecycle"`
	Owner       string                `yaml:"owner"`
	System      string                `yaml:"system"`
	Tags        []string              `yaml:"tags"`
	Links       []BackstageLinkConfig `yaml:"links"`
	Description string                `yaml:"description"`
	Annotations map[string]string     `yaml:"annotations"`
	Labels      map[string]string     `yaml:"labels"`
}

// AuthConfig describes authentication-related settings.
type AuthConfig struct {
	// PublicRPCs lists gRPC full method names that skip authentication
	// (e.g. /plantx.auth.v1.AuthService/Login).
	PublicRPCs []string `yaml:"public_rpcs"`
	// AuthzExcludedRPCs lists gRPC full method names that skip authorization
	// (authenticated but not permission-checked).
	AuthzExcludedRPCs []string `yaml:"authz_excluded_rpcs"`
	// PublicHTTPs lists HTTP paths that skip authentication.
	PublicHTTPs []string `yaml:"public_https"`
}

// AuthExcludedMethods returns the gRPC full method names that should skip auth.
func (cfg *Config) AuthExcludedMethods() []string {
	return cfg.Auth.PublicRPCs
}

// AuthzExcludedMethods returns the gRPC full method names that should skip authz.
func (cfg *Config) AuthzExcludedMethods() []string {
	return cfg.Auth.AuthzExcludedRPCs
}

// RPCPermission maps an RPC method short name to the permission required.
// Only non-standard verbs need to be listed; standard CRUD is inferred:
//
//	Create*→resource:create, Get*→resource:read, List*→resource:list,
//	Update*→resource:update, Delete*→resource:delete.
type RPCPermission struct {
	RPC        string `yaml:"rpc"`
	Permission string `yaml:"permission"`
}

// Config is the top-level YAML configuration for a PlantX service.
type Config struct {
	Service        ServiceConfig        `yaml:"service"`
	Application    ApplicationConfig    `yaml:"application"`
	Infrastructure InfrastructureConfig `yaml:"infrastructure"`
	Backstage      BackstageConfig      `yaml:"backstage"`
	Auth           AuthConfig           `yaml:"auth"`
	MicroApps      []MicroAppConfig     `yaml:"micro_apps"`
	Menus          []MenuNodeConfig     `yaml:"menus"`
	Permissions    []PermissionConfig   `yaml:"permissions"`
	DefaultRoles   []RoleConfig         `yaml:"default_roles"`
	RPCPermissions []RPCPermission      `yaml:"rpc_permissions"`

	// flatMenus is populated by flatten() and used by AutoRegisterFromConfig.
	flatMenus []MenuConfig
}

var envVarPattern = regexp.MustCompile(`\$\{([^}:]+)(?::-([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// expandEnv replaces ${VAR}, ${VAR:-default}, $VAR with environment variable values.
func expandEnv(s string) string {
	return envVarPattern.ReplaceAllStringFunc(s, func(match string) string {
		groups := envVarPattern.FindStringSubmatch(match)
		if groups == nil {
			return match
		}
		key := groups[1]
		defaultValue := groups[2]
		if key == "" {
			key = groups[3]
		}
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		if defaultValue != "" {
			return defaultValue
		}
		return match
	})
}

// flatten converts the nested menu tree into a flat MenuConfig slice, setting
// ParentLabelKey for children. It also assigns a Key if missing (from LabelKey).
func (cfg *Config) flatten() {
	cfg.flatMenus = nil
	var walk func(nodes []MenuNodeConfig, parentLabel string)
	walk = func(nodes []MenuNodeConfig, parentLabel string) {
		for _, n := range nodes {
			key := n.Key
			if key == "" {
				key = n.LabelKey
			}
			labelKey := n.LabelKey
			if labelKey == "" {
				labelKey = key
			}
			cfg.flatMenus = append(cfg.flatMenus, MenuConfig{
				Key:               key,
				LabelKey:          labelKey,
				Route:             n.Route,
				Icon:              n.Icon,
				ParentLabelKey:    parentLabel,
				SortOrder:         n.SortOrder,
				MicroAppName:      n.MicroAppName,
				RequirePermission: n.RequirePermission,
			})
			if len(n.Children) > 0 {
				walk(n.Children, labelKey)
			}
		}
	}
	walk(cfg.Menus, "")
}

// Validate performs basic schema validation on the config.
func (cfg *Config) Validate() error {
	if cfg.Service.Name == "" {
		return fmt.Errorf("service.name is required")
	}
	permNames := make(map[string]struct{})
	for _, p := range cfg.Permissions {
		if p.Name == "" {
			return fmt.Errorf("permission entry missing name")
		}
		if p.Resource == "" || p.Operation == "" {
			return fmt.Errorf("permission %q must have resource and operation", p.Name)
		}
		if _, exists := permNames[p.Name]; exists {
			return fmt.Errorf("duplicate permission name: %q", p.Name)
		}
		permNames[p.Name] = struct{}{}
	}
	appKeys := make(map[string]struct{})
	for _, m := range cfg.MicroApps {
		if m.Name == "" {
			return fmt.Errorf("micro_app entry missing name")
		}
		if _, exists := appKeys[m.Name]; exists {
			return fmt.Errorf("duplicate micro_app name: %q", m.Name)
		}
		appKeys[m.Name] = struct{}{}
	}
	for _, r := range cfg.DefaultRoles {
		if r.Name == "" {
			return fmt.Errorf("default_role entry missing name")
		}
		for _, p := range r.Permissions {
			if _, ok := permNames[p]; !ok {
				// Allow cross-service permissions (prefixed with other service names).
				if !strings.Contains(p, ":") {
					return fmt.Errorf("default_role %q references undeclared permission %q", r.Name, p)
				}
			}
		}
	}
	return nil
}

// expandConfig recursively expands environment variables in all string fields.
func expandConfig(cfg *Config) {
	cfg.Service.Name = expandEnv(cfg.Service.Name)
	cfg.Service.Version = expandEnv(cfg.Service.Version)
	cfg.Service.GRPCHost = expandEnv(cfg.Service.GRPCHost)
	cfg.Service.RESTPrefix = expandEnv(cfg.Service.RESTPrefix)
	cfg.Service.RESTHost = expandEnv(cfg.Service.RESTHost)
	cfg.Service.RegistryAddr = expandEnv(cfg.Service.RegistryAddr)
	cfg.Service.IAMAddr = expandEnv(cfg.Service.IAMAddr)

	cfg.Application.Key = expandEnv(cfg.Application.Key)
	cfg.Application.Name = expandEnv(cfg.Application.Name)
	cfg.Application.LabelKey = expandEnv(cfg.Application.LabelKey)
	cfg.Application.Icon = expandEnv(cfg.Application.Icon)
	cfg.Application.Description = expandEnv(cfg.Application.Description)
	cfg.Application.Status = expandEnv(cfg.Application.Status)

	cfg.Infrastructure.Database.Driver = expandEnv(cfg.Infrastructure.Database.Driver)
	cfg.Infrastructure.Database.DSN = expandEnv(cfg.Infrastructure.Database.DSN)
	cfg.Infrastructure.Database.MigrationsDir = expandEnv(cfg.Infrastructure.Database.MigrationsDir)
	cfg.Infrastructure.EventBus.Driver = expandEnv(cfg.Infrastructure.EventBus.Driver)
	cfg.Infrastructure.EventBus.Addr = expandEnv(cfg.Infrastructure.EventBus.Addr)

	cfg.Backstage.Namespace = expandEnv(cfg.Backstage.Namespace)
	cfg.Backstage.Lifecycle = expandEnv(cfg.Backstage.Lifecycle)
	cfg.Backstage.Owner = expandEnv(cfg.Backstage.Owner)
	cfg.Backstage.System = expandEnv(cfg.Backstage.System)
	cfg.Backstage.Description = expandEnv(cfg.Backstage.Description)
	for i := range cfg.Backstage.Tags {
		cfg.Backstage.Tags[i] = expandEnv(cfg.Backstage.Tags[i])
	}
	for i := range cfg.Backstage.Links {
		cfg.Backstage.Links[i].URL = expandEnv(cfg.Backstage.Links[i].URL)
		cfg.Backstage.Links[i].Title = expandEnv(cfg.Backstage.Links[i].Title)
		cfg.Backstage.Links[i].Icon = expandEnv(cfg.Backstage.Links[i].Icon)
	}
	for k, v := range cfg.Backstage.Annotations {
		cfg.Backstage.Annotations[k] = expandEnv(v)
	}
	for k, v := range cfg.Backstage.Labels {
		cfg.Backstage.Labels[k] = expandEnv(v)
	}

	for i := range cfg.Auth.PublicRPCs {
		cfg.Auth.PublicRPCs[i] = expandEnv(cfg.Auth.PublicRPCs[i])
	}
	for i := range cfg.Auth.AuthzExcludedRPCs {
		cfg.Auth.AuthzExcludedRPCs[i] = expandEnv(cfg.Auth.AuthzExcludedRPCs[i])
	}
	for i := range cfg.Auth.PublicHTTPs {
		cfg.Auth.PublicHTTPs[i] = expandEnv(cfg.Auth.PublicHTTPs[i])
	}

	for i := range cfg.MicroApps {
		cfg.MicroApps[i].Name = expandEnv(cfg.MicroApps[i].Name)
		cfg.MicroApps[i].Route = expandEnv(cfg.MicroApps[i].Route)
		cfg.MicroApps[i].BundleURL = expandEnv(cfg.MicroApps[i].BundleURL)
		cfg.MicroApps[i].MenuLabelKey = expandEnv(cfg.MicroApps[i].MenuLabelKey)
		cfg.MicroApps[i].RequirePermission = expandEnv(cfg.MicroApps[i].RequirePermission)
		cfg.MicroApps[i].Upstream = expandEnv(cfg.MicroApps[i].Upstream)
	}

	var expandMenus func(nodes []MenuNodeConfig)
	expandMenus = func(nodes []MenuNodeConfig) {
		for i := range nodes {
			nodes[i].Key = expandEnv(nodes[i].Key)
			nodes[i].LabelKey = expandEnv(nodes[i].LabelKey)
			nodes[i].Route = expandEnv(nodes[i].Route)
			nodes[i].Icon = expandEnv(nodes[i].Icon)
			nodes[i].MicroAppName = expandEnv(nodes[i].MicroAppName)
			nodes[i].RequirePermission = expandEnv(nodes[i].RequirePermission)
			if len(nodes[i].Children) > 0 {
				expandMenus(nodes[i].Children)
			}
		}
	}
	expandMenus(cfg.Menus)

	for i := range cfg.Permissions {
		cfg.Permissions[i].Name = expandEnv(cfg.Permissions[i].Name)
		cfg.Permissions[i].Resource = expandEnv(cfg.Permissions[i].Resource)
		cfg.Permissions[i].Operation = expandEnv(cfg.Permissions[i].Operation)
		cfg.Permissions[i].LabelKey = expandEnv(cfg.Permissions[i].LabelKey)
		cfg.Permissions[i].Description = expandEnv(cfg.Permissions[i].Description)
	}

	for i := range cfg.DefaultRoles {
		cfg.DefaultRoles[i].Name = expandEnv(cfg.DefaultRoles[i].Name)
		cfg.DefaultRoles[i].LabelKey = expandEnv(cfg.DefaultRoles[i].LabelKey)
		cfg.DefaultRoles[i].Description = expandEnv(cfg.DefaultRoles[i].Description)
		for j := range cfg.DefaultRoles[i].Permissions {
			cfg.DefaultRoles[i].Permissions[j] = expandEnv(cfg.DefaultRoles[i].Permissions[j])
		}
	}

	for i := range cfg.RPCPermissions {
		cfg.RPCPermissions[i].RPC = expandEnv(cfg.RPCPermissions[i].RPC)
		cfg.RPCPermissions[i].Permission = expandEnv(cfg.RPCPermissions[i].Permission)
	}
}

// LoadConfig reads a YAML file, expands env vars, flattens menus, and validates.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	expandConfig(&cfg)
	cfg.flatten()

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config %q: %w", path, err)
	}

	return &cfg, nil
}

// FlatMenus returns the flattened menu list (with parent links resolved).
func (cfg *Config) FlatMenus() []MenuConfig {
	return cfg.flatMenus
}

// toApplicationStatus maps a string to registry application status.
func toApplicationStatus(s string) registryapi.ApplicationStatus {
	if s == "" {
		return registryapi.ApplicationStatus_APPLICATION_STATUS_ACTIVE
	}
	switch strings.ToUpper(s) {
	case "ACTIVE":
		return registryapi.ApplicationStatus_APPLICATION_STATUS_ACTIVE
	case "OFFLINE":
		return registryapi.ApplicationStatus_APPLICATION_STATUS_OFFLINE
	default:
		return registryapi.ApplicationStatus_APPLICATION_STATUS_UNSPECIFIED
	}
}

// NewRegistrar builds a GatewayRegistrar from an already-loaded Config.
// It also syncs declared RBAC permissions and default roles to iam-service
// when an iam_addr is configured.
func (cfg *Config) NewRegistrar() (server.GatewayRegistrar, error) {
	opts := make([]Option, 0)

	if cfg.Service.RegistryAddr != "" {
		opts = append(opts, WithRegistryAddr(cfg.Service.RegistryAddr))
	}
	if cfg.Service.GRPCHost != "" {
		opts = append(opts, WithGRPCHost(cfg.Service.GRPCHost))
	}
	if cfg.Service.RESTPrefix != "" {
		opts = append(opts, WithRESTPrefix(cfg.Service.RESTPrefix))
	}
	if cfg.Service.RESTHost != "" {
		opts = append(opts, WithRESTHost(cfg.Service.RESTHost))
	}

	if cfg.Application.Key != "" {
		opts = append(opts, WithApplication(Application{
			Key:         cfg.Application.Key,
			Name:        cfg.Application.Name,
			LabelKey:    cfg.Application.LabelKey,
			Icon:        cfg.Application.Icon,
			Description: cfg.Application.Description,
			SortOrder:   cfg.Application.SortOrder,
			Status:      toApplicationStatus(cfg.Application.Status),
		}))
	}

	for _, m := range cfg.MicroApps {
		opts = append(opts, WithMicroApp(MicroApp(m)))
	}

	for _, m := range cfg.flatMenus {
		opts = append(opts, WithMenu(Menu{
			LabelKey:          m.LabelKey,
			Route:             m.Route,
			Icon:              m.Icon,
			ParentLabelKey:    m.ParentLabelKey,
			SortOrder:         m.SortOrder,
			MicroAppName:      m.MicroAppName,
			RequirePermission: m.RequirePermission,
		}))
	}

	// Pass Backstage config for automatic catalog entity generation.
	if cfg.Backstage.Namespace != "" || cfg.Backstage.Owner != "" || cfg.Backstage.Lifecycle != "" {
		opts = append(opts, WithBackstage(cfg.Backstage))
	}

	registrar := AutoRegister(cfg.Service.Name, opts...)

	if len(cfg.Permissions) > 0 {
		iamAddr := cfg.Service.IAMAddr
		if iamAddr == "" {
			iamAddr = defaultIAMAddr()
		}
		if iamAddr != "" {
			client := NewIAMClient(iamAddr)
			permissions := make([]Permission, len(cfg.Permissions))
			for i, p := range cfg.Permissions {
				permissions[i] = Permission{
					Name:        p.Name,
					Resource:    p.Resource,
					Operation:   p.Operation,
					Description: p.Description,
				}
			}
			required := collectRequiredPermissions(cfg)
			if err := syncAndValidatePermissions(client, permissions, required); err != nil {
				fmt.Fprintf(os.Stderr, "gateway: warning: sync permissions failed: %v\n", err)
			}
		}
	}

	if len(cfg.DefaultRoles) > 0 {
		iamAddr := cfg.Service.IAMAddr
		if iamAddr == "" {
			iamAddr = defaultIAMAddr()
		}
		if iamAddr != "" {
			client := NewIAMClient(iamAddr)
			if err := syncDefaultRoles(client, cfg.Service.Name, cfg.DefaultRoles); err != nil {
				// Non-fatal: roles sync failure should not block service startup.
				fmt.Fprintf(os.Stderr, "gateway: warning: sync default roles failed: %v\n", err)
			}
		}
	}

	return registrar, nil
}

// AutoRegisterFromConfig builds a GatewayRegistrar from a YAML config file.
// It is a convenience wrapper around LoadConfig + Config.NewRegistrar.
func AutoRegisterFromConfig(path string) (server.GatewayRegistrar, error) {
	cfg, err := LoadConfig(path)
	if err != nil {
		return nil, err
	}
	return cfg.NewRegistrar()
}

// LoadConfigOrFallback loads the config from path. If the file is not found or
// cannot be parsed, it returns a minimal default config for the given serviceName
// with no applications/microapps/menus. This allows services to start even
// without a service.yaml during development.
func LoadConfigOrFallback(path, serviceName string) *Config {
	cfg, err := LoadConfig(path)
	if err != nil {
		return &Config{
			Service: ServiceConfig{Name: serviceName},
		}
	}
	if cfg.Service.Name == "" {
		cfg.Service.Name = serviceName
	}
	return cfg
}

// SetupResult holds the result of SetupFromConfig for use in server.Options.
type SetupResult struct {
	Config              *Config
	Registrar           server.GatewayRegistrar
	AuthExcluded        []string
	AuthzExcluded       []string
	ConfigLoadErr       error
	RegistrarBuildErr   error
}

// SetupFromConfig loads service configuration from path and builds a registrar.
// It returns a SetupResult that always has a valid Registrar (falls back to
// AutoRegister(serviceName) on error). Callers should check ConfigLoadErr and
// RegistrarBuildErr for non-fatal warnings.
func SetupFromConfig(path, serviceName string) SetupResult {
	result := SetupResult{}
	svcCfg, err := LoadConfig(path)
	if err != nil {
		result.ConfigLoadErr = err
		svcCfg = &Config{Service: ServiceConfig{Name: serviceName}}
	}
	if svcCfg.Service.Name == "" {
		svcCfg.Service.Name = serviceName
	}
	result.Config = svcCfg
	result.AuthExcluded = svcCfg.AuthExcludedMethods()
	result.AuthzExcluded = svcCfg.AuthzExcludedMethods()

	registrar, rerr := svcCfg.NewRegistrar()
	if rerr != nil {
		result.RegistrarBuildErr = rerr
		registrar = AutoRegister(serviceName)
	}
	result.Registrar = registrar
	return result
}

func defaultIAMAddr() string {
	if v := getEnvAny("IAM_SERVICE_ADDR", "IAM_ADDR"); v != "" {
		return v
	}
	return "iam-service:8081"
}

func getEnvAny(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func collectRequiredPermissions(cfg *Config) []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	for _, m := range cfg.MicroApps {
		add(m.RequirePermission)
	}
	var walk func(nodes []MenuNodeConfig)
	walk = func(nodes []MenuNodeConfig) {
		for _, n := range nodes {
			add(n.RequirePermission)
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(cfg.Menus)
	return out
}

func syncAndValidatePermissions(client *IAMClient, declared []Permission, required []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := client.SyncPermissions(ctx, declared); err != nil {
		return fmt.Errorf("sync permissions to IAM: %w", err)
	}
	if err := client.ValidatePermissions(ctx, declared, required); err != nil {
		return fmt.Errorf("validate permissions: %w", err)
	}
	return nil
}

func syncDefaultRoles(client *IAMClient, serviceName string, roles []RoleConfig) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	for _, r := range roles {
		if err := client.SyncRole(ctx, serviceName, r.Name, r.Description, r.Permissions); err != nil {
			return fmt.Errorf("sync role %q: %w", r.Name, err)
		}
	}
	return nil
}
