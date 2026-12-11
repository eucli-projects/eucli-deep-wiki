package generator

import (
	"context"

	"devtools/common/testdataspec"
)

// 以下是冻结的异常样本：它们故意保持不合法的结构，不随服务端配置结构演进。
const (
	corruptInvalidPortConfig = `{
  "dataRoot": "data",
  "repositoryRoot": "repository",
  "repositoryIndex": "repositories.json",
  "syncInterval": "6h",
  "gitCommandTimeout": "2m",
  "maxParallelSyncs": 1,
  "httpAddress": "127.0.0.1:70000",
  "defaultHistory": "shallow",
  "gcThresholdMB": 2048,
  "gcGrowthMB": 300,
  "sizeLimitMB": 5120
}
`
	corruptTruncatedConfig = `{
  "dataRoot": "data",
  "httpAddress": "127.0.0.1:19997"
`
	corruptBlankKeyConfig = `{
  "dataRoot": "data",
  "httpAddress": "127.0.0.1:19997",
  "apiKeys": ["   "]
}
`
	corruptProfileConfig = `{
  "dataRoot": "data",
  "httpAddress": "127.0.0.1:19997"
}
`
	corruptProfile = `{
  "port": 19997,
  "key": "   "
}
`
	corruptReadme = `# corrupt-config 异常样本目录

冻结的异常配置与服务画像样本，供故障容错与拒绝启动演练。样本内容故意保持
不合法，不随当前配置结构演进，以免失去真实的演练对象。

| 样本 | 预期效果 |
| --- | --- |
| ` + testdataspec.CorruptInvalidPortFile + ` | 非法端口，服务端拒绝启动 |
| ` + testdataspec.CorruptTruncatedFile + ` | 截断 JSON，服务端拒绝启动 |
| ` + testdataspec.CorruptBlankKeyFile + ` | 空白钥匙，服务端拒绝启动 |
| ` + testdataspec.CorruptProfileDir + `/ | 空白画像钥匙，服务端拒绝启动 |
`
)

// createCorruptConfig 生成冻结的异常配置与服务画像样本目录。
func createCorruptConfig(ctx context.Context, target string, seed int64, count int) (string, error) {
	directory, _, err := allocateNamespace(target, testdataspec.TopicCorruptConfig)
	if err != nil {
		return "", err
	}
	files := []repoFile{
		{path: "README.md", content: []byte(corruptReadme)},
		{path: testdataspec.CorruptInvalidPortFile, content: []byte(corruptInvalidPortConfig)},
		{path: testdataspec.CorruptTruncatedFile, content: []byte(corruptTruncatedConfig)},
		{path: testdataspec.CorruptBlankKeyFile, content: []byte(corruptBlankKeyConfig)},
		{path: testdataspec.CorruptProfileDir + "/config.json", content: []byte(corruptProfileConfig)},
		{
			path:    testdataspec.CorruptProfileDir + "/" + testdataspec.DataDirName + "/" + testdataspec.ProfileFileName,
			content: []byte(corruptProfile),
		},
	}
	if err := writeRepoFiles(directory, files); err != nil {
		return "", err
	}
	return directory, nil
}
