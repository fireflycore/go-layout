package conf

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fireflycore/go-event-driven/natsx"
	"github.com/fireflycore/go-micro/config"
)

// NewNATSConfig 读取当前应用和环境的共享连接配置。未配置时允许服务不接入消息总线。
func NewNATSConfig(utils *Utils, bootstrap *BootstrapConfig, store config.Store) (*natsx.Config, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg, err := config.LoadStoreConfig[natsx.Config](ctx, store, config.StoreParams{
		Key: config.Key{
			AppId: bootstrap.App.Id,
			Env:   bootstrap.App.Env,
			Group: "messaging",
			Key:   "nats",
		},
		AppSecret:  []byte(bootstrap.App.Secret),
		Compressor: utils.Compressor(),
		Encryptor:  utils.Encryptor(),
	})
	if errors.Is(err, config.ErrResourceNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load messaging/nats: %w", err)
	}
	return &cfg, nil
}
