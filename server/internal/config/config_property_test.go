package config

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"eucli-deep-wiki-server/internal/propertytest"
)

// TestPropertyConfigLoadKeepsExplicitValues 覆盖任意合法配置值的加载往返：
// 显式写下的每个字段都必须原样读回，随机扩展字段不得干扰解析。
func TestPropertyConfigLoadKeepsExplicitValues(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for iteration := range 40 {
		want := propertyConfig(rnd)
		payload := propertyConfigJSON(t, want, iteration)
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, payload, 0o600); err != nil {
			t.Fatalf("写入配置: %v", err)
		}

		got, err := Load(path)
		if err != nil {
			t.Fatalf("Load() error = %v\n%s", err, payload)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("往返结果 = %#v, want %#v", got, want)
		}
	}
}

// TestPropertyConfigRejectsInvalidExplicitValues 守住「显式写错必须报错」：
// 非法端口、空白钥匙、逃逸路径等一律失败，绝不静默回退默认值。
func TestPropertyConfigRejectsInvalidExplicitValues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		field string
		value any
	}{
		{name: "短钥匙", field: "apiKeys", value: []string{"short"}},
		{name: "重复钥匙", field: "apiKeys", value: []string{testKey, testKey}},
		{name: "带空白钥匙", field: "apiKeys", value: []string{"0123456789abcde f"}},
		{name: "端口为零", field: "httpAddress", value: "127.0.0.1:0"},
		{name: "端口越界", field: "httpAddress", value: "127.0.0.1:65536"},
		{name: "端口非数字", field: "httpAddress", value: "127.0.0.1:abc"},
		{name: "地址缺端口", field: "httpAddress", value: "127.0.0.1"},
		{name: "未知历史档位", field: "defaultHistory", value: "partial"},
		{name: "同步周期为零", field: "syncInterval", value: "0s"},
		{name: "同步周期为负", field: "syncInterval", value: "-1s"},
		{name: "同步周期不可解析", field: "syncInterval", value: "soon"},
		{name: "命令超时为负", field: "gitCommandTimeout", value: "-10m"},
		{name: "仓库根带层级", field: "repositoryRoot", value: "nested/repository"},
		{name: "索引路径逃逸", field: "repositoryIndex", value: "../index.json"},
		{name: "数据根逃逸", field: "dataRoot", value: "../outside"},
		{name: "数据根带空白", field: "dataRoot", value: " data "},
	}

	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			document := map[string]any{"apiKeys": []string{testKey}}
			document[testCase.field] = testCase.value
			payload, err := json.Marshal(document)
			if err != nil {
				t.Fatalf("marshal 配置: %v", err)
			}

			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, payload, 0o600); err != nil {
				t.Fatalf("写入配置: %v", err)
			}
			if _, err := Load(path); err == nil {
				t.Fatalf("Load() 接受了显式非法值 %s = %v", testCase.field, testCase.value)
			}
		})
	}
}

// propertyConfig 生成一份每个字段都显式给出的合法配置。
func propertyConfig(rnd *rand.Rand) *Config {
	interval := time.Duration(1+rnd.IntN(3600)) * time.Second
	timeout := time.Duration(1+rnd.IntN(7200)) * time.Second
	hosts := []string{"127.0.0.1", "0.0.0.0", "localhost", "::1"}
	histories := []string{HistoryShallow, HistoryFull}

	return &Config{
		DataRoot:                  propertyLocalName(rnd, "data"),
		RepositoryRoot:            propertyLocalName(rnd, "repository"),
		RepositoryIndex:           propertyLocalName(rnd, "index") + ".json",
		SyncInterval:              interval.String(),
		GitCommandTimeout:         timeout.String(),
		MaxParallelSyncs:          1 + rnd.IntN(8),
		HTTPAddress:               net.JoinHostPort(hosts[rnd.IntN(len(hosts))], strconv.Itoa(1+rnd.IntN(65535))),
		APIKeys:                   propertyAPIKeys(rnd),
		DefaultHistory:            histories[rnd.IntN(len(histories))],
		GCThresholdMB:             1 + rnd.IntN(4096),
		GCGrowthMB:                1 + rnd.IntN(1024),
		SizeLimitMB:               1 + rnd.IntN(8192),
		SyncIntervalDuration:      interval,
		GitCommandTimeoutDuration: timeout,
	}
}

func propertyConfigJSON(tb testing.TB, cfg *Config, iteration int) []byte {
	tb.Helper()

	encoded, err := json.Marshal(cfg)
	if err != nil {
		tb.Fatalf("marshal 配置: %v", err)
	}

	document := map[string]any{}
	if err := json.Unmarshal(encoded, &document); err != nil {
		tb.Fatalf("反序列化配置: %v", err)
	}
	for extra := range 1 + iteration%3 {
		document[fmt.Sprintf("platformExtra%d", extra)] = fmt.Sprintf("保留字段 %d", extra)
	}

	payload, err := json.Marshal(document)
	if err != nil {
		tb.Fatalf("marshal 扩展配置: %v", err)
	}
	return payload
}

func propertyAPIKeys(rnd *rand.Rand) []string {
	count := rnd.IntN(4)
	if count == 0 {
		return nil
	}
	keys := make([]string, 0, count)
	for index := range count {
		keys = append(keys, fmt.Sprintf("key-%02d-%s", index, propertyAlnum(rnd, 16+rnd.IntN(24))))
	}
	return keys
}

func propertyLocalName(rnd *rand.Rand, prefix string) string {
	return prefix + "-" + propertyAlnum(rnd, 6)
}

func propertyAlnum(rnd *rand.Rand, length int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = rune(alphabet[rnd.IntN(len(alphabet))])
	}
	return string(runes)
}
