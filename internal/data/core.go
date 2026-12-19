package data

import (
	"github.com/fireflycore/gormx/tx"
	"github.com/google/wire"
)

// ProviderSet 组装 data 层 provider。
var ProviderSet = wire.NewSet(
	NewData,
	NewNATS,
	NewConsul,
	NewRedis,
	NewPostgres,

	NewConfigRepo,
	NewConfigStore,
	NewConfigClient,

	NewTxManager,
	wire.Bind(new(tx.Transaction), new(*tx.Manager)),

	NewDemoRepo,
)
