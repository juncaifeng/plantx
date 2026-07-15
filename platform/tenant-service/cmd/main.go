package main

import (
	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/platform/tenant-service/api"
	"github.com/plantx/platform/tenant-service/internal/app"
	"github.com/plantx/platform/tenant-service/internal/domain"
	"github.com/plantx/platform/tenant-service/internal/infra/repo"
	grpcsrv "github.com/plantx/platform/tenant-service/internal/interfaces/grpc"
)

func main() {
	bootstrap.MustStart("tenant-service", bootstrap.Options{
		DisableDB:       true,
		DisableEventBus: true,

		NewInMemoryRepo: func() any {
			return repo.NewInMemoryRepo()
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			tenantApp := app.NewTenantService(deps.Repo.(domain.Repository))
			handler := grpcsrv.NewHandler(tenantApp)
			api.RegisterTenantServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterTenantServiceHandler)
		},
	})
}
