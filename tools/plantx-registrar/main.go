package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	registryapi "github.com/plantx/platform/registry-service/api"
	"github.com/plantx/kit/kit-go/gateway"
)

var (
	configPath    = flag.String("config", "/etc/plantx/service.yaml", "Path to service.yaml config")
	healthURL     = flag.String("health-url", "", "HTTP health check URL (e.g. http://localhost:8081/healthz). If empty, skips health check")
	healthTimeout = flag.Duration("health-timeout", 60*time.Second, "Max time to wait for health check to pass")
	heartbeatIntv = flag.Duration("heartbeat", 30*time.Second, "Heartbeat interval for re-registration")
)

func main() {
	flag.Parse()

	log.SetFlags(log.LstdFlags | log.Lshortfile)
	log.Printf("plantx-registrar starting, config=%s", *configPath)

	cfg, err := gateway.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	log.Printf("loaded config for service: %s", cfg.Service.Name)

	if cfg.Service.RegistryAddr == "" {
		cfg.Service.RegistryAddr = defaultRegistryAddr()
	}
	if cfg.Service.IAMAddr == "" {
		cfg.Service.IAMAddr = defaultIAMAddr()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	if *healthURL != "" {
		if err := waitForHealth(ctx, *healthURL, *healthTimeout); err != nil {
			log.Fatalf("health check failed: %v", err)
		}
		log.Printf("service health check passed")
	} else {
		log.Printf("no health-url specified, skipping health check")
	}

	reg := &registrar{cfg: cfg}

	if err := reg.register(ctx); err != nil {
		log.Fatalf("initial registration failed: %v", err)
	}
	log.Printf("service registered successfully")

	syncPermissionsAndRoles(ctx, cfg)

	errCh := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(*heartbeatIntv)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := reg.heartbeat(ctx); err != nil {
					log.Printf("heartbeat failed: %v", err)
				} else {
					log.Printf("heartbeat ok")
				}
			}
		}
	}()

	select {
	case sig := <-sigCh:
		log.Printf("received signal %v, deregistering...", sig)
	case err := <-errCh:
		log.Printf("error: %v, shutting down", err)
	}

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := reg.deregister(shutdownCtx); err != nil {
		log.Printf("deregister warning: %v", err)
	} else {
		log.Printf("service deregistered")
	}
}

type registrar struct {
	cfg           *gateway.Config
	client        *gateway.Client
	serviceID     string
	applicationID string
	appKey        string
}

func (r *registrar) register(ctx context.Context) error {
	client, err := gateway.NewClient(r.cfg.Service.RegistryAddr, gateway.WithServiceToken(os.Getenv("IAM_SERVICE_TOKEN")))
	if err != nil {
		return fmt.Errorf("connect to registry: %w", err)
	}
	r.client = client

	if r.cfg.Application.Key != "" {
		app, err := r.ensureApplication(ctx, client, r.cfg.Application)
		if err != nil {
			_ = client.Close()
			return fmt.Errorf("ensure application: %w", err)
		}
		r.applicationID = app.GetId()
		r.appKey = app.GetKey()
		log.Printf("application ensured: %s (id=%s)", app.GetKey(), app.GetId())
	}

	svc, err := client.RegisterService(ctx,
		r.cfg.Service.Name,
		r.cfg.Service.GRPCHost,
		r.cfg.Service.RESTPrefix,
		r.cfg.Service.RESTHost,
		r.applicationID,
		r.appKey,
	)
	if err != nil {
		_ = client.Close()
		return fmt.Errorf("register service: %w", err)
	}
	r.serviceID = svc.GetId()
	log.Printf("service registered: %s (id=%s)", r.cfg.Service.Name, svc.GetId())

	for _, m := range r.cfg.MicroApps {
		if _, err := client.RegisterMicroApp(ctx, r.cfg.Service.Name, microAppToProto(&m), r.applicationID, r.appKey); err != nil {
			_ = client.Close()
			return fmt.Errorf("register micro-app %s: %w", m.Name, err)
		}
		log.Printf("micro-app registered: %s", m.Name)
	}

	menuIDs := make(map[string]string)
	for _, m := range r.cfg.FlatMenus() {
		pb := menuToProto(&m)
		if pb.GetParentId() == "" && m.ParentLabelKey != "" {
			if parentID, ok := menuIDs[m.ParentLabelKey]; ok {
				pb.ParentId = parentID
			}
		}
		created, err := client.RegisterMenu(ctx, pb, r.applicationID, r.appKey)
		if err != nil {
			_ = client.Close()
			return fmt.Errorf("register menu %s: %w", m.LabelKey, err)
		}
		if m.LabelKey != "" {
			menuIDs[m.LabelKey] = created.GetId()
		}
		log.Printf("menu registered: %s", m.LabelKey)
	}

	if err := r.registerBackstageEntities(ctx, client); err != nil {
		log.Printf("warning: register backstage entities: %v", err)
	}

	return nil
}

