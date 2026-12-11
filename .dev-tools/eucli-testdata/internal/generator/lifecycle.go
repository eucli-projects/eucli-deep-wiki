package generator

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"devtools/common/testdataspec"
)

// markerDocument 是生成器目录的标记文件内容。
//
// 只记录工具标识、结构版本与首次铺底种子；不写时间戳，
// 因此同参数连续生成的两份目录连标记文件都完全一致。
type markerDocument struct {
	Tool   string `json:"tool"`
	Schema int    `json:"schema"`
	Seed   int64  `json:"seed"`
}

// targetState 是目标目录在本次动作前的只读事实。
type targetState struct {
	exists bool
	empty  bool
	marker *markerDocument
}

// inspectTarget 读取目标目录现状；标记文件存在但结构不对时立即报错。
func inspectTarget(target string) (targetState, error) {
	info, err := os.Stat(target)
	if errors.Is(err, os.ErrNotExist) {
		return targetState{}, nil
	}
	if err != nil {
		return targetState{}, fmt.Errorf("检查目标目录 %s 失败：%w", target, err)
	}
	if !info.IsDir() {
		return targetState{}, fmt.Errorf("目标路径 %s 已存在但不是目录", target)
	}

	entries, err := os.ReadDir(target)
	if err != nil {
		return targetState{}, fmt.Errorf("读取目标目录 %s 失败：%w", target, err)
	}
	state := targetState{exists: true, empty: len(entries) == 0}

	payload, err := os.ReadFile(filepath.Join(target, testdataspec.MarkerFileName))
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return targetState{}, fmt.Errorf("读取生成器标记失败：%w", err)
	}
	var marker markerDocument
	if err := json.Unmarshal(payload, &marker); err != nil {
		return targetState{}, fmt.Errorf("生成器标记 %s 不是合法 JSON：%w", testdataspec.MarkerFileName, err)
	}
	if marker.Tool != testdataspec.ToolName || marker.Schema != testdataspec.MarkerSchema {
		return targetState{}, fmt.Errorf("生成器标记 %s 不是受支持的 %s 目录标记（tool=%q schema=%d）",
			testdataspec.MarkerFileName, testdataspec.ToolName, marker.Tool, marker.Schema)
	}
	state.marker = &marker
	return state, nil
}

// writeMarker 写入一份新的标记文件。
func writeMarker(target string, seed int64) error {
	return writeJSONFile(filepath.Join(target, testdataspec.MarkerFileName), markerDocument{
		Tool:   testdataspec.ToolName,
		Schema: testdataspec.MarkerSchema,
		Seed:   seed,
	}, 0o644)
}

// baselineEntry 是基底里必须存在的文件或目录。
type baselineEntry struct {
	relative  string
	directory bool
}

// baselineEntries 列出必备基底的全部落点。
var baselineEntries = []baselineEntry{
	{relative: testdataspec.ConfigFileName},
	{relative: testdataspec.ClientConfigFileName},
	{relative: filepath.Join(testdataspec.DataDirName, testdataspec.ProfileFileName)},
	{relative: filepath.Join(testdataspec.DataDirName, testdataspec.RepositoryIndexFileName)},
	{relative: filepath.Join(testdataspec.DataDirName, testdataspec.RepositoryDirName), directory: true},
}

// requireBaseline 确认已有生成器目录的基底完整；缺项时提示用 -reset 重建。
func requireBaseline(target string) error {
	for _, entry := range baselineEntries {
		path := filepath.Join(target, entry.relative)
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("生成器目录缺少基底 %s：%w；请使用 -reset 重建", entry.relative, err)
		}
		if info.IsDir() != entry.directory {
			return fmt.Errorf("生成器目录的 %s 类型不正确；请使用 -reset 重建", entry.relative)
		}
	}
	return nil
}

// clearDirectory 清空目录内容但保留目录本身。
func clearDirectory(target string) error {
	entries, err := os.ReadDir(target)
	if err != nil {
		return fmt.Errorf("读取目标目录 %s 失败：%w", target, err)
	}
	for _, entry := range entries {
		path := filepath.Join(target, entry.Name())
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("清理 %s 失败：%w", path, err)
		}
	}
	return nil
}

// allocateNamespace 在目标目录下为一颗主题分配一个不冲突的名字。
//
// 首次分配用主题本名；已存在时依次尝试 <主题>-2、<主题>-3……，
// 结果只取决于目录现状，因此同一状态下重复调用得到同一个名字。
func allocateNamespace(target string, topic string) (string, int, error) {
	for ordinal := 1; ; ordinal++ {
		name := topic
		if ordinal > 1 {
			name = fmt.Sprintf("%s-%d", topic, ordinal)
		}
		path := filepath.Join(target, name)
		_, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return path, ordinal, nil
		}
		if err != nil {
			return "", 0, fmt.Errorf("检查主题目录 %s 失败：%w", path, err)
		}
	}
}
