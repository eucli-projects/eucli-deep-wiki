package launchconfig

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"eucli-deep-wiki-server/internal/config"
)

// FuzzLaunchConfigParse 用任意畸形启动配置驱动解析：绝不 panic；解析成功
// 的结果必须满足全部校验口径，且重新序列化后解析结果保持不变。
func FuzzLaunchConfigParse(f *testing.F) {
	seeds := []string{
		`{}`,
		`null`,
		`{"instance": "012-fix"}`,
		`{"dataDir": "/srv/data"}`,
		`{"port": 20001}`,
		`{"instance": "web-1", "dataDir": "/srv/data", "port": 9997}`,
		`{"instance": ""}`,
		`{"instance": "../prod"}`,
		`{"instance": "a/b"}`,
		`{"dataDir": "relative/path"}`,
		`{"port": 0}`,
		`{"port": 65536}`,
		`{"port": 1.5}`,
		`{"unknown": 1}`,
		`{"port": 1} {"port": 2}`,
		`{"port": 1`,
		`[1, 2]`,
		"",
	}
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, payload []byte) {
		cfg, err := Parse(payload)
		if err != nil {
			return
		}

		propertyAssertLaunchConfigValid(t, cfg)

		again, err := Parse(propertyLaunchDocument(t, cfg))
		if err != nil {
			t.Fatalf("合法配置再次解析失败: %v", err)
		}
		if !reflect.DeepEqual(again, cfg) {
			t.Fatalf("往返结果 = %#v, want %#v", again, cfg)
		}
	})
}

func propertyAssertLaunchConfigValid(t *testing.T, cfg Config) {
	t.Helper()

	if cfg.Instance != "" {
		if strings.TrimSpace(cfg.Instance) != cfg.Instance {
			t.Fatalf("Instance = %q 带多余空白却被接受", cfg.Instance)
		}
		if !isValidInstance(cfg.Instance) {
			t.Fatalf("Instance = %q 不合法却被接受", cfg.Instance)
		}
	}
	if cfg.DataDir != "" && !filepath.IsAbs(cfg.DataDir) {
		t.Fatalf("DataDir = %q 不是绝对路径却被接受", cfg.DataDir)
	}
	if cfg.Port != nil {
		if err := config.ValidatePort(*cfg.Port); err != nil {
			t.Fatalf("Port = %d 不合法却被接受: %v", *cfg.Port, err)
		}
	}
}
