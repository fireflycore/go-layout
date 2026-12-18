package data

import (
	"context"
	"go-layout/internal/conf"
	"go-layout/internal/data/entity"

	"github.com/fireflycore/go-consul"
	consulConfig "github.com/fireflycore/go-consul/config"
	"github.com/fireflycore/go-micro/config"
	"github.com/fireflycore/go-micro/service"
	redisx "github.com/fireflycore/go-redis"
	"github.com/fireflycore/gormx"
	"github.com/fireflycore/gormx/logger"
	"github.com/hashicorp/consul/api"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Data 保存仓储共享的连接。
type Data struct {
	db  *gorm.DB
	rdb *redis.Client
}

// NewData 注入数据库和缓存连接。
func NewData(db *gorm.DB, rdb *redis.Client) *Data {
	return &Data{
		db:  db,
		rdb: rdb,
	}
}

// NewPostgres 初始化当前服务使用的 PostgreSQL 连接，并保持自动迁移关闭。
func NewPostgres(bootstrap *conf.BootstrapConfig, cfg *gormx.PostgresConfig) (*gorm.DB, func(), error) {
	cfg.WithTables([]any{&entity.Demo{}})
	cfg.WithAutoMigrate(false)
	cfg.WithLoggerConsole(bootstrap.Logger.Console)
	cfg.WithLogIdentityReader(readLogIdentity)

	postgres, err := gormx.NewPostgres(cfg)
	if err != nil {
		return nil, nil, err
	}
	pool, err := postgres.DB.DB()
	if err != nil {
		return nil, nil, err
	}
	return postgres.DB, func() { _ = pool.Close() }, nil
}

// readLogIdentity 仅把框架可信投影适配为 ORM 原有五项身份，不读取 token/metadata。
func readLogIdentity(ctx context.Context) logger.LogIdentity {
	i := service.TrustedLogIdentity(ctx)
	return logger.LogIdentity{
		UserId:            i.UserId,
		AppId:             i.AppId,
		TenantId:          i.TenantId,
		ServiceAppId:      i.ServiceAppId,
		ServiceInstanceId: i.ServiceInstanceId,
	}
}

// NewRedis 创建当前服务使用的 Redis 客户端。
func NewRedis(cfg *redisx.Config) (*redis.Client, func(), error) {
	client, err := redisx.New(cfg)
	if err != nil {
		return nil, nil, err
	}
	return client, func() { _ = client.Close() }, nil
}

// NewConsul 创建服务共享的 Consul 客户端。
func NewConsul(cfg *consul.Config) (*api.Client, error) {
	return consul.New(cfg)
}

// NewConfigStore 将配置限定在当前服务命名空间下。
func NewConfigStore(client *api.Client, bootstrap *conf.BootstrapConfig) (config.Store, error) {
	namespace := config.WithNamespace(bootstrap.Service.Namespace + "/config")
	store, err := consulConfig.NewStore(client, nil, namespace)
	if err != nil {
		return nil, err
	}
	return store, nil
}

// NewConfigClient 创建 Consul 缓存客户端，未创建时由配置仓储直接读取 Store。
func NewConfigClient(store config.Store) config.Client {
	consulStore, ok := store.(*consulConfig.StoreInstance)
	if !ok || consulStore == nil {
		return nil
	}

	client, err := consulConfig.NewClient(consulStore)
	if err != nil {
		return nil
	}
	return client
}
