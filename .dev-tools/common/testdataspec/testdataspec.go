// Package testdataspec 是 eucli-testdata 生成结果的稳定契约。
//
// 生成器按这里的名字写盘，验证原子按同一份字面量断言：目录名、文件名、
// 检索关键字或标记结构一旦调整，只会有一处需要修改，两边不会各写一份字面量。
package testdataspec

import "fmt"

const (
	// ToolName 是生成器标识，写入标记文件与 JSON 输出。
	ToolName = "eucli-testdata"
	// MarkerFileName 是判定「这是生成器目录」的唯一标记文件。
	MarkerFileName = ".eucli-testdata.json"
	// MarkerSchema 是标记文件的当前结构版本。
	MarkerSchema = 1

	// DefaultPreset、DefaultSeed 与 DefaultCount 是未显式指定时的默认参数。
	DefaultPreset = "minimal"
	DefaultSeed   = int64(20261211)
	DefaultCount  = 3

	// GitBranch 是全部生成仓库使用的分支名。
	GitBranch = "main"

	// ConfigFileName 与 ClientConfigFileName 是必备基底里的服务端配置与命令行参考配置。
	ConfigFileName       = "config.json"
	ClientConfigFileName = "client-config.json"
	// DataDirName、RepositoryDirName 与 RepositoryIndexFileName 构成数据根布局。
	DataDirName             = "data"
	RepositoryDirName       = "repository"
	RepositoryIndexFileName = "repositories.json"
	// ProfileFileName 是数据根下的服务画像。
	ProfileFileName = "service-profile.json"
	// BaselinePort 是基底配置与画像的固定端口，刻意避开产品默认端口。
	BaselinePort = 19997
	// APIKeyHexLength 是生成钥匙的十六进制字符数（32 字节熵）。
	APIKeyHexLength = 64

	// TopicBasicRepo、TopicMultiLangRepo、TopicBulkRandom 与 TopicCorruptConfig
	// 是四颗可单独直调的主题原子。
	TopicBasicRepo     = "basic-repo"
	TopicMultiLangRepo = "multi-lang-repo"
	TopicBulkRandom    = "bulk-random"
	TopicCorruptConfig = "corrupt-config"

	// PresetMinimal、PresetShowcase 与 PresetStress 是上层自由叠层的场景预设。
	PresetMinimal  = "minimal"
	PresetShowcase = "showcase"
	PresetStress   = "stress"

	// MultiLang 样本仓库里的稳定路径与检索目标。
	MultiLangReadmePath    = "README.md"
	MultiLangChinesePath   = "文档/中文 说明.md"
	MultiLangSpacesPath    = "docs/notes with spaces.md"
	MultiLangChineseNeedle = "萤火虫验证目标"
	MultiLangSymbolNeedle  = "符号=<萤火虫#42>"

	// Corrupt* 是冻结的异常样本文件名与目录名。
	CorruptInvalidPortFile = "config-invalid-port.json"
	CorruptTruncatedFile   = "config-truncated.json"
	CorruptBlankKeyFile    = "config-blank-key.json"
	CorruptProfileDir      = "profile-blank-key"
)

// BulkRepoName 返回一批随机仓库里第 index 个仓库的目录名（index 从 0 起）。
//
// 序号补零到三位，保证目录名字典序与生成顺序一致，便于验证与人工目检。
func BulkRepoName(index int) string {
	return fmt.Sprintf("repo-%03d", index+1)
}
