package data

import (
	"context"
	"go-layout/internal/biz/repo"
	"go-layout/internal/conf"

	microConfig "github.com/fireflycore/go-micro/config"
)

// configRepo 读取当前服务环境中的原始配置，由调用方按目标类型解码。
type configRepo struct {
	// store 在缓存客户端不可用时直接读取配置。
	store microConfig.Store
	// client 优先复用共享缓存，未装配时为空。
	client microConfig.Client
	// confUtils 供需要解码的配置方法使用，读取原文时无需调用。
	confUtils *conf.Utils
	// bootstrapConfig 提供固定的运行环境，避免调用方跨环境读取。
	bootstrapConfig *conf.BootstrapConfig
}

// NewConfigRepo 创建当前服务使用的运行时配置读取仓库。
//
// 这里优先复用 `go-consul/config.Client`：
// - 把本地 cache 统一下沉到基础库；
// - 避免业务侧继续维护额外 `sync.Map`；
// - 让后续 watch / TTL 策略继续留在基础库演进。
func NewConfigRepo(store microConfig.Store, client microConfig.Client, confUtils *conf.Utils, bootstrapConfig *conf.BootstrapConfig) repo.ConfigRepo {
	return &configRepo{
		store:           store,
		client:          client,
		confUtils:       confUtils,
		bootstrapConfig: bootstrapConfig,
	}
}

// loadRaw 优先通过 Client.Get 读取配置；无客户端时退回 Store.Get。
func (c *configRepo) loadRaw(ctx context.Context, key microConfig.Key) (*microConfig.Raw, error) {
	if c.client != nil {
		return c.client.Get(ctx, key)
	}

	return c.store.Get(ctx, key)
}

// GetConfig 读取指定配置键的原始 payload。
func (r *configRepo) GetConfig(ctx context.Context, appId, group, key string) (*microConfig.Raw, error) {
	// 配置环境固定使用当前服务运行环境，调用方只选择 app/group/key。
	k := microConfig.Key{
		AppId: appId,
		Env:   r.bootstrapConfig.App.Env,
		Group: group,
		Key:   key,
	}

	raw, err := r.loadRaw(ctx, k)
	if err != nil {
		return nil, err
	}

	return raw, nil
}
