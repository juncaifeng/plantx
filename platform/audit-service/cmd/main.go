package main

import (
	"os"

	"github.com/plantx/kit/kit-go/bootstrap"
	kitlog "github.com/plantx/kit/kit-go/log"
	"github.com/plantx/kit/kit-go/server"
	"github.com/plantx/platform/audit-service/api"
	"github.com/plantx/platform/audit-service/internal/app"
	"github.com/plantx/platform/audit-service/internal/domain"
	auditevent "github.com/plantx/platform/audit-service/internal/event"
	"github.com/plantx/platform/audit-service/internal/infra/repo"
	grpcsrv "github.com/plantx/platform/audit-service/internal/interfaces/grpc"
)

func main() {
	var auditApp *app.AuditService

	bootstrap.MustStart("audit-service", bootstrap.Options{
		DisableDB:   true,
		DisableAuth: true,

		NewInMemoryRepo: func() any {
			return repo.NewInMemoryRepo()
		},

		Register: func(r *bootstrap.Registrar, deps *bootstrap.Deps) error {
			auditApp = app.NewAuditService(deps.Repo.(domain.Repository))
			handler := grpcsrv.NewHandler(auditApp)
			api.RegisterAuditServiceServer(r.GRPC(), handler)
			return r.RegisterGateway(api.RegisterAuditServiceHandler)
		},

		OnReady: func(_ *server.Server, deps *bootstrap.Deps) {
			sub := auditevent.NewSubscriber(auditApp)
			if err := deps.EventBus.Subscribe("audit.events", sub.Handle); err != nil {
				deps.Logger.Error("failed to subscribe to audit events", kitlog.F("error", err))
				os.Exit(1)
			}
		},
	})
}
