package launchconfig

import (
	"encoding/json"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"testing"

	"eucli-deep-wiki-server/internal/propertytest"
)

// TestPropertyLaunchConfigParseKeepsExplicitValues 覆盖任意合法启动配置的解析
// 往返：显式给出的实例、数据目录与端口必须原样读回，再次序列化解析结果稳定。
func TestPropertyLaunchConfigParseKeepsExplicitValues(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for range 40 {
		instance := propertyInstance(rnd)
		dataDir := filepath.Join(t.TempDir(), "data")
		port := 1 + rnd.IntN(65535)

		payload, err := json.Marshal(map[string]any{
			"instance": instance,
			"dataDir":  dataDir,
			"port":     port,
		})
		if err != nil {
			t.Fatalf("marshal 启动配置: %v", err)
		}

		cfg, err := Parse(payload)
		if err != nil {
			t.Fatalf("Parse() error = %v\n%s", err, payload)
		}
		if cfg.Instance != instance {
			t.Fatalf("Instance = %q, want %q", cfg.Instance, instance)
		}
		if cfg.DataDir != filepath.Clean(dataDir) {
			t.Fatalf("DataDir = %q, want %q", cfg.DataDir, filepath.Clean(dataDir))
		}
		if cfg.Port == nil || *cfg.Port != port {
			t.Fatalf("Port = %v, want %d", cfg.Port, port)
		}

		roundTrip, err := Parse(propertyLaunchDocument(t, cfg))
		if err != nil {
			t.Fatalf("再次 Parse() error = %v", err)
		}
		if !reflect.DeepEqual(roundTrip, cfg) {
			t.Fatalf("往返结果 = %#v, want %#v", roundTrip, cfg)
		}
	}
}

// TestPropertyLaunchConfigRejectsInvalidValues 守住「写错必须报错」：
// 非法实例名、相对数据目录、越界端口、未知字段与多余内容一律失败。
func TestPropertyLaunchConfigRejectsInvalidValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		payload string
	}{
		{name: "空实例名", payload: `{"instance": ""}`},
		{name: "实例名带空格", payload: `{"instance": "abc def"}`},
		{name: "实例名以符号开头", payload: `{"instance": "-abc"}`},
		{name: "实例名带分隔符", payload: `{"instance": "a/b"}`},
		{name: "实例名带中文", payload: `{"instance": "中文实例"}`},
		{name: "相对数据目录", payload: `{"dataDir": "relative/data"}`},
		{name: "空数据目录", payload: `{"dataDir": ""}`},
		{name: "数据目录类型错误", payload: `{"dataDir": 42}`},
		{name: "端口为零", payload: `{"port": 0}`},
		{name: "端口为负", payload: `{"port": -1}`},
		{name: "端口越界", payload: `{"port": 65536}`},
		{name: "端口不是整数", payload: `{"port": 1.5}`},
		{name: "未知字段", payload: `{"unknown": 1}`},
		{name: "多余内容", payload: `{} {}`},
		{name: "非 JSON", payload: `not json`},
		{name: "截断", payload: `{"port": 1`},
		{name: "数组", payload: `[1, 2]`},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if _, err := Parse([]byte(testCase.payload)); err == nil {
				t.Fatalf("Parse(%s) error = nil, want 拒绝", testCase.payload)
			}
		})
	}
}

func propertyInstance(rnd *rand.Rand) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-"
	length := 1 + rnd.IntN(20)
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = rune(alphabet[rnd.IntN(len(alphabet))])
	}
	first := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	runes[0] = rune(first[rnd.IntN(len(first))])
	return string(runes)
}

func propertyLaunchDocument(tb testing.TB, cfg Config) []byte {
	tb.Helper()

	document := map[string]any{}
	if cfg.Instance != "" {
		document["instance"] = cfg.Instance
	}
	if cfg.DataDir != "" {
		document["dataDir"] = cfg.DataDir
	}
	if cfg.Port != nil {
		document["port"] = *cfg.Port
	}

	payload, err := json.Marshal(document)
	if err != nil {
		tb.Fatalf("marshal 启动配置: %v", err)
	}
	return payload
}
