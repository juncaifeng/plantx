package main

import (
	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/kit/kit-go/db"
	"github.com/plantx/services/order/api"
	"github.com/plantx/services/order/internal/app"
	"github.com/plantx/services/order/internal/domain"
	"github.com/plantx/services/order/internal/infra/repo"
	grpcsrv "github.com/plantx/services/order/internal/interfaces/grpc"
)

func main() {
	bootstrap.MustStart("order-service", bootstrap.Options{
		NewInMemoryRepo: func() any {
			return repo.NewTenantRepo(repo.NewInMemoryRepo())
		},
		NewRepo: func(d db.DB) (any, error) {
			return repo.NewTenantRepo(repo.NewOrderRepo(d)), nil
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			orderApp := app.NewOrderService(deps.Repo.(domain.Repository))
			handler := grpcsrv.NewHandler(orderApp)
			api.RegisterOrderServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterOrderServiceHandler)
		},
	})
}
