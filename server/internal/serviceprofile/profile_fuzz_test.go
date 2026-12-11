package serviceprofile

import (
	"bytes"
	"os"
	"testing"

	"eucli-deep-wiki-server/internal/config"
)

// FuzzServiceProfileLoad 用任意畸形画像内容驱动解析：绝不 panic；不合法的
// 内容必须明确报错、原文件一个字节不改，合法的内容只能读出合法端口与钥匙。
func FuzzServiceProfileLoad(f *testing.F) {
	const valid = `{"port": 12001, "key": "0123456789abcdef"}`
	seeds := [][]byte{
		[]byte(valid),
		[]byte(valid + "\n"),
		[]byte(`{"port": 12001, "key": "0123456789abcdef", "note": "平台保留字段"}`),
		append([]byte{0xEF, 0xBB, 0xBF}, []byte(valid)...),
		[]byte(valid[:len(valid)/2]),
		[]byte(""),
		[]byte("null"),
		[]byte("[]"),
		[]byte(`{"port": 0, "key": "0123456789abcdef"}`),
		[]byte(`{"port": 65536, "key": "0123456789abcdef"}`),
		[]byte(`{"port": "12001", "key": "0123456789abcdef"}`),
		[]byte(`{"port": 12001}`),
		[]byte(`{"key": "0123456789abcdef"}`),
		[]byte(`{"port": 12001, "key": ""}`),
		[]byte(`{"port": 12001, "key": "short"}`),
		[]byte(`{"port": 12001, "key": "0123456789abcdef "}`),
		[]byte(valid + " trailing"),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	dataDir := f.TempDir()
	f.Fuzz(func(t *testing.T, payload []byte) {
		path := Path(dataDir)
		if err := os.WriteFile(path, payload, 0o600); err != nil {
			t.Fatalf("写入画像: %v", err)
		}

		profile, err := Load(dataDir)
		if err != nil {
			before, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("读取画像: %v", readErr)
			}
			if _, ensureErr := Ensure(dataDir, Seed{Port: 9997, Key: propertySeedKey}); ensureErr == nil {
				t.Fatalf("Ensure() 接受了不合法的画像: %q", payload)
			}
			after, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatalf("读取画像: %v", readErr)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("不合法的画像被改写了: %q", payload)
			}
			return
		}

		if err := config.ValidatePort(profile.Port); err != nil {
			t.Fatalf("Load() 接受了非法端口 %d: %v", profile.Port, err)
		}
		if err := config.ValidateAPIKey(profile.Key); err != nil {
			t.Fatalf("Load() 接受了非法钥匙: %v", err)
		}

		ensured, err := Ensure(dataDir, Seed{Port: 9997, Key: propertySeedKey})
		if err != nil {
			t.Fatalf("Ensure() 拒绝合法画像: %v", err)
		}
		if ensured != profile {
			t.Fatalf("Ensure() = %#v, want 既有画像 %#v", ensured, profile)
		}
	})
}
