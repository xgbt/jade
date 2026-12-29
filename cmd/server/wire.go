//go:build wireinject
// +build wireinject

package main

import (
	"log/slog"

	"github.com/xgbt/jade/internal/agent"
	"github.com/xgbt/jade/internal/biz"
	"github.com/xgbt/jade/internal/conf"
	"github.com/xgbt/jade/internal/data"
	"github.com/xgbt/jade/internal/server"
	"github.com/xgbt/jade/internal/service"

	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
)

func wireApp(*conf.Server, *conf.Data, *conf.AI, *slog.Logger) (*kratos.App, func(), error) {
	panic(wire.Build(server.ProviderSet, data.ProviderSet, biz.ProviderSet, agent.ProviderSet, service.ProviderSet, newApp))
}
