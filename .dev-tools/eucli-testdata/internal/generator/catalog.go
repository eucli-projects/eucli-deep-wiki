package generator

import (
	"errors"
	"fmt"
	"strings"

	"devtools/common/testdataspec"
)

// Topic 是一颗可单独直调的主题原子。
type Topic struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Preset 是上层自由叠层的场景预设。
type Preset struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Topics      []string `json:"topics"`
}

// Defaults 是未显式指定时的默认参数。
type Defaults struct {
	Preset      string `json:"preset"`
	Seed        int64  `json:"seed"`
	Count       int    `json:"count"`
	OutRequired bool   `json:"outRequired"`
}

// Catalog 是 list 子命令对外呈现的完整能力清单。
type Catalog struct {
	Presets  []Preset `json:"presets"`
	Topics   []Topic  `json:"topics"`
	Defaults Defaults `json:"defaults"`
}

// topics 按稳定顺序声明全部主题原子；顺序同时决定叠层后的生成顺序。
var topics = []Topic{
	{
		Name:        testdataspec.TopicBasicRepo,
		Description: "最小合法本地参考 Git 仓库（README、标准代码文件与明确提交历史）",
	},
	{
		Name:        testdataspec.TopicMultiLangRepo,
		Description: "固化多语言样本仓库（Go/Rust/TypeScript/Markdown、中文与空格路径、特殊符号与二进制占位）",
	},
	{
		Name:        testdataspec.TopicBulkRandom,
		Description: "按固定种子生成多仓多文件的确定性随机参考仓库集合",
	},
	{
		Name:        testdataspec.TopicCorruptConfig,
		Description: "冻结的异常配置与服务画像样本（非法端口、截断 JSON、空白钥匙）",
	},
}

// presets 按稳定顺序声明全部场景预设。
var presets = []Preset{
	{
		Name:        testdataspec.PresetMinimal,
		Description: "必备基底 + basic-repo",
		Topics:      []string{testdataspec.TopicBasicRepo},
	},
	{
		Name:        testdataspec.PresetShowcase,
		Description: "必备基底 + basic-repo + multi-lang-repo + corrupt-config，一站式真机验收场景包",
		Topics: []string{
			testdataspec.TopicBasicRepo,
			testdataspec.TopicMultiLangRepo,
			testdataspec.TopicCorruptConfig,
		},
	},
	{
		Name:        testdataspec.PresetStress,
		Description: "必备基底 + bulk-random",
		Topics:      []string{testdataspec.TopicBulkRandom},
	},
}

// CatalogSnapshot 返回一份可安全交给他方使用的能力清单副本。
func CatalogSnapshot() Catalog {
	catalog := Catalog{
		Presets: make([]Preset, 0, len(presets)),
		Topics:  make([]Topic, 0, len(topics)),
		Defaults: Defaults{
			Preset:      testdataspec.DefaultPreset,
			Seed:        testdataspec.DefaultSeed,
			Count:       testdataspec.DefaultCount,
			OutRequired: true,
		},
	}
	for _, preset := range presets {
		catalog.Presets = append(catalog.Presets, Preset{
			Name:        preset.Name,
			Description: preset.Description,
			Topics:      append([]string(nil), preset.Topics...),
		})
	}
	catalog.Topics = append(catalog.Topics, topics...)
	return catalog
}

// resolveSelection 把预设与显式主题合并成一条稳定的主题序列。
//
// 规则：预设为空且没有显式主题时采用默认预设；预设展开的主题与显式主题取并集，
// 去重后按 catalog 声明顺序排列，保证同一组选择永远得到同一个生成顺序。
func resolveSelection(presetValue string, topicValues []string) (string, []string, error) {
	presetName := strings.TrimSpace(presetValue)
	selected := make(map[string]struct{})

	if presetName != "" {
		preset, ok := findPreset(presetName)
		if !ok {
			return "", nil, fmt.Errorf("未知预设 %q：可用预设为 %s", presetName, presetNames())
		}
		for _, topic := range preset.Topics {
			selected[topic] = struct{}{}
		}
	}

	explicit := make([]string, 0, len(topicValues))
	for _, value := range topicValues {
		name := strings.TrimSpace(value)
		if name == "" {
			return "", nil, errors.New("主题名不能为空")
		}
		if _, ok := findTopic(name); !ok {
			return "", nil, fmt.Errorf("未知主题 %q：可用主题为 %s", name, topicNames())
		}
		explicit = append(explicit, name)
		selected[name] = struct{}{}
	}

	effectivePreset := presetName
	if presetName == "" && len(explicit) == 0 {
		effectivePreset = testdataspec.DefaultPreset
		preset, ok := findPreset(effectivePreset)
		if !ok {
			return "", nil, fmt.Errorf("默认预设 %q 未登记", effectivePreset)
		}
		for _, topic := range preset.Topics {
			selected[topic] = struct{}{}
		}
	}

	ordered := make([]string, 0, len(selected))
	for _, topic := range topics {
		if _, ok := selected[topic.Name]; ok {
			ordered = append(ordered, topic.Name)
		}
	}
	if len(ordered) == 0 {
		return "", nil, errors.New("没有选中任何主题")
	}
	return effectivePreset, ordered, nil
}

// findTopic 按名字查主题。
func findTopic(name string) (Topic, bool) {
	for _, topic := range topics {
		if topic.Name == name {
			return topic, true
		}
	}
	return Topic{}, false
}

// findPreset 按名字查预设。
func findPreset(name string) (Preset, bool) {
	for _, preset := range presets {
		if preset.Name == name {
			return preset, true
		}
	}
	return Preset{}, false
}

// topicNames 列出全部主题名，供错误提示使用。
func topicNames() string {
	names := make([]string, 0, len(topics))
	for _, topic := range topics {
		names = append(names, topic.Name)
	}
	return strings.Join(names, "、")
}

// presetNames 列出全部预设名，供错误提示使用。
func presetNames() string {
	names := make([]string, 0, len(presets))
	for _, preset := range presets {
		names = append(names, preset.Name)
	}
	return strings.Join(names, "、")
}
