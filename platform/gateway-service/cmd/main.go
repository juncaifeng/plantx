package main

import (
	"os"

	"github.com/plantx/kit/kit-go/bootstrap"
	"github.com/plantx/platform/gateway-service/api"
	"github.com/plantx/platform/gateway-service/internal/app"
	"github.com/plantx/platform/gateway-service/internal/infra/registry"
	grpcsrv "github.com/plantx/platform/gateway-service/internal/interfaces/grpc"
)

func main() {
	bootstrap.MustStart("gateway-service", bootstrap.Options{
		DisableDB:       true,
		DisableEventBus: true,

		ExtraAuthExcluded: []string{
			"/plantx.gateway.v1.GatewayService/RegisterService",
			"/plantx.gateway.v1.GatewayService/RegisterMicroApp",
			"/plantx.gateway.v1.GatewayService/ListServices",
			"/plantx.gateway.v1.GatewayService/ListMicroApps",
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			registryAddr := os.Getenv("REGISTRY_SERVICE_GRPC_ADDR")
			if registryAddr == "" {
				registryAddr = "registry-service:8080"
			}
			repository, err := registry.NewClient(registryAddr)
			if err != nil {
				return err
			}

			reg := app.NewRegistry(repository)
			handler := grpcsrv.NewHandler(reg)
			api.RegisterGatewayServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterGatewayServiceHandler)
		},
	})
}
