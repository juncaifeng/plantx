package gateway

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/plantx/kit/kit-go/server"
	"github.com/plantx/platform/registry-service/api"
)

// MicroApp describes a qiankun micro-frontend manifest.
type MicroApp struct {
	Name              string
	Route             string
	BundleURL         string
	MenuLabelKey      string
	RequirePermission string
	Upstream          string
}

// Menu describes a portal menu entry exposed by a service.
type Menu struct {
	LabelKey          string
	Route             string
	Icon              string
	ParentID          string
	ParentLabelKey    string
	SortOrder         int32
	MicroAppName      string
	RequirePermission string
}

// Application describes a product / application that groups services, micro-apps and menus.
type Application struct {
	Key         string
	Name        string
	LabelKey    string
	Icon        string
	Description string
	Status      api.ApplicationStatus
	SortOrder   int32
}

func toPBMicroApp(m *MicroApp) *api.MicroApp {
	if m == nil {
		return nil
	}
	return &api.MicroApp{
		Name:              m.Name,
		Route:             m.Route,
		BundleUrl:         m.BundleURL,
		MenuLabelKey:      m.MenuLabelKey,
		RequirePermission: m.RequirePermission,
		Upstream:          m.Upstream,
	}
}

func toPBMenu(m *Menu) *api.Menu {
	if m == nil {
		return nil
	}
	return &api.Menu{
		LabelKey:          m.LabelKey,
		Route:             m.Route,
		Icon:              m.Icon,
		ParentId:          m.ParentID,
		SortOrder:         m.SortOrder,
		MicroAppName:      m.MicroAppName,
		RequirePermission: m.RequirePermission,
		Status:            api.ResourceStatus_RESOURCE_STATUS_ONLINE,
	}
}

type options struct {
	registryAddr string
	grpcHost     string
	restPrefix   string
	restHost     string
	microApps    []*MicroApp
	menus        []*Menu
	application  *Application
	backstage    *BackstageConfig
}

// Option configures AutoRegister.
type Option func(*options)

// WithMicroApp attaches micro-frontend metadata to the service registration.
// May be called multiple times to register multiple micro-apps for one service.
func WithMicroApp(m MicroApp) Option {
	return func(o *options) {
		o.microApps = append(o.microApps, &m)
	}
}

// WithMenu attaches a portal menu entry to the service registration.
// May be called multiple times to register multiple menus for one service.
func WithMenu(m Menu) Option {
	return func(o *options) {
		o.menus = append(o.menus, &m)
	}
}

// WithApplication attaches the service and its micro-apps to a product application.
// If the application key does not yet exist in the registry it is created; otherwise
// the existing application is reused.
func WithApplication(a Application) Option {
	return func(o *options) {
		o.application = &a
	}
}

// WithGRPCHost overrides the externally reachable gRPC host advertised to the registry.
func WithGRPCHost(host string) Option {
	return func(o *options) {
		o.grpcHost = host
	}
}

// WithRESTPrefix overrides the REST prefix advertised to the registry.
func WithRESTPrefix(prefix string) Option {
	return func(o *options) {
		o.restPrefix = prefix
	}
}

// WithRESTHost overrides the HTTP upstream host advertised to the registry.
// If empty, the gateway falls back to <service-name>:8081.
func WithRESTHost(host string) Option {
	return func(o *options) {
		o.restHost = host
	}
}

// WithRegistryAddr overrides the registry-service gRPC address.
func WithRegistryAddr(addr string) Option {
	return func(o *options) {
		o.registryAddr = addr
	}
}

// WithGatewayAddr is a deprecated alias for WithRegistryAddr.
func WithGatewayAddr(addr string) Option {
	return WithRegistryAddr(addr)
}

// WithBackstage attaches Backstage catalog metadata used to auto-derive
// catalog entities (Component, API, System, Resource) during registration.
func WithBackstage(cfg BackstageConfig) Option {
	return func(o *options) {
		o.backstage = &cfg
	}
}

type registrar struct {
	serviceName    string
	opts           options
	serviceID      string
	applicationID  string
	applicationKey string
	client         *Client
}

// AutoRegister returns a server.GatewayRegistrar that registers the service
// with the registry-service when the server starts.
func AutoRegister(serviceName string, opts ...Option) server.GatewayRegistrar {
	o := options{
		registryAddr: defaultRegistryAddr(),
		grpcHost:     defaultGRPCHost(serviceName),
		restPrefix:   defaultRESTPrefix(serviceName),
		restHost:     defaultRESTHost(serviceName),
	}
	for _, opt := range opts {
		opt(&o)
	}
	return &registrar{serviceName: serviceName, opts: o}
}