func (r *registrar) heartbeat(ctx context.Context) error {
	if r.client == nil {
		return fmt.Errorf("not registered")
	}
	svc, err := r.client.RegisterService(ctx,
		r.cfg.Service.Name,
		r.cfg.Service.GRPCHost,
		r.cfg.Service.RESTPrefix,
		r.cfg.Service.RESTHost,
		r.applicationID,
		r.appKey,
	)
	if err != nil {
		return fmt.Errorf("heartbeat register: %w", err)
	}
	if r.serviceID == "" {
		r.serviceID = svc.GetId()
	}

	for _, m := range r.cfg.MicroApps {
		if _, err := r.client.RegisterMicroApp(ctx, r.cfg.Service.Name, microAppToProto(&m), r.applicationID, r.appKey); err != nil {
			return fmt.Errorf("heartbeat micro-app %s: %w", m.Name, err)
		}
	}

	menuIDs := make(map[string]string)
	for _, m := range r.cfg.FlatMenus() {
		pb := menuToProto(&m)
		if pb.GetParentId() == "" && m.ParentLabelKey != "" {
			if parentID, ok := menuIDs[m.ParentLabelKey]; ok {
				pb.ParentId = parentID
			}
		}
		created, err := r.client.RegisterMenu(ctx, pb, r.applicationID, r.appKey)
		if err != nil {
			return fmt.Errorf("heartbeat menu %s: %w", m.LabelKey, err)
		}
		if m.LabelKey != "" {
			menuIDs[m.LabelKey] = created.GetId()
		}
	}

	return nil
}

func (r *registrar) deregister(ctx context.Context) error {
	if r.client == nil {
		return nil
	}
	if r.serviceID != "" {
		if err := r.client.DeregisterService(ctx, r.serviceID); err != nil {
			return fmt.Errorf("deregister service: %w", err)
		}
	}
	return r.client.Close()
}

func (r *registrar) registerBackstageEntities(ctx context.Context, client *gateway.Client) error {
	// Build a minimal Application reference for BuildBackstageEntities.
	var app *gateway.Application
	if r.cfg.Application.Key != "" {
		app = &gateway.Application{
			Key:         r.cfg.Application.Key,
			Name:        r.cfg.Application.Name,
			Description: r.cfg.Application.Description,
		}
	}

	entities := gateway.BuildBackstageEntities(
		r.cfg.Service.Name,
		r.cfg.Service.RESTPrefix,
		app,
		&r.cfg.Backstage,
	)
	if len(entities) == 0 {
		return nil
	}
	if _, err := client.RegisterBackstageEntities(ctx, r.cfg.Service.Name, entities); err != nil {
		return fmt.Errorf("register backstage entities: %w", err)
	}
	log.Printf("backstage entities registered: %d", len(entities))
	return nil
}

func (r *registrar) ensureApplication(ctx context.Context, client *gateway.Client, app gateway.ApplicationConfig) (*registryapi.Application, error) {
	apps, err := client.ListApplications(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range apps {
		if a.GetKey() == app.Key {
			return a, nil
		}
	}

	created, err := client.RegisterApplication(ctx, appConfigToProto(app))
	if err != nil {
		apps2, err2 := client.ListApplications(ctx)
		if err2 != nil {
			return nil, err
		}
		for _, a := range apps2 {
			if a.GetKey() == app.Key {
				return a, nil
			}
		}
		return nil, err
	}
	return created, nil
}

func waitForHealth(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := &http.Client{Timeout: 5 * time.Second}
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for health check: %w", ctx.Err())
		default:
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return nil
			}
			log.Printf("health check returned %d, retrying...", resp.StatusCode)
		} else {
			log.Printf("health check error: %v, retrying...", err)
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for health check: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
	}
}

func syncPermissionsAndRoles(ctx context.Context, cfg *gateway.Config) {
	iamAddr := cfg.Service.IAMAddr
	if iamAddr == "" {
		return
	}

	if len(cfg.Permissions) > 0 {
		client := gateway.NewIAMClient(iamAddr)
		perms := make([]gateway.Permission, len(cfg.Permissions))
		for i, p := range cfg.Permissions {
			perms[i] = gateway.Permission{
				Name:        p.Name,
				Resource:    p.Resource,
				Operation:   p.Operation,
				Description: p.Description,
			}
		}
		reqPerms := collectRequired(cfg)
		if err := client.SyncPermissions(ctx, perms); err != nil {
			log.Printf("warning: sync permissions failed: %v", err)
		} else {
			log.Printf("permissions synced: %d", len(perms))
		}
		if err := client.ValidatePermissions(ctx, perms, reqPerms); err != nil {
			log.Printf("warning: validate permissions: %v", err)
		}
	}

	if len(cfg.DefaultRoles) > 0 {
		client := gateway.NewIAMClient(iamAddr)
		for _, r := range cfg.DefaultRoles {
			if err := client.SyncRole(ctx, cfg.Service.Name, r.Name, r.Description, r.Permissions); err != nil {
				log.Printf("warning: sync role %s: %v", r.Name, err)
			} else {
				log.Printf("role synced: %s:%s", cfg.Service.Name, r.Name)
			}
		}
	}
}

func collectRequired(cfg *gateway.Config) []string {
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
	var walk func(nodes []gateway.MenuNodeConfig)
	walk = func(nodes []gateway.MenuNodeConfig) {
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

func defaultRegistryAddr() string {
	if v := os.Getenv("REGISTRY_SERVICE_GRPC_ADDR"); v != "" {
		return v
	}
	return "registry-service:8080"
}

func defaultIAMAddr() string {
	if v := os.Getenv("IAM_SERVICE_ADDR"); v != "" {
		return v
	}
	return "iam-service:8081"
}
