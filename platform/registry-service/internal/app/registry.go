package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/plantx/platform/registry-service/internal/domain"
	"go.temporal.io/sdk/client"
)

// Registry implements registry use cases.
type Registry struct {
	repo           domain.Repository
	temporalClient client.Client
}

// NewRegistry creates a new Registry application service.
func NewRegistry(repo domain.Repository, opts ...RegistryOption) *Registry {
	r := &Registry{repo: repo}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// RegistryOption configures Registry.
type RegistryOption func(*Registry)

// WithTemporalClient sets the Temporal client used to trigger lifecycle workflows.
func WithTemporalClient(c client.Client) RegistryOption {
	return func(r *Registry) {
		r.temporalClient = c
	}
}

// RegisterApplication registers a new application.
func (r *Registry) RegisterApplication(ctx context.Context, app *domain.Application) (*domain.Application, error) {
	return r.repo.RegisterApplication(ctx, app)
}

// ListApplications returns all applications.
func (r *Registry) ListApplications(ctx context.Context) ([]*domain.Application, error) {
	return r.repo.ListApplications(ctx)
}

// GetApplication returns an application by id.
func (r *Registry) GetApplication(ctx context.Context, id string) (*domain.Application, error) {
	return r.repo.GetApplication(ctx, id)
}

// UpdateApplication updates an application.
func (r *Registry) UpdateApplication(ctx context.Context, app *domain.Application) (*domain.Application, error) {
	return r.repo.UpdateApplication(ctx, app)
}

// DeleteApplication removes an application.
func (r *Registry) DeleteApplication(ctx context.Context, id string) error {
	return r.repo.DeleteApplication(ctx, id)
}

// GetApplicationMenus returns menus for an application.
func (r *Registry) GetApplicationMenus(ctx context.Context, applicationID string) ([]*domain.Menu, error) {
	return r.repo.GetApplicationMenus(ctx, applicationID)
}

// GetApplicationMicroApps returns micro-apps for an application.
func (r *Registry) GetApplicationMicroApps(ctx context.Context, applicationID string) ([]*domain.MicroApp, error) {
	return r.repo.GetApplicationMicroApps(ctx, applicationID)
}

// serviceLifecycleInput mirrors platform/temporal-worker/internal/workflows.ServiceLifecycleInput
// so we can start the workflow without importing the worker module.
type serviceLifecycleInput struct {
	ServiceName   string   `json:"serviceName"`
	Event         string   `json:"event"`
	MicroAppNames []string `json:"microAppNames"`
}

func microAppNames(svc *domain.Service) []string {
	names := make([]string, 0, len(svc.MicroApps))
	for _, m := range svc.MicroApps {
		names = append(names, m.Name)
	}
	return names
}

// RegisterService registers a backend service.
func (r *Registry) RegisterService(ctx context.Context, name, grpcHost, restPrefix, restHost, applicationID string) (*domain.Service, error) {
	svc, err := r.repo.RegisterService(ctx, name, grpcHost, restPrefix, restHost, applicationID)
	if err != nil {
		return nil, err
	}
	if r.temporalClient != nil {
		_, _ = r.temporalClient.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
			ID:        fmt.Sprintf("service-lifecycle-%s-registered", name),
			TaskQueue: "plantx-platform",
		}, "ServiceLifecycleWorkflow", serviceLifecycleInput{
			ServiceName:   name,
			Event:         "REGISTERED",
			MicroAppNames: microAppNames(svc),
		})
	}
	return svc, nil
}

