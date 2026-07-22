package main

import (
	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/kit/kit-go/db"
	"github.com/plantx/platform/registry-service/api"
	"github.com/plantx/platform/registry-service/internal/app"
	"github.com/plantx/platform/registry-service/internal/domain"
	"github.com/plantx/platform/registry-service/internal/infra/migrate"
	"github.com/plantx/platform/registry-service/internal/infra/repo"
	grpcsrv "github.com/plantx/platform/registry-service/internal/interfaces/grpc"
)

func main() {
	bootstrap.MustStart("registry-service", bootstrap.Options{
		EnvPrefix: "REGISTRY",
		DisableEventBus: true,

		NewInMemoryRepo: func() any {
			return repo.NewInMemoryRepo()
		},
		NewRepo: func(d db.DB) (any, error) {
			return repo.NewPostgresRepo(d), nil
		},
		MigrateUp: migrate.Up,

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			registryApp := app.NewRegistry(deps.Repo.(domain.Repository))
			handler := grpcsrv.NewHandler(registryApp)
			api.RegisterRegistryServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterRegistryServiceHandler)
		},
	})
}