func (r *registrar) Register(ctx context.Context) error {
	client, err := NewClient(r.opts.registryAddr)
	if err != nil {
		return err
	}
	r.client = client

	if r.opts.application != nil {
		app, err := r.ensureApplication(ctx, client, r.opts.application)
		if err != nil {
			_ = client.Close()
			return fmt.Errorf("ensure application %s: %w", r.opts.application.Key, err)
		}
		r.applicationID = app.GetId()
		r.applicationKey = app.GetKey()
	}

	svc, err := client.RegisterService(ctx, r.serviceName, r.opts.grpcHost, r.opts.restPrefix, r.opts.restHost, r.applicationID, r.applicationKey)
	if err != nil {
		_ = client.Close()
		return fmt.Errorf("register service %s: %w", r.serviceName, err)
	}
	r.serviceID = svc.GetId()

	for _, m := range r.opts.microApps {
		if _, err := client.RegisterMicroApp(ctx, r.serviceName, toPBMicroApp(m), r.applicationID, r.applicationKey); err != nil {
			_ = client.Close()
			return fmt.Errorf("register micro-app %s: %w", r.serviceName, err)
		}
	}

	menuIDs := make(map[string]string)
	for _, m := range r.opts.menus {
		pb := toPBMenu(m)
		if pb.GetParentId() == "" && m.ParentLabelKey != "" {
			if parentID, ok := menuIDs[m.ParentLabelKey]; ok {
				pb.ParentId = parentID
			}
		}
		created, err := client.RegisterMenu(ctx, pb, r.applicationID, r.applicationKey)
		if err != nil {
			_ = client.Close()
			return fmt.Errorf("register menu %s: %w", m.LabelKey, err)
		}
		if m.LabelKey != "" {
			menuIDs[m.LabelKey] = created.GetId()
		}
	}

	if err := r.registerBackstageEntities(ctx, client); err != nil {
		_ = client.Close()
		return fmt.Errorf("register backstage entities: %w", err)
	}

	return nil
}

func (r *registrar) registerBackstageEntities(ctx context.Context, client *Client) error {
	entities := r.buildBackstageEntities()
	if len(entities) == 0 {
		return nil
	}
	if _, err := client.RegisterBackstageEntities(ctx, r.serviceName, entities); err != nil {
		return fmt.Errorf("register: %w", err)
	}
	return nil
}

// buildBackstageEntities derives Backstage catalog entities from the service config.
// It produces at minimum a Component entity for the service, and optionally API,
// System, and Resource entities when the relevant metadata is available.
func (r *registrar) buildBackstageEntities() []*api.BackstageEntity {
	return BuildBackstageEntities(r.serviceName, r.opts.restPrefix, r.opts.application, r.opts.backstage)
}

// BuildBackstageEntities derives Backstage catalog entities from service metadata.
// It generates YAML content conforming to the Backstage catalog-info.yaml format.
// This is a public helper used by both the embedded registrar and sidecar mode.
func BuildBackstageEntities(serviceName, restPrefix string, app *Application, bs *BackstageConfig) []*api.BackstageEntity {
	if bs == nil {
		return nil
	}

	ns := bs.Namespace
	if ns == "" {
		ns = "default"
	}

	var entities []*api.BackstageEntity

	// 1. Component: the service itself.
	entities = append(entities, &api.BackstageEntity{
		ApiVersion:  "backstage.io/v1alpha1",
		Kind:        api.BackstageEntityKind_BACKSTAGE_ENTITY_KIND_COMPONENT,
		Name:        serviceName,
		Namespace:   ns,
		YamlContent: buildComponentYAML(serviceName, ns, bs),
	})

	// 2. API entity for the REST API.
	if restPrefix != "" {
		entities = append(entities, &api.BackstageEntity{
			ApiVersion:  "backstage.io/v1alpha1",
			Kind:        api.BackstageEntityKind_BACKSTAGE_ENTITY_KIND_API,
			Name:        serviceName + "-api",
			Namespace:   ns,
			YamlContent: buildAPIYAML(serviceName, ns, restPrefix, bs),
		})
	}

	// 3. System entity derived from the application.
	if app != nil && app.Key != "" {
		entities = append(entities, &api.BackstageEntity{
			ApiVersion:  "backstage.io/v1alpha1",
			Kind:        api.BackstageEntityKind_BACKSTAGE_ENTITY_KIND_SYSTEM,
			Name:        app.Key,
			Namespace:   ns,
			YamlContent: buildSystemYAML(app.Key, app.Name, app.Description, ns, bs),
		})
	}

	return entities
}

func buildComponentYAML(name, ns string, bs *BackstageConfig) string {
	return fmt.Sprintf(`apiVersion: backstage.io/v1alpha1
kind: Component
metadata:
  name: %s
  namespace: %s
  title: "%s"
  description: "%s"
  annotations:%s
  labels:%s
  tags:%s
  links:%s
spec:
  type: service
  lifecycle: %s
  owner: %s
`, name, ns, bs.Description, bs.Description,
		mapToYAML("    ", bs.Annotations),
		mapToYAML("    ", bs.Labels),
		sliceToYAMLTags(bs.Tags),
		linksToYAML(bs.Links),
		bs.Lifecycle, bs.Owner)
}

