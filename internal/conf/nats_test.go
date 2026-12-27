package conf

import (
	"context"
	"errors"
	"testing"

	"github.com/fireflycore/go-micro/config"
	"github.com/fireflycore/go-utils/compress"
	"github.com/fireflycore/go-utils/crypto"
)

func TestNewNATSConfig(t *testing.T) {
	utils := NewConfigUtils(crypto.NewAESCrypto(), compress.NewZstd())
	bootstrap := &BootstrapConfig{}
	bootstrap.App.Id = "service"
	bootstrap.App.Env = "test"
	bootstrap.App.Secret = "0123456789abcdef"
	store := &postgresStore{err: config.ErrResourceNotFound}
	cfg, err := NewNATSConfig(utils, bootstrap, store)
	if err != nil || cfg != nil || len(store.keys) != 1 || store.keys[0] != (config.Key{
		AppId: "service",
		Env:   "test",
		Group: "messaging",
		Key:   "nats",
	}) {
		t.Fatalf("optional configuration: key=%+v err=%v", store.keys, err)
	}
	store.err = context.DeadlineExceeded
	if _, err := NewNATSConfig(utils, bootstrap, store); !errors.Is(err, store.err) {
		t.Fatalf("store error: %v", err)
	}

	raw := `{"address":"tls://nats:4222","username":"service","password":"test-password","tls":{"ca_cert":"ca.pem","client_cert":"service.pem","client_cert_key":"service-key.pem"}}`
	payload, err := config.EncodePayload([]byte(raw), true, []byte(bootstrap.App.Secret), utils.Compressor(), utils.Encryptor())
	if err != nil {
		t.Fatal(err)
	}
	store.err = nil
	store.raw = &config.Raw{
		Content:   []byte(payload),
		Encrypted: true,
	}
	cfg, err = NewNATSConfig(utils, bootstrap, store)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != "tls://nats:4222" || cfg.Username != "service" || cfg.Password != "test-password" ||
		cfg.Tls == nil || cfg.Tls.CaCert != "ca.pem" || cfg.Tls.ClientCert != "service.pem" || cfg.Tls.ClientCertKey != "service-key.pem" {
		t.Fatal("encrypted messaging/nats was not decoded correctly")
	}
	store.raw.Content = []byte("invalid")
	if _, err := NewNATSConfig(utils, bootstrap, store); err == nil {
		t.Fatal("malformed payload was ignored")
	}
}
