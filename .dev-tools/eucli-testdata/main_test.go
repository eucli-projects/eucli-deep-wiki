package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"devtools/common/testdataspec"
)

func TestRunListJSON(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if err := runList([]string{"-json"}, &stdout, &stderr); err != nil {
		t.Fatalf("runList() error = %v", err)
	}

	var document struct {
		Presets []struct {
			Name   string   `json:"name"`
			Topics []string `json:"topics"`
		} `json:"presets"`
		Topics []struct {
			Name string `json:"name"`
		} `json:"topics"`
		Defaults struct {
			Preset      string `json:"preset"`
			Seed        int64  `json:"seed"`
			Count       int    `json:"count"`
			OutRequired bool   `json:"outRequired"`
		} `json:"defaults"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("解析 list JSON 失败：%v\n%s", err, stdout.String())
	}
	if len(document.Topics) != 4 || len(document.Presets) != 3 {
		t.Fatalf("能力清单不完整：%+v", document)
	}
	if document.Defaults.Preset != testdataspec.DefaultPreset ||
		document.Defaults.Seed != testdataspec.DefaultSeed ||
		document.Defaults.Count != testdataspec.DefaultCount ||
		!document.Defaults.OutRequired {
		t.Fatalf("默认参数不正确：%+v", document.Defaults)
	}
}

func TestRunListText(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if err := runList(nil, &stdout, &stderr); err != nil {
		t.Fatalf("runList() error = %v", err)
	}
	for _, topic := range []string{
		testdataspec.TopicBasicRepo,
		testdataspec.TopicMultiLangRepo,
		testdataspec.TopicBulkRandom,
		testdataspec.TopicCorruptConfig,
	} {
		if !strings.Contains(stdout.String(), topic) {
			t.Fatalf("文本清单缺少主题 %s：\n%s", topic, stdout.String())
		}
	}
	if !strings.Contains(stdout.String(), "generate -out <DIR>") {
		t.Fatalf("文本清单缺少用法：\n%s", stdout.String())
	}
}

func TestRunGenerateJSON(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("PATH 中缺少 git，跳过需要真实仓库的用例")
	}
	target := filepath.Join(t.TempDir(), "generated")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	err := runGenerate(context.Background(), []string{
		"-out", target,
		"-preset", testdataspec.PresetMinimal,
		"-seed", "20261211",
		"-count", "2",
		"-json",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("runGenerate() error = %v\n%s", err, stderr.String())
	}

	var result struct {
		OutDir  string   `json:"outDir"`
		Mode    string   `json:"mode"`
		Seed    int64    `json:"seed"`
		Count   int      `json:"count"`
		Topics  []string `json:"topics"`
		Created []string `json:"created"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatalf("解析 generate JSON 失败：%v\n%s", err, stdout.String())
	}
	if result.Mode != "fresh" || result.Seed != testdataspec.DefaultSeed || result.Count != 2 {
		t.Fatalf("生成结果不正确：%+v", result)
	}
	if len(result.Topics) != 1 || result.Topics[0] != testdataspec.TopicBasicRepo {
		t.Fatalf("主题不正确：%v", result.Topics)
	}
	if len(result.Created) != 1 || !strings.HasSuffix(result.Created[0], testdataspec.TopicBasicRepo) {
		t.Fatalf("新增目录不正确：%v", result.Created)
	}
}

func TestRunDispatch(t *testing.T) {
	if err := run(context.Background(), []string{"help"}); err != nil {
		t.Fatalf("help error = %v", err)
	}
	if err := run(context.Background(), nil); err == nil {
		t.Fatal("缺少子命令未被拒绝")
	}
	if err := run(context.Background(), []string{"unknown"}); err == nil {
		t.Fatal("未知子命令未被拒绝")
	}
}

func TestTopicFlags(t *testing.T) {
	var flags topicFlags
	if err := flags.Set("basic-repo, multi-lang-repo"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	if err := flags.Set("bulk-random"); err != nil {
		t.Fatalf("Set() error = %v", err)
	}
	want := []string{"basic-repo", "multi-lang-repo", "bulk-random"}
	if strings.Join(flags, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("topicFlags = %v，期望 %v", flags, want)
	}
	if err := flags.Set(" , "); err == nil {
		t.Fatal("空白主题名未被拒绝")
	}
}
