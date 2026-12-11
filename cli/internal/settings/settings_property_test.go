package settings

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"

	"eucli-dw/internal/propertytest"
)

// TestPropertySettingsSaveLoadRoundTrip 覆盖任意合法连接配置的保存与读取：
// 往返结果必须与原值完全一致，并且能直接通过开工校验。
func TestPropertySettingsSaveLoadRoundTrip(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 60 {
		original := &Settings{
			Server: propertyClientServer(rnd),
			APIKey: propertyClientKey(rnd),
		}

		path := filepath.Join(t.TempDir(), "nested", FileName)
		if err := original.Save(path); err != nil {
			t.Fatalf("Save() error = %v", err)
		}

		loaded, err := Load(path)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if *loaded != *original {
			t.Fatalf("往返结果 = %#v, want %#v", loaded, original)
		}
		if err := loaded.EnsureReady(); err != nil {
			t.Fatalf("合法配置无法开工: %v", err)
		}
	}
}

// TestPropertyValidateServerAcceptsOnlyHTTP 覆盖任意协议与宿主组合：
// 只接受带宿主的 http/https 地址，其余一律明确拒绝。
func TestPropertyValidateServerAcceptsOnlyHTTP(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	schemes := []string{"http", "https", "ftp", "file", "ssh", ""}
	for range 200 {
		scheme := schemes[rnd.IntN(len(schemes))]
		server := fmt.Sprintf("%s://%s", scheme, propertyClientHost(rnd))

		err := ValidateServer(server)
		if scheme == "http" || scheme == "https" {
			if err != nil {
				t.Fatalf("ValidateServer(%q) error = %v, want 合法", server, err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("ValidateServer(%q) error = nil, want 拒绝非 http(s) 协议", server)
		}
	}

	for _, server := range []string{"http://", "https://", "http:///path", "", "   "} {
		if err := ValidateServer(server); err == nil {
			t.Fatalf("ValidateServer(%q) error = nil, want 拒绝", server)
		}
	}
}

// TestPropertyValidateAPIKeyCoversWhitespace 覆盖任意空白位置：钥匙不允许
// 任何空白字符，也不允许首尾空白。
func TestPropertyValidateAPIKeyCoversWhitespace(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	spaces := []string{" ", "\t", "\r", "\n", "  "}
	for range 200 {
		base := propertyClientKey(rnd)
		space := spaces[rnd.IntN(len(spaces))]
		switch rnd.IntN(3) {
		case 0:
			if err := ValidateAPIKey(space + base); err == nil {
				t.Fatalf("ValidateAPIKey(%q) error = nil, want 拒绝首部空白", space+base)
			}
		case 1:
			if err := ValidateAPIKey(base + space); err == nil {
				t.Fatalf("ValidateAPIKey(%q) error = nil, want 拒绝尾部空白", base+space)
			}
		default:
			if err := ValidateAPIKey(base + space + base); err == nil {
				t.Fatalf("ValidateAPIKey(%q) error = nil, want 拒绝中间空白", base+space+base)
			}
		}
	}
}

func propertyClientServer(rnd *rand.Rand) string {
	scheme := []string{"http", "https"}[rnd.IntN(2)]
	if rnd.IntN(2) == 0 {
		return fmt.Sprintf("%s://%s:%d", scheme, propertyClientHost(rnd), 1+rnd.IntN(65535))
	}
	return fmt.Sprintf("%s://%s", scheme, propertyClientHost(rnd))
}

func propertyClientHost(rnd *rand.Rand) string {
	return fmt.Sprintf("%s%d.example.com", propertyClientAlnum(rnd, 6), rnd.IntN(1000))
}

func propertyClientKey(rnd *rand.Rand) string {
	const alphabet = "abcXYZ0123中文密钥-_.~!@#$%^&*()+="
	length := 1 + rnd.IntN(64)
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = rune(alphabet[rnd.IntN(len(alphabet))])
	}
	return string(runes)
}

func propertyClientAlnum(rnd *rand.Rand, length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = rune(alphabet[rnd.IntN(len(alphabet))])
	}
	return string(runes)
}