// DeregisterService removes a service by id and cascades the offline status to
// related menus and micro-apps via the Temporal workflow.
func (r *Registry) DeregisterService(ctx context.Context, id string) error {
	svc, err := r.repo.GetService(ctx, id)
	if err != nil {
		return err
	}
	name := ""
	var names []string
	if svc != nil {
		name = svc.Name
		names = microAppNames(svc)
	}

	// Trigger the cascade workflow BEFORE deleting the service row so the worker
	// has a chance to act on registry state. The workflow receives the micro-app
	// names explicitly so it can still find related menus after the service is gone.
	if r.temporalClient != nil && name != "" {
		_, _ = r.temporalClient.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
			ID:        fmt.Sprintf("service-lifecycle-%s-deregistered", name),
			TaskQueue: "plantx-platform",
		}, "ServiceLifecycleWorkflow", serviceLifecycleInput{
			ServiceName:   name,
			Event:         "DEREGISTERED",
			MicroAppNames: names,
		})
	}

	return r.repo.DeregisterService(ctx, id)
}

// UpdateServiceStatus updates the lifecycle status of a service by name.
func (r *Registry) UpdateServiceStatus(ctx context.Context, name string, status domain.ResourceStatus) (*domain.Service, error) {
	return r.repo.UpdateServiceStatus(ctx, name, status)
}

// GetService returns a service by id.
func (r *Registry) GetService(ctx context.Context, id string) (*domain.Service, error) {
	return r.repo.GetService(ctx, id)
}

// ListServices returns all registered services.
func (r *Registry) ListServices(ctx context.Context) ([]*domain.Service, error) {
	return r.repo.ListServices(ctx)
}

// RegisterMicroApp registers a micro-app manifest.
func (r *Registry) RegisterMicroApp(ctx context.Context, serviceName string, microApp *domain.MicroApp) (*domain.MicroApp, error) {
	return r.repo.RegisterMicroApp(ctx, serviceName, microApp)
}

// ListMicroApps returns all registered micro-app manifests.
func (r *Registry) ListMicroApps(ctx context.Context) ([]*domain.MicroApp, error) {
	return r.repo.ListMicroApps(ctx)
}

// UpdateMicroApp updates a micro-app manifest.
func (r *Registry) UpdateMicroApp(ctx context.Context, name string, microApp *domain.MicroApp) (*domain.MicroApp, error) {
	return r.repo.UpdateMicroApp(ctx, name, microApp)
}

// DeleteMicroApp removes a micro-app manifest.
func (r *Registry) DeleteMicroApp(ctx context.Context, name string) error {
	return r.repo.DeleteMicroApp(ctx, name)
}

// CreateMenu creates a new menu item.
func (r *Registry) CreateMenu(ctx context.Context, menu *domain.Menu) (*domain.Menu, error) {
	return r.repo.CreateMenu(ctx, menu)
}

// ListMenus returns all menu items.
func (r *Registry) ListMenus(ctx context.Context) ([]*domain.Menu, error) {
	return r.repo.ListMenus(ctx)
}

// UpdateMenu updates a menu item.
func (r *Registry) UpdateMenu(ctx context.Context, menu *domain.Menu) (*domain.Menu, error) {
	return r.repo.UpdateMenu(ctx, menu)
}

// DeleteMenu removes a menu item.
func (r *Registry) DeleteMenu(ctx context.Context, id string) error {
	return r.repo.DeleteMenu(ctx, id)
}

// ReorderMenus updates sort order for menu items.
func (r *Registry) ReorderMenus(ctx context.Context, order map[string]int32) ([]*domain.Menu, error) {
	return r.repo.ReorderMenus(ctx, order)
}

// GetRoutePolicy returns the gateway route policy for a service.
func (r *Registry) GetRoutePolicy(ctx context.Context, serviceID string) (*domain.RoutePolicy, error) {
	return r.repo.GetRoutePolicy(ctx, serviceID)
}

// SetRoutePolicy updates the gateway route policy for a service.
func (r *Registry) SetRoutePolicy(ctx context.Context, serviceID string, policy *domain.RoutePolicy) (*domain.RoutePolicy, error) {
	return r.repo.SetRoutePolicy(ctx, serviceID, policy)
}

