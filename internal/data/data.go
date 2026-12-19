package data

import (
	"context"
	"fmt"
	"go-layout/internal/biz/repo"
	"go-layout/internal/conf"
	"go-layout/internal/data/entity"

	"github.com/fireflycore/go-consul"
	consulConfig "github.com/fireflycore/go-consul/config"
	"github.com/fireflycore/go-event-driven/natsx"
	"github.com/fireflycore/go-micro/config"
	microLogger "github.com/fireflycore/go-micro/logger"
	"github.com/fireflycore/go-micro/service"
	redisx "github.com/fireflycore/go-redis"
	"github.com/fireflycore/gormx"
	"github.com/fireflycore/gormx/logger"
	"github.com/fireflycore/gormx/tx"
	"github.com/hashicorp/consul/api"
	"github.com/nats-io/nats.go"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Data 保存仓储共享的连接。
type Data struct {
	root   *gorm.DB
	events *tx.Manager

	rdb *redis.Client
	nc  *nats.Conn // 未配置消息总线时为空。
}

// NewData 注入数据库、事务管理器、缓存和可选的消息连接。
func NewData(db *gorm.DB, events *tx.Manager, rdb *redis.Client, nc *nats.Conn) *Data {
	return &Data{
		root:   db,
		events: events,
		rdb:    rdb,
		nc:     nc,
	}
}

// DB 优先使用 ExecTx 传入的本地事务。事件上下文由 gormx 解析，其余请求使用默认连接。
func (d *Data) DB(ctx context.Context) *gorm.DB {
	if db, ok := ctx.Value(repo.TransactionContextKey{}).(*gorm.DB); ok {
		return db.WithContext(ctx)
	}
	db, err := d.events.DB(ctx)
	if err != nil {
		// 跨库或过期事务只返回错误，禁止回退到根连接。
		db = d.root.Session(&gorm.Session{Context: ctx, SkipDefaultTransaction: true})
		db.Statement.ConnPool = nil
		db.AddError(err)
	}
	return db
}

// NewPostgres 初始化当前服务使用的 PostgreSQL 连接，并保持自动迁移关闭。
func NewPostgres(bootstrap *conf.BootstrapConfig, cfg *gormx.PostgresConfig) (*gorm.DB, func(), error) {
	cfg.WithTables([]any{&entity.Demo{}})
	cfg.WithAutoMigrate(false)
	cfg.WithLoggerConsole(bootstrap.Logger.Console)
	cfg.WithSQLSpan(bootstrap.Telemetry.Traces)
	cfg.WithLogIdentityReader(readLogIdentity)

	postgres, err := gormx.NewPostgres(cfg)
	if err != nil {
		return nil, nil, err
	}
	pool, err := postgres.DB.DB()
	if err != nil {
		return nil, nil, err
	}
	if !bootstrap.Telemetry.Metrics {
		return postgres.DB, func() { _ = pool.Close() }, nil
	}

	metrics, err := gormx.RegisterPoolMetrics(pool, "primary")
	if err != nil {
		_ = pool.Close()
		return nil, nil, fmt.Errorf("register postgres pool metrics: %w", err)
	}
	return postgres.DB, func() {
		_ = metrics.Unregister()
		_ = pool.Close()
	}, nil
}

// NewTxManager 创建事件处理和业务仓储共用的事务管理器。
func NewTxManager(db *gorm.DB) (*tx.Manager, error) {
	return tx.NewManager(db)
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

// NewNATS 由 Wire 创建进程共享连接，装配失败或所有使用方退出后统一关闭。
func NewNATS(cfg *natsx.Config, log *microLogger.ServerLogger) (*nats.Conn, func(), error) {
	if cfg == nil {
		return nil, func() {}, nil
	}
	nc, err := natsx.New(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("connect messaging/nats: %w", err)
	}
	nc.SetErrorHandler(func(_ *nats.Conn, _ *nats.Subscription, err error) {
		log.Error("NATS asynchronous error", zap.Error(err))
	})
	return nc, nc.Close, nil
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
