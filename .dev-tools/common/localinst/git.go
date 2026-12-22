package localinst

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// SnapshotGitStatus 对仓库工作区做一次只读状态采样。
func SnapshotGitStatus(ctx context.Context, repoRoot string) ([]string, error) {
	command := exec.CommandContext(ctx, "git", "-C", repoRoot, "--no-optional-locks", "status", "--porcelain=v1", "--untracked-files=all")
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("采样仓库工作区状态失败：%w\n%s", err, strings.TrimSpace(string(output)))
	}

	lines := make([]string, 0)
	for _, line := range strings.Split(string(output), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines, nil
}

// CompareGitStatus 断言两次 Git 工作区采样完全一致。
func CompareGitStatus(before []string, after []string) error {
	if equalLines(before, after) {
		return nil
	}
	return fmt.Errorf("仓库工作区在验证前后不一致\n验证前：\n%s\n验证后：\n%s", formatStatus(before), formatStatus(after))
}

func equalLines(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func formatStatus(lines []string) string {
	if len(lines) == 0 {
		return "（干净）"
	}
	var builder strings.Builder
	for _, line := range lines {
		builder.WriteString("  ")
		builder.WriteString(line)
		builder.WriteString("\n")
	}
	return strings.TrimRight(builder.String(), "\n")
}

// DirSnapshot 记录一个受保护目录的存在状态与逐文件摘要，用于零污染校验。
type DirSnapshot struct {
	Path   string
	Exists bool
	Files  map[string]string
}

// SnapshotDir 对目录做只读内容摘要；目录不存在时记录 Exists=false。
func SnapshotDir(dir string) (DirSnapshot, error) {
	snap := DirSnapshot{
		Path:  filepath.Clean(dir),
		Files: make(map[string]string),
	}
	info, err := os.Stat(snap.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return snap, nil
		}
		return DirSnapshot{}, fmt.Errorf("检查目录 %s 失败：%w", snap.Path, err)
	}
	if !info.IsDir() {
		return DirSnapshot{}, fmt.Errorf("路径 %s 不是目录", snap.Path)
	}
	snap.Exists = true

	err = filepath.WalkDir(snap.Path, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(snap.Path, path)
		if relErr != nil {
			return relErr
		}
		payload, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		sum := sha256.Sum256(payload)
		snap.Files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		return DirSnapshot{}, fmt.Errorf("采样目录 %s 失败：%w", snap.Path, err)
	}
	return snap, nil
}

// CompareDir 断言目录在运行前后未发生任何新增、删除或改写。
func CompareDir(before DirSnapshot, after DirSnapshot) error {
	if before.Exists != after.Exists {
		return fmt.Errorf("受保护目录 %s 存在状态变化：before=%t after=%t", before.Path, before.Exists, after.Exists)
	}
	if len(before.Files) != len(after.Files) {
		return fmt.Errorf("受保护目录 %s 文件数变化：before=%d after=%d", before.Path, len(before.Files), len(after.Files))
	}
	for rel, hashBefore := range before.Files {
		hashAfter, ok := after.Files[rel]
		if !ok || hashAfter != hashBefore {
			return fmt.Errorf("受保护目录 %s 中文件 %s 被修改或删除", before.Path, rel)
		}
	}
	return nil
}

// EnsureDirEmpty 断言哨兵目录（如隔离 HOME / APPDATA）在运行结束后仍为空目录。
func EnsureDirEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("读取哨兵目录 %s 失败：%w", dir, err)
	}
	if len(entries) == 0 {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return fmt.Errorf("检测到越界写入：哨兵目录 %s 不为空（包含 %v）", dir, names)
}
