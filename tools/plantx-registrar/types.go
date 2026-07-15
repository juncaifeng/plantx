package main

import (
	registryapi "github.com/plantx/platform/registry-service/api"
	"github.com/plantx/kit/kit-go/gateway"
)

func toAppStatus(s string) registryapi.ApplicationStatus {
	if s == "" {
		return registryapi.ApplicationStatus_APPLICATION_STATUS_ACTIVE
	}
	switch s {
	case "ACTIVE":
		return registryapi.ApplicationStatus_APPLICATION_STATUS_ACTIVE
	case "OFFLINE":
		return registryapi.ApplicationStatus_APPLICATION_STATUS_OFFLINE
	default:
		return registryapi.ApplicationStatus_APPLICATION_STATUS_UNSPECIFIED
	}
}

func microAppToProto(m *gateway.MicroAppConfig) *registryapi.MicroApp {
	return &registryapi.MicroApp{
		Name:              m.Name,
		Route:             m.Route,
		BundleUrl:         m.BundleURL,
		MenuLabelKey:      m.MenuLabelKey,
		RequirePermission: m.RequirePermission,
		Upstream:          m.Upstream,
	}
}

func menuToProto(m *gateway.MenuConfig) *registryapi.Menu {
	return &registryapi.Menu{
		LabelKey:          m.LabelKey,
		Route:             m.Route,
		Icon:              m.Icon,
		ParentId:          m.ParentID,
		SortOrder:         m.SortOrder,
		MicroAppName:      m.MicroAppName,
		RequirePermission: m.RequirePermission,
		Status:            registryapi.ResourceStatus_RESOURCE_STATUS_ONLINE,
	}
}

func appConfigToProto(app gateway.ApplicationConfig) *registryapi.Application {
	return &registryapi.Application{
		Key:         app.Key,
		Name:        app.Name,
		LabelKey:    app.LabelKey,
		Icon:        app.Icon,
		Description: app.Description,
		Status:      toAppStatus(app.Status),
		SortOrder:   app.SortOrder,
	}
}
