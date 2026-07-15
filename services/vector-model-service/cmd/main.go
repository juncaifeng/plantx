package main

import (
	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/kit/kit-go/db"
	"github.com/plantx/services/vector-model-service/api"
	"github.com/plantx/services/vector-model-service/internal/app"
	"github.com/plantx/services/vector-model-service/internal/domain"
	"github.com/plantx/services/vector-model-service/internal/infra/migrate"
	"github.com/plantx/services/vector-model-service/internal/infra/provider/openai"
	"github.com/plantx/services/vector-model-service/internal/infra/repo"
	grpcsrv "github.com/plantx/services/vector-model-service/internal/interfaces/grpc"
)

func main() {
	providers := map[domain.ProviderType]domain.EmbeddingProvider{
		domain.ProviderOpenAICompatible: openai.New(),
	}

	bootstrap.MustStart("vector-model-service", bootstrap.Options{
		MigrateUp: migrate.Up,
		NewRepo: func(d db.DB) (any, error) {
			return repo.NewPostgresRepo(d), nil
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			modelRepo := deps.Repo.(domain.Repository)
			svc := app.NewVectorModelService(modelRepo, providers)
			handler := grpcsrv.NewHandler(svc)
			api.RegisterVectorModelServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterVectorModelServiceHandler)
		},
	})
}
