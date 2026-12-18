package conf

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/fireflycore/go-micro/config"
	"github.com/fireflycore/go-utils/compress"
	"github.com/fireflycore/go-utils/crypto"
)

// Utils 支持启动期本地配置读取和运行时远程配置解码。
type Utils struct {
	// crypto 为加密配置提供解密能力。
	crypto crypto.Crypto
	// compress 按配置载荷编码还原压缩内容。
	compress compress.Compress
}

// NewConfigUtils 创建配置辅助工具。
func NewConfigUtils(crypto crypto.Crypto, compress compress.Compress) *Utils {
	return &Utils{
		crypto:   crypto,
		compress: compress,
	}
}

// Encryptor 返回统一配置读取链路使用的加解密实现。
func (u *Utils) Encryptor() config.Encryptor {
	return u.crypto
}

// Compressor 返回统一配置读取链路使用的压缩实现。
func (u *Utils) Compressor() config.Compressor {
	return u.compress
}

// DecodePayload 按 go-micro/config 的统一规则还原远程配置内容。
func (u *Utils) DecodePayload(content string, encrypted bool, secret []byte, target any) error {
	return config.UnmarshalPayload(content, encrypted, secret, target, u.Compressor(), u.Encryptor(), nil)
}

// LoadJSONConfig 从工作目录下的 conf 读取本地配置。
func (u *Utils) LoadJSONConfig(name string, target any) error {
	file := filepath.Join("conf", name)
	// 先完整读取文件内容，保持启动阶段错误尽早暴露。
	b, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("failed to read config file %s: %w", file, err)
	}
	// 解析失败时保留原始文件路径，方便启动期快速定位问题。
	if err = json.Unmarshal(b, target); err != nil {
		return fmt.Errorf("failed to parse config file %s: %w", file, err)
	}
	return nil
}
