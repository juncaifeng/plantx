package main

import (
	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/services/test-service/api"
	"github.com/plantx/services/test-service/internal/app"
	grpcsrv "github.com/plantx/services/test-service/internal/interfaces/grpc"
)

func main() {
	bootstrap.MustStart("test-service", bootstrap.Options{
		DisableDB:             true,
		DisableEventBus:       true,
		DisableTenantResolver: true,

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			testApp := app.New()
			handler := grpcsrv.NewHandler(testApp)
			api.RegisterTestServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterTestServiceHandler)
		},
	})
}
