package generator

import (
	"fmt"
	"os"
	"path/filepath"

	"devtools/common/testdataspec"
)

// baselineConfig 是必备基底里的服务端配置，字段与服务端配置契约一一对应。
type baselineConfig struct {
	DataRoot          string   `json:"dataRoot"`
	RepositoryRoot    string   `json:"repositoryRoot"`
	RepositoryIndex   string   `json:"repositoryIndex"`
	SyncInterval      string   `json:"syncInterval"`
	GitCommandTimeout string   `json:"gitCommandTimeout"`
	MaxParallelSyncs  int      `json:"maxParallelSyncs"`
	HTTPAddress       string   `json:"httpAddress"`
	APIKeys           []string `json:"apiKeys"`
	DefaultHistory    string   `json:"defaultHistory"`
	GCThresholdMB     int      `json:"gcThresholdMB"`
	GCGrowthMB        int      `json:"gcGrowthMB"`
	SizeLimitMB       int      `json:"sizeLimitMB"`
}

// profileDocument 是服务画像的固定结构：端口与钥匙。
type profileDocument struct {
	Port int    `json:"port"`
	Key  string `json:"key"`
}

// repositoryIndexDocument 是空仓库清单。
type repositoryIndexDocument struct {
	Repositories []struct{} `json:"repositories"`
}

// clientConfigDocument 是命令行参考配置骨架。
type clientConfigDocument struct {
	Server string `json:"server"`
	APIKey string `json:"apiKey"`
}

// writeBaseline 铺出「服务端可以直接以该目录冷启动」的必备基底。
//
// 钥匙由种子确定性派生，源码里不出现任何凭据字面量；配置文件、服务画像与
// 命令行参考配置三处使用同一把钥匙，生成后即可互相配合使用。
func writeBaseline(target string, seed int64) error {
	key := deriveAPIKey(seed)
	serverAddress := fmt.Sprintf("http://127.0.0.1:%d", testdataspec.BaselinePort)

	if err := os.MkdirAll(filepath.Join(target, testdataspec.DataDirName, testdataspec.RepositoryDirName), 0o755); err != nil {
		return fmt.Errorf("创建数据根布局失败：%w", err)
	}

	config := baselineConfig{
		DataRoot:          testdataspec.DataDirName,
		RepositoryRoot:    testdataspec.RepositoryDirName,
		RepositoryIndex:   testdataspec.RepositoryIndexFileName,
		SyncInterval:      "6h",
		GitCommandTimeout: "2m",
		MaxParallelSyncs:  1,
		HTTPAddress:       fmt.Sprintf("127.0.0.1:%d", testdataspec.BaselinePort),
		APIKeys:           []string{key},
		DefaultHistory:    "shallow",
		GCThresholdMB:     2048,
		GCGrowthMB:        300,
		SizeLimitMB:       5120,
	}
	if err := writeJSONFile(filepath.Join(target, testdataspec.ConfigFileName), config, 0o644); err != nil {
		return err
	}

	profilePath := filepath.Join(target, testdataspec.DataDirName, testdataspec.ProfileFileName)
	if err := writeJSONFile(profilePath, profileDocument{Port: testdataspec.BaselinePort, Key: key}, 0o600); err != nil {
		return err
	}

	indexPath := filepath.Join(target, testdataspec.DataDirName, testdataspec.RepositoryIndexFileName)
	if err := writeJSONFile(indexPath, repositoryIndexDocument{Repositories: []struct{}{}}, 0o644); err != nil {
		return err
	}

	clientPath := filepath.Join(target, testdataspec.ClientConfigFileName)
	return writeJSONFile(clientPath, clientConfigDocument{Server: serverAddress, APIKey: key}, 0o600)
}
