package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// FuzzSettingsLoad 用任意畸形配置文件驱动解析：绝不 panic；不合法的 JSON
// 必须明确报错，解析成功的字段必须与文件内容完全一致（不补默认值、不丢字段）。
func FuzzSettingsLoad(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{"server": "http://127.0.0.1:9997", "apiKey": "0123456789abcdef"}`),
		[]byte(`{"server": "https://example.com"}`),
		[]byte(`{"apiKey": "中文钥匙-abcdef"}`),
		[]byte(`{"server": "http://127.0.0.1:9997", "apiKey": "0123456789abcdef", "extra": true}`),
		[]byte(`{}`),
		[]byte(`null`),
		[]byte(`[]`),
		[]byte(`{"server": 5}`),
		[]byte(`{"apiKey": 5}`),
		[]byte(`{"server": "http://127.0.0.1:9997"`),
		[]byte(``),
		append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{}`)...),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	dir := f.TempDir()
	path := filepath.Join(dir, FileName)
	f.Fuzz(func(t *testing.T, payload []byte) {
		if err := os.WriteFile(path, payload, 0o600); err != nil {
			t.Fatalf("写入配置: %v", err)
		}

		loaded, err := Load(path)
		if err != nil {
			return
		}
		if !json.Valid(payload) {
			t.Fatalf("Load() 接受了不合法的 JSON: %q", payload)
		}

		// 开工校验可以失败，但绝不能 panic。
		_ = loaded.EnsureReady()

		var raw map[string]any
		if json.Unmarshal(payload, &raw) != nil {
			return
		}
		if server, ok := raw["server"].(string); ok && loaded.Server != server {
			t.Fatalf("server = %q, want %q", loaded.Server, server)
		}
		if apiKey, ok := raw["apiKey"].(string); ok && loaded.APIKey != apiKey {
			t.Fatalf("apiKey = %q, want 文件里的值", loaded.APIKey)
		}
	})
}
