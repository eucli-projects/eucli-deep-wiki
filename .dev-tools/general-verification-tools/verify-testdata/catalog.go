package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"devtools/common/testdataspec"
)

// catalogDocument 是 list -json 的稳定结构。
type catalogDocument struct {
	Presets []struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Topics      []string `json:"topics"`
	} `json:"presets"`
	Topics []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"topics"`
	Defaults struct {
		Preset      string `json:"preset"`
		Seed        int64  `json:"seed"`
		Count       int    `json:"count"`
		OutRequired bool   `json:"outRequired"`
	} `json:"defaults"`
}

// generateResult 是 generate -json 的稳定结构。
type generateResult struct {
	OutDir  string   `json:"outDir"`
	Mode    string   `json:"mode"`
	Preset  string   `json:"preset"`
	Seed    int64    `json:"seed"`
	Count   int      `json:"count"`
	Topics  []string `json:"topics"`
	Created []string `json:"created"`
}

// checkCatalog 校验 list 子命令的能力清单与默认参数。
func (v *verifier) checkCatalog(ctx context.Context) error {
	document, err := v.runGeneratorJSON(ctx, "list")
	if err != nil {
		return err
	}
	var catalog catalogDocument
	if err := json.Unmarshal([]byte(document), &catalog); err != nil {
		return fmt.Errorf("解析 list JSON 失败：%w\n%s", err, document)
	}

	wantTopics := []string{
		testdataspec.TopicBasicRepo,
		testdataspec.TopicMultiLangRepo,
		testdataspec.TopicBulkRandom,
		testdataspec.TopicCorruptConfig,
	}
	if err := expectNames("主题", topicCatalogNames(catalog), wantTopics); err != nil {
		return err
	}

	wantPresets := map[string][]string{
		testdataspec.PresetMinimal:  {testdataspec.TopicBasicRepo},
		testdataspec.PresetShowcase: {testdataspec.TopicBasicRepo, testdataspec.TopicMultiLangRepo, testdataspec.TopicCorruptConfig},
		testdataspec.PresetStress:   {testdataspec.TopicBulkRandom},
	}
	if len(catalog.Presets) != len(wantPresets) {
		return fmt.Errorf("预设数 = %d，期望 %d", len(catalog.Presets), len(wantPresets))
	}
	for _, preset := range catalog.Presets {
		want, ok := wantPresets[preset.Name]
		if !ok {
			return fmt.Errorf("出现未登记的预设 %q", preset.Name)
		}
		if err := expectNames("预设 "+preset.Name+" 的主题", preset.Topics, want); err != nil {
			return err
		}
		if strings.TrimSpace(preset.Description) == "" {
			return fmt.Errorf("预设 %s 缺少说明", preset.Name)
		}
	}
	for _, topic := range catalog.Topics {
		if strings.TrimSpace(topic.Description) == "" {
			return fmt.Errorf("主题 %s 缺少说明", topic.Name)
		}
	}

	defaults := catalog.Defaults
	if defaults.Preset != testdataspec.DefaultPreset ||
		defaults.Seed != testdataspec.DefaultSeed ||
		defaults.Count != testdataspec.DefaultCount ||
		!defaults.OutRequired {
		return fmt.Errorf("默认参数不正确：%+v", defaults)
	}

	result, err := runProcess(ctx, v.generatorExe, []string{"list"})
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "list"); err != nil {
		return err
	}
	for _, topic := range wantTopics {
		if err := expectContains(result.Stdout, topic, "list 文本输出"); err != nil {
			return err
		}
	}
	fmt.Printf("[验证] 能力清单通过：%d 个预设、%d 个主题、默认种子 %d\n",
		len(catalog.Presets), len(catalog.Topics), defaults.Seed)
	return nil
}

// topicCatalogNames 取出主题名序列。
func topicCatalogNames(catalog catalogDocument) []string {
	names := make([]string, 0, len(catalog.Topics))
	for _, topic := range catalog.Topics {
		names = append(names, topic.Name)
	}
	return names
}

// expectNames 断言两份名字序列完全一致。
func expectNames(label string, got []string, want []string) error {
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		return fmt.Errorf("%s = %v，期望 %v", label, got, want)
	}
	return nil
}

// runGeneratorJSON 执行一条生成器命令并要求输出 JSON。
func (v *verifier) runGeneratorJSON(ctx context.Context, args ...string) (string, error) {
	full := append(append([]string(nil), args...), "-json")
	result, err := runProcess(ctx, v.generatorExe, full)
	if err != nil {
		return "", err
	}
	if err := expectExit(result, 0, "eucli-testdata "+strings.Join(args, " ")); err != nil {
		return "", err
	}
	return result.Stdout, nil
}

// runGenerateJSON 执行一次 generate 并解析结果摘要。
func (v *verifier) runGenerateJSON(ctx context.Context, args ...string) (generateResult, error) {
	stdout, err := v.runGeneratorJSON(ctx, args...)
	if err != nil {
		return generateResult{}, err
	}
	var result generateResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		return generateResult{}, fmt.Errorf("解析 generate JSON 失败：%w\n%s", err, stdout)
	}
	return result, nil
}

// expectGeneratorFailure 断言一次生成以非零退出且输出包含预期片段。
func (v *verifier) expectGeneratorFailure(ctx context.Context, fragment string, args ...string) (commandResult, error) {
	result, err := runProcess(ctx, v.generatorExe, args)
	if err != nil {
		return result, err
	}
	if result.ExitCode == 0 {
		return result, fmt.Errorf("命令 %s 意外成功\n标准输出：\n%s", strings.Join(args, " "), result.Stdout)
	}
	if err := expectContains(combinedOutput(result), fragment, "命令 "+strings.Join(args, " ")); err != nil {
		return result, err
	}
	return result, nil
}
