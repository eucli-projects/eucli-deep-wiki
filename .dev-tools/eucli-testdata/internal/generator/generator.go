// Package generator 是 eucli-testdata 的生成核心：必备基底、主题原子、
// 场景预设与三种生命周期动作全部在这里编排。
package generator

import (
	"context"
	"errors"
	"fmt"

	"devtools/common/testdataspec"
)

// 生命周期动作。
const (
	// ModeFresh 是全新铺底。
	ModeFresh = "fresh"
	// ModeAppend 是防重增量追加。
	ModeAppend = "append"
	// ModeReset 是标记目录的安全重置。
	ModeReset = "reset"
)

// Request 是一次 generate 调用的全部输入。
type Request struct {
	OutDir string
	Preset string
	Topics []string
	Seed   int64
	Count  int
	Append bool
	Reset  bool
}

// Result 是一次 generate 调用的结果摘要。
type Result struct {
	OutDir  string   `json:"outDir"`
	Mode    string   `json:"mode"`
	Preset  string   `json:"preset,omitempty"`
	Seed    int64    `json:"seed"`
	Count   int      `json:"count"`
	Topics  []string `json:"topics"`
	Created []string `json:"created"`
}

// Generate 按生命周期契约生成测试数据。
//
// 顺序固定：先校验选择与目标路径，再按动作检查标记，最后先写基底再生成主题。
// 任一非法输入都在写盘前失败；绝不静默回退到任何默认目录。
func Generate(ctx context.Context, request Request) (Result, error) {
	if request.Append && request.Reset {
		return Result{}, errors.New("-append 与 -reset 不能同时使用")
	}
	if request.Count <= 0 {
		return Result{}, fmt.Errorf("-count 必须大于零，收到 %d", request.Count)
	}
	presetName, selected, err := resolveSelection(request.Preset, request.Topics)
	if err != nil {
		return Result{}, err
	}
	target, err := resolveOutDir(request.OutDir)
	if err != nil {
		return Result{}, err
	}
	state, err := inspectTarget(target)
	if err != nil {
		return Result{}, err
	}

	mode := ModeFresh
	switch {
	case request.Reset:
		mode = ModeReset
	case request.Append:
		mode = ModeAppend
	}
	if err := prepareTarget(target, state, mode, request.Seed); err != nil {
		return Result{}, err
	}
	if mode != ModeAppend {
		if err := writeBaseline(target, request.Seed); err != nil {
			return Result{}, err
		}
	}

	created, err := generateTopics(ctx, target, selected, request.Seed, request.Count)
	if err != nil {
		return Result{}, err
	}
	return Result{
		OutDir:  target,
		Mode:    mode,
		Preset:  presetName,
		Seed:    request.Seed,
		Count:   request.Count,
		Topics:  selected,
		Created: created,
	}, nil
}

// prepareTarget 按动作落实目录前置条件，并把目录推进到可以写基底的状态。
func prepareTarget(target string, state targetState, mode string, seed int64) error {
	switch mode {
	case ModeFresh:
		if state.marker != nil {
			return fmt.Errorf("目标目录 %s 已有生成器标记：追加请用 -append，重建请用 -reset", target)
		}
		if state.exists && !state.empty {
			return fmt.Errorf("目标目录 %s 非空且没有生成器标记，拒绝写入", target)
		}
		if err := ensureDirectory(target); err != nil {
			return err
		}
		return writeMarker(target, seed)
	case ModeAppend:
		if state.marker == nil {
			return fmt.Errorf("追加模式要求目标目录 %s 带生成器标记；请先做一次全新铺底", target)
		}
		return requireBaseline(target)
	case ModeReset:
		if state.marker == nil {
			return fmt.Errorf("重置模式只允许带生成器标记的目录；%s 未通过标记校验", target)
		}
		if err := clearDirectory(target); err != nil {
			return err
		}
		return writeMarker(target, seed)
	default:
		return fmt.Errorf("未知生命周期动作 %q", mode)
	}
}

// topicGenerator 是主题原子的统一签名。
type topicGenerator func(ctx context.Context, target string, seed int64, count int) (string, error)

// topicGenerators 把主题名映射到实现，新增主题只需在这里登记。
var topicGenerators = map[string]topicGenerator{
	testdataspec.TopicBasicRepo:     createBasicRepo,
	testdataspec.TopicMultiLangRepo: createMultiLangRepo,
	testdataspec.TopicBulkRandom:    createBulkRandom,
	testdataspec.TopicCorruptConfig: createCorruptConfig,
}

// generateTopics 按稳定顺序逐颗生成主题，并返回实际创建的目录名。
func generateTopics(ctx context.Context, target string, topics []string, seed int64, count int) ([]string, error) {
	created := make([]string, 0, len(topics))
	for _, topic := range topics {
		generate, ok := topicGenerators[topic]
		if !ok {
			return created, fmt.Errorf("主题 %q 没有登记生成实现", topic)
		}
		directory, err := generate(ctx, target, seed, count)
		if err != nil {
			return created, fmt.Errorf("生成主题 %s 失败：%w", topic, err)
		}
		created = append(created, directory)
	}
	return created, nil
}
