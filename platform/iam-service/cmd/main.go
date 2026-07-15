package main

import (
	"context"

	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/kit/kit-go/db"
	"github.com/plantx/platform/iam-service/api"
	"github.com/plantx/platform/iam-service/internal/app"
	"github.com/plantx/platform/iam-service/internal/domain"
	"github.com/plantx/platform/iam-service/internal/infra/migrate"
	"github.com/plantx/platform/iam-service/internal/infra/repo"
	grpcsrv "github.com/plantx/platform/iam-service/internal/interfaces/grpc"
)

func main() {
	bootstrap.MustStart("iam-service", bootstrap.Options{
		DisableEventBus: true,

		NewInMemoryRepo: func() any {
			return repo.NewInMemoryRepo()
		},
		NewRepo: func(d db.DB) (any, error) {
			return repo.NewPostgresRepo(d), nil
		},
		MigrateUp: func(ctx context.Context, d db.DB, migrationsDir string) error {
			return migrate.Up(ctx, d, migrationsDir)
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			iamApp := app.NewIAMService(deps.Repo.(domain.Repository))
			handler := grpcsrv.NewHandler(iamApp)
			api.RegisterIAMServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterIAMServiceHandler)
		},
	})
}