func buildAPIYAML(name, ns, restPrefix string, bs *BackstageConfig) string {
	return fmt.Sprintf(`apiVersion: backstage.io/v1alpha1
kind: API
metadata:
  name: %s-api
  namespace: %s
  title: "%s API"
  description: "REST API for %s"
  annotations:%s
  tags:%s
spec:
  type: openapi
  lifecycle: %s
  owner: %s
  definition:
    $text: %s
`, name, ns, name, name,
		mapToYAML("    ", bs.Annotations),
		sliceToYAMLTags(bs.Tags),
		bs.Lifecycle, bs.Owner, restPrefix)
}

func buildSystemYAML(key, appName, desc, ns string, bs *BackstageConfig) string {
	title := appName
	if title == "" {
		title = key
	}
	d := desc
	if d == "" {
		d = "System: " + key
	}
	return fmt.Sprintf(`apiVersion: backstage.io/v1alpha1
kind: System
metadata:
  name: %s
  namespace: %s
  title: "%s"
  description: "%s"
  annotations:%s
  tags:%s
spec:
  owner: %s
`, key, ns, title, d,
		mapToYAML("    ", bs.Annotations),
		sliceToYAMLTags(bs.Tags),
		bs.Owner)
}

func mapToYAML(indent string, m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	var sb strings.Builder
	for k, v := range m {
		sb.WriteString(fmt.Sprintf("\n%s%s: %q", indent, k, v))
	}
	return sb.String()
}

func sliceToYAMLTags(tags []string) string {
	if len(tags) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, t := range tags {
		sb.WriteString(fmt.Sprintf("\n    - %s", t))
	}
	return sb.String()
}

func linksToYAML(links []BackstageLinkConfig) string {
	if len(links) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, l := range links {
		sb.WriteString(fmt.Sprintf("\n    - url: %s", l.URL))
		if l.Title != "" {
			sb.WriteString(fmt.Sprintf("\n      title: %q", l.Title))
		}
		if l.Icon != "" {
			sb.WriteString(fmt.Sprintf("\n      icon: %s", l.Icon))
		}
	}
	return sb.String()
}

func (r *registrar) ensureApplication(ctx context.Context, client *Client, app *Application) (*api.Application, error) {
	if existing, err := r.findApplicationByKey(ctx, client, app.Key); err != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}

	status := app.Status
	if status == api.ApplicationStatus_APPLICATION_STATUS_UNSPECIFIED {
		status = api.ApplicationStatus_APPLICATION_STATUS_ACTIVE
	}

	created, err := client.RegisterApplication(ctx, &api.Application{
		Key:         app.Key,
		Name:        app.Name,
		LabelKey:    app.LabelKey,
		Icon:        app.Icon,
		Description: app.Description,
		Status:      status,
		SortOrder:   app.SortOrder,
	})
	if err == nil {
		return created, nil
	}

	// A concurrent registrar may have created the application; fall back to a lookup.
	if existing, findErr := r.findApplicationByKey(ctx, client, app.Key); findErr != nil {
		return nil, err
	} else if existing != nil {
		return existing, nil
	}
	return nil, err
}

func (r *registrar) findApplicationByKey(ctx context.Context, client *Client, key string) (*api.Application, error) {
	apps, err := client.ListApplications(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if a.GetKey() == key {
			return a, nil
		}
	}
	return nil, nil
}

func (r *registrar) Deregister(ctx context.Context) error {
	if r.client == nil {
		return nil
	}
	_ = r.client.DeregisterService(ctx, r.serviceID)
	return r.client.Close()
}

func defaultRegistryAddr() string {
	if v := os.Getenv("REGISTRY_SERVICE_GRPC_ADDR"); v != "" {
		return v
	}
	// Backward compatibility: allow legacy GATEWAY_SERVICE_GRPC_ADDR to be used
	// when the new registry env var is not set.
	if v := os.Getenv("GATEWAY_SERVICE_GRPC_ADDR"); v != "" {
		return v
	}
	return "registry-service:8080"
}

func defaultGRPCHost(serviceName string) string {
	key := strings.ToUpper(strings.ReplaceAll(serviceName, "-", "_")) + "_GRPC_HOST"
	if v := os.Getenv(key); v != "" {
		return v
	}
	return serviceName + ":8080"
}

func defaultRESTPrefix(serviceName string) string {
	key := strings.ToUpper(strings.ReplaceAll(serviceName, "-", "_")) + "_REST_PREFIX"
	if v := os.Getenv(key); v != "" {
		return v
	}
	base := strings.TrimSuffix(serviceName, "-service")
	return "/api/" + base + "/v1"
}

func defaultRESTHost(serviceName string) string {
	key := strings.ToUpper(strings.ReplaceAll(serviceName, "-", "_")) + "_REST_HOST"
	if v := os.Getenv(key); v != "" {
		return v
	}
	return ""
}
