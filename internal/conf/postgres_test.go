package conf

import (
	"context"
	"errors"
	"testing"

	"github.com/fireflycore/go-micro/config"
	"github.com/fireflycore/go-utils/compress"
	"github.com/fireflycore/go-utils/crypto"
)

// postgresStore 记录启动期间读取的配置键，测试不连接 Consul。
type postgresStore struct {
	config.Store
	keys []config.Key
	raw  *config.Raw
	err  error
}

func (s *postgresStore) Get(_ context.Context, key config.Key) (*config.Raw, error) {
	s.keys = append(s.keys, key)
	return s.raw, s.err
}

func TestNewPostgresConfig(t *testing.T) {
	utils := NewConfigUtils(crypto.NewAESCrypto(), compress.NewZstd())
	bootstrap := &BootstrapConfig{}
	bootstrap.App.Id = "demo"
	bootstrap.App.Env = "test"
	bootstrap.App.Secret = "0123456789abcdef"

	payload, err := config.EncodePayload(
		[]byte(`{"address":"db.example:5432","database":"demo","max_open_connects":8}`),
		true, []byte(bootstrap.App.Secret), utils.Compressor(), utils.Encryptor(),
	)
	if err != nil {
		t.Fatal(err)
	}
	store := &postgresStore{
		raw: &config.Raw{
			Content:   []byte(payload),
			Encrypted: true,
		},
	}
	want := config.Key{
		AppId: "demo",
		Env:   "test",
		Group: "database",
		Key:   "postgres",
	}
	cfg, err := NewPostgresConfig(utils, bootstrap, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(store.keys) != 1 || store.keys[0] != want {
		t.Fatalf("unexpected configuration keys: %v", store.keys)
	}
	if cfg.Address != "db.example:5432" || cfg.Database != "demo" || cfg.MaxOpenConnects != 8 {
		t.Fatal("PostgreSQL configuration was not decoded correctly")
	}

	// 配置缺失时直接向启动方返回错误，不能改读其他数据库配置。
	store = &postgresStore{err: errors.New("missing configuration")}
	cfg, err = NewPostgresConfig(utils, bootstrap, store)
	if cfg != nil || !errors.Is(err, store.err) || len(store.keys) != 1 || store.keys[0] != want {
		t.Fatalf("unexpected configuration fallback: keys=%v err=%v", store.keys, err)
	}
}
