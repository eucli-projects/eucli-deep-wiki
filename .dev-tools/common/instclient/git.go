package instclient

import (
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

// SnapshotGitStatus 对仓库工作区做一次只读状态采样。
//
// 使用 --no-optional-locks 避免 status 顺手刷新索引；--untracked-files=all
// 让未跟踪文件也进入比对。返回的行已排序，比对只关心集合是否变化。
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

// CompareGitStatus 断言两次采样完全一致；不一致时列出前后两份状态。
func CompareGitStatus(before []string, after []string) error {
	if equalLines(before, after) {
		return nil
	}
	return fmt.Errorf("仓库工作区在验证前后不一致\n验证前：\n%s\n验证后：\n%s", formatStatus(before), formatStatus(after))
}

// equalLines 逐行比较两份已排序的状态。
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

// formatStatus 把状态行渲染成便于阅读的多行文本。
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