// SyncRoutes returns the full route manifest for the gateway.
func (r *Registry) SyncRoutes(ctx context.Context) ([]*domain.ServiceRoute, error) {
	services, err := r.repo.ListServices(ctx)
	if err != nil {
		return nil, err
	}

	routes := make([]*domain.ServiceRoute, 0, len(services))
	for _, svc := range services {
		upstreamHost := svc.RestHost
		if upstreamHost == "" {
			upstreamHost = svc.Name + ":8081"
		}
		routes = append(routes, &domain.ServiceRoute{
			ServiceID:    svc.ID,
			Name:         svc.Name,
			RestPrefix:   svc.RestPrefix,
			UpstreamHost: upstreamHost,
			Routes:       svc.Routes,
			Policy:       svc.Policy,
		})
	}
	return routes, nil
}

// RegisterBackstageEntities upserts multiple Backstage catalog entities for a service.
func (r *Registry) RegisterBackstageEntities(ctx context.Context, serviceName string, entities []*domain.BackstageEntity) (int32, error) {
	for _, entity := range entities {
		entity.ServiceName = serviceName
		if entity.Namespace == "" {
			entity.Namespace = "default"
		}
		if _, err := r.repo.UpsertBackstageEntity(ctx, entity); err != nil {
			return 0, fmt.Errorf("upsert backstage entity %s/%s: %w", entity.Kind, entity.Name, err)
		}
	}
	return int32(len(entities)), nil
}

// GetBackstageCatalogYAML aggregates all entities into a single Backstage catalog-info YAML document.
func (r *Registry) GetBackstageCatalogYAML(ctx context.Context) (string, error) {
	entities, err := r.repo.ListBackstageEntities(ctx)
	if err != nil {
		return "", err
	}
	if len(entities) == 0 {
		return "", nil
	}
	var sb strings.Builder
	for i, entity := range entities {
		if i > 0 {
			sb.WriteString("---\n")
		}
		sb.WriteString(entity.YAMLContent)
		if !strings.HasSuffix(entity.YAMLContent, "\n") {
			sb.WriteString("\n")
		}
	}
	return sb.String(), nil
}

// DashboardSummary holds aggregated counts for the dashboard overview.
type DashboardSummary struct {
	TotalServices      int32
	OnlineServices     int32
	OfflineServices    int32
	TotalMicroApps     int32
	TotalApplications  int32
	TotalMenus         int32
	TotalEntities      int32
	ComponentCount     int32
	APICount           int32
	SystemCount        int32
	ResourceCount      int32
	DomainCount        int32
}

// GetDashboard returns aggregated service/backstage statistics.
func (r *Registry) GetDashboard(ctx context.Context) ([]*domain.Service, *DashboardSummary, error) {
	services, err := r.repo.ListServices(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("list services: %w", err)
	}

	summary := &DashboardSummary{}
	for _, svc := range services {
		summary.TotalServices++
		switch svc.Status {
		case domain.ResourceStatusOnline:
			summary.OnlineServices++
		case domain.ResourceStatusOffline:
			summary.OfflineServices++
		}
		summary.TotalMicroApps += int32(len(svc.MicroApps))
	}

	apps, err := r.repo.ListApplications(ctx)
	if err == nil {
		summary.TotalApplications = int32(len(apps))
	}

	menus, err := r.repo.ListMenus(ctx)
	if err == nil {
		summary.TotalMenus = int32(len(menus))
	}

	entities, err := r.repo.ListBackstageEntities(ctx)
	if err == nil {
		summary.TotalEntities = int32(len(entities))
		for _, e := range entities {
			switch e.Kind {
			case domain.BackstageEntityKindComponent:
				summary.ComponentCount++
			case domain.BackstageEntityKindAPI:
				summary.APICount++
			case domain.BackstageEntityKindSystem:
				summary.SystemCount++
			case domain.BackstageEntityKindResource:
				summary.ResourceCount++
			case domain.BackstageEntityKindDomain:
				summary.DomainCount++
			}
		}
	}

	return services, summary, nil
}
