package config

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzConfigLoad 用任意畸形 JSON 驱动配置解析：绝不 panic；解析成功的结果
// 必须满足全部校验口径，显式写错的端口与钥匙不可能被悄悄换成默认值。
func FuzzConfigLoad(f *testing.F) {
	seeds := [][]byte{
		[]byte(`{}`),
		[]byte(`{"apiKeys": ["0123456789abcdef"]}`),
		[]byte(`{"httpAddress": ":9997", "apiKeys": ["0123456789abcdef"]}`),
		[]byte(`{"httpAddress": "127.0.0.1:0", "apiKeys": ["0123456789abcdef"]}`),
		[]byte(`{"httpAddress": "127.0.0.1:65536"}`),
		[]byte(`{"httpAddress": "127.0.0.1:not-a-port"}`),
		[]byte(`{"apiKeys": ["short"]}`),
		[]byte(`{"apiKeys": ["0123456789abcdef", "0123456789abcdef"]}`),
		[]byte(`{"apiKeys": ["0123456789abcde f"]}`),
		[]byte(`{"apiKeys": [""]}`),
		[]byte(`{"syncInterval": "0s"}`),
		[]byte(`{"syncInterval": "-1s"}`),
		[]byte(`{"syncInterval": "soon"}`),
		[]byte(`{"gitCommandTimeout": "soon"}`),
		[]byte(`{"defaultHistory": "partial"}`),
		[]byte(`{"dataRoot": "../outside"}`),
		[]byte(`{"repositoryRoot": "nested/root"}`),
		[]byte(`{"repositoryIndex": "../index.json"}`),
		[]byte(`{"maxParallelSyncs": "many"}`),
		[]byte(`{"unknown": 1}`),
		[]byte(`[1, 2, 3]`),
		[]byte(`null`),
		[]byte(`{"apiKeys": ["0123456789abcdef"]`),
		append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"apiKeys": ["0123456789abcdef"]}`)...),
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	dir := f.TempDir()
	path := filepath.Join(dir, "config.json")
	f.Fuzz(func(t *testing.T, payload []byte) {
		if err := os.WriteFile(path, payload, 0o600); err != nil {
			t.Fatalf("写入配置: %v", err)
		}

		cfg, err := Load(path)
		if err != nil {
			return
		}
		propertyAssertConfigValid(t, cfg)
	})
}

// propertyAssertConfigValid 是配置校验口径的独立复述：Load 成功即代表这些
// 不变量全部成立；任何一条不成立都说明非法输入被静默接受了。
func propertyAssertConfigValid(t *testing.T, cfg *Config) {
	t.Helper()

	if cfg.SyncIntervalDuration <= 0 {
		t.Fatalf("SyncIntervalDuration = %v, want > 0", cfg.SyncIntervalDuration)
	}
	if cfg.GitCommandTimeoutDuration <= 0 {
		t.Fatalf("GitCommandTimeoutDuration = %v, want > 0", cfg.GitCommandTimeoutDuration)
	}
	if cfg.MaxParallelSyncs <= 0 {
		t.Fatalf("MaxParallelSyncs = %d, want > 0", cfg.MaxParallelSyncs)
	}
	if cfg.GCThresholdMB <= 0 || cfg.GCGrowthMB <= 0 || cfg.SizeLimitMB <= 0 {
		t.Fatalf("体积阈值必须为正: %#v", cfg)
	}
	if cfg.DefaultHistory != HistoryShallow && cfg.DefaultHistory != HistoryFull {
		t.Fatalf("DefaultHistory = %q", cfg.DefaultHistory)
	}

	if filepath.IsAbs(cfg.DataRoot) {
		if cfg.DataRoot == "" {
			t.Fatal("DataRoot 为空却被接受")
		}
	} else if err := validateLocalName(cfg.DataRoot, "dataRoot"); err != nil {
		t.Fatalf("DataRoot 不合法却被接受: %v", err)
	}
	if err := validateLocalName(cfg.RepositoryRoot, "repositoryRoot"); err != nil {
		t.Fatalf("RepositoryRoot 不合法却被接受: %v", err)
	}
	if err := validateLocalName(cfg.RepositoryIndex, "repositoryIndex"); err != nil {
		t.Fatalf("RepositoryIndex 不合法却被接受: %v", err)
	}

	if err := ValidatePort(cfg.ListenPort()); err != nil {
		t.Fatalf("HTTPAddress 不合法却被接受: %v", err)
	}

	seen := make(map[string]struct{}, len(cfg.APIKeys))
	for _, key := range cfg.APIKeys {
		if err := ValidateAPIKey(key); err != nil {
			t.Fatalf("APIKey 不合法却被接受: %v", err)
		}
		if _, exists := seen[key]; exists {
			t.Fatal("重复 APIKey 被接受")
		}
		seen[key] = struct{}{}
	}
}
