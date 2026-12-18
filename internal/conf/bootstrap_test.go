package conf

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/fireflycore/go-micro/sys"
	"github.com/fireflycore/go-utils/compress"
	"github.com/fireflycore/go-utils/crypto"
)

func TestLocalConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	utils := NewConfigUtils(crypto.NewAESCrypto(), compress.NewZstd())
	host := &sys.HostInfo{}
	if _, err := NewBootstrapConfig(utils, host); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing bootstrap: %v", err)
	}
	if err := os.Mkdir("conf", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("conf/consul.json", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewConsulConfig(utils); err == nil || !strings.Contains(err.Error(), "consul.json") {
		t.Fatalf("invalid consul configuration: %v", err)
	}
	for _, content := range []string{"{}", `{"app":{"id":"demo","env":"test","name":"demo","secret":"test","version":"v1"}}`} {
		if err := os.WriteFile("conf/bootstrap.json", []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewBootstrapConfig(utils, host); err == nil {
			t.Fatal("missing app or service was accepted")
		}
	}
	raw := `{"app":{"id":"demo","env":"test","name":"demo","secret":"test","version":"v1"},"service":{"name":"demo"},"sidecar_agent":{}}`
	if err := os.WriteFile("conf/bootstrap.json", []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := NewBootstrapConfig(utils, host)
	if err != nil || cfg.App.InstanceId == "" || cfg.Service.Namespace != "default" || cfg.SystemHostInfo != host {
		t.Fatalf("bootstrap failed: %v", err)
	}
}
