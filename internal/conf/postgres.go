package conf

import (
	"context"
	"fmt"
	"time"

	"github.com/fireflycore/go-micro/config"
	"github.com/fireflycore/gormx"
)

// NewPostgresConfig 从数据面 Store 读取当前生效的 Postgres 配置。
func NewPostgresConfig(utils *Utils, bootstrapConfig *BootstrapConfig, store config.Store) (*gormx.PostgresConfig, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dst, err := config.LoadStoreConfig[gormx.PostgresConfig](
		ctx,
		store,
		config.StoreParams{
			Key: config.Key{
				AppId: bootstrapConfig.App.Id,
				Env:   bootstrapConfig.App.Env,
				Group: "database",
				Key:   "postgres",
			},
			AppSecret:  []byte(bootstrapConfig.App.Secret),
			Compressor: utils.Compressor(),
			Encryptor:  utils.Encryptor(),
		},
	)
	if err != nil {
		return nil, fmt.Errorf("load database/postgres: %w", err)
	}

	return &dst, nil
}
