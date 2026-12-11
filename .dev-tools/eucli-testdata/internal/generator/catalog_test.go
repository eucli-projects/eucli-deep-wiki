package generator

import (
	"strings"
	"testing"

	"devtools/common/testdataspec"
)

func TestCatalogCoversEveryTopicAndPreset(t *testing.T) {
	catalog := CatalogSnapshot()
	if len(catalog.Topics) != 4 {
		t.Fatalf("主题数 = %d，期望 4", len(catalog.Topics))
	}
	if len(catalog.Presets) != 3 {
		t.Fatalf("预设数 = %d，期望 3", len(catalog.Presets))
	}
	if catalog.Defaults.Preset != testdataspec.DefaultPreset ||
		catalog.Defaults.Seed != testdataspec.DefaultSeed ||
		catalog.Defaults.Count != testdataspec.DefaultCount ||
		!catalog.Defaults.OutRequired {
		t.Fatalf("默认参数不正确：%+v", catalog.Defaults)
	}

	declared := make(map[string]struct{}, len(catalog.Topics))
	for _, topic := range catalog.Topics {
		declared[topic.Name] = struct{}{}
		if _, ok := topicGenerators[topic.Name]; !ok {
			t.Fatalf("主题 %s 没有登记生成实现", topic.Name)
		}
		if strings.TrimSpace(topic.Description) == "" {
			t.Fatalf("主题 %s 缺少说明", topic.Name)
		}
	}
	for _, preset := range catalog.Presets {
		if strings.TrimSpace(preset.Description) == "" {
			t.Fatalf("预设 %s 缺少说明", preset.Name)
		}
		for _, topic := range preset.Topics {
			if _, ok := declared[topic]; !ok {
				t.Fatalf("预设 %s 引用了未登记的主题 %s", preset.Name, topic)
			}
		}
	}
}

func TestResolveSelection(t *testing.T) {
	tests := []struct {
		name       string
		preset     string
		topics     []string
		wantPreset string
		wantTopics []string
		wantErr    bool
	}{
		{
			name:       "未指定时使用默认预设",
			wantPreset: testdataspec.PresetMinimal,
			wantTopics: []string{testdataspec.TopicBasicRepo},
		},
		{
			name:       "预设展开",
			preset:     testdataspec.PresetShowcase,
			wantPreset: testdataspec.PresetShowcase,
			wantTopics: []string{
				testdataspec.TopicBasicRepo,
				testdataspec.TopicMultiLangRepo,
				testdataspec.TopicCorruptConfig,
			},
		},
		{
			name:       "显式主题与预设取并集并按声明顺序排列",
			preset:     testdataspec.PresetMinimal,
			topics:     []string{testdataspec.TopicBulkRandom, testdataspec.TopicMultiLangRepo, testdataspec.TopicBulkRandom},
			wantPreset: testdataspec.PresetMinimal,
			wantTopics: []string{
				testdataspec.TopicBasicRepo,
				testdataspec.TopicMultiLangRepo,
				testdataspec.TopicBulkRandom,
			},
		},
		{
			name:       "只给主题时不套用默认预设",
			topics:     []string{testdataspec.TopicMultiLangRepo},
			wantPreset: "",
			wantTopics: []string{testdataspec.TopicMultiLangRepo},
		},
		{
			name:    "未知预设立即失败",
			preset:  "unknown",
			wantErr: true,
		},
		{
			name:    "未知主题立即失败",
			topics:  []string{"unknown"},
			wantErr: true,
		},
		{
			name:    "空白主题名立即失败",
			topics:  []string{"  "},
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			preset, topics, err := resolveSelection(test.preset, test.topics)
			if test.wantErr {
				if err == nil {
					t.Fatal("resolveSelection() error = nil，期望错误")
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveSelection() error = %v", err)
			}
			if preset != test.wantPreset {
				t.Fatalf("preset = %q，期望 %q", preset, test.wantPreset)
			}
			if strings.Join(topics, "\x00") != strings.Join(test.wantTopics, "\x00") {
				t.Fatalf("topics = %v，期望 %v", topics, test.wantTopics)
			}
		})
	}
}
