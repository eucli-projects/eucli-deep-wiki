package serviceprofile

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"eucli-deep-wiki-server/internal/config"
	"eucli-deep-wiki-server/internal/propertytest"
)

const propertySeedKey = "0123456789abcdef"

// propertyKeyRunes 是不含任何空白的钥匙字符集：中文、符号与字母数字都合法。
var propertyKeyRunes = []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.~!@#$%^&*()+=中文钥匙口令")

// TestPropertyProfileSerializationRoundTrip 覆盖任意合法端口与合法钥匙的
// 序列化/反序列化往返：落盘再读回必须与原值完全一致，且 Ensure 不得改写。
func TestPropertyProfileSerializationRoundTrip(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 40 {
		profile := Profile{
			Port: 1 + rnd.IntN(65535),
			Key:  propertyProfileKey(rnd),
		}

		dataDir := filepath.Join(t.TempDir(), "data")
		if err := write(dataDir, profile); err != nil {
			t.Fatalf("write(%d, key) error = %v", profile.Port, err)
		}

		loaded, err := Load(dataDir)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if loaded != profile {
			t.Fatalf("往返结果 = %#v, want %#v", loaded, profile)
		}

		ensured, err := Ensure(dataDir, Seed{Port: 9997, Key: propertySeedKey})
		if err != nil {
			t.Fatalf("Ensure() error = %v", err)
		}
		if ensured != profile {
			t.Fatalf("Ensure() 改写了既有画像: %#v, want %#v", ensured, profile)
		}
	}
}

// TestPropertyProfileToleratesRandomExtraFields 覆盖带随机扩展字段的画像：
// 平台保留字段不影响 port/key 的读取，且 Ensure 一个字节都不改。
func TestPropertyProfileToleratesRandomExtraFields(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for iteration := range 40 {
		port := 1 + rnd.IntN(65535)
		key := propertyProfileKey(rnd)

		document := map[string]any{
			"port": port,
			"key":  key,
		}
		for extra := range 1 + rnd.IntN(4) {
			name := fmt.Sprintf("platform_%d_%d", iteration, extra)
			switch rnd.IntN(4) {
			case 0:
				document[name] = propertyProfileKey(rnd)
			case 1:
				document[name] = rnd.IntN(1 << 20)
			case 2:
				document[name] = rnd.IntN(2) == 0
			default:
				document[name] = []string{propertyProfileKey(rnd), propertyProfileKey(rnd)}
			}
		}

		payload, err := json.MarshalIndent(document, "", "  ")
		if err != nil {
			t.Fatalf("marshal 画像: %v", err)
		}
		payload = append(payload, '\n')

		dataDir := t.TempDir()
		path := propertyWriteProfilePayload(t, dataDir, payload)

		loaded, err := Load(dataDir)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if want := (Profile{Port: port, Key: key}); loaded != want {
			t.Fatalf("扩展字段画像 = %#v, want %#v", loaded, want)
		}

		if _, err := Ensure(dataDir, Seed{Port: 9997, Key: propertySeedKey}); err != nil {
			t.Fatalf("Ensure() error = %v", err)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取画像: %v", err)
		}
		if !bytes.Equal(payload, after) {
			t.Fatalf("既有画像被改写:\n%s", after)
		}
	}
}

func propertyProfileKey(rnd *rand.Rand) string {
	length := config.MinAPIKeyLength + rnd.IntN(33)
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = propertyKeyRunes[rnd.IntN(len(propertyKeyRunes))]
	}
	return string(runes)
}

func propertyWriteProfilePayload(tb testing.TB, dataDir string, payload []byte) string {
	tb.Helper()

	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		tb.Fatalf("创建数据目录: %v", err)
	}
	path := Path(dataDir)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		tb.Fatalf("写入画像: %v", err)
	}
	return path
}
