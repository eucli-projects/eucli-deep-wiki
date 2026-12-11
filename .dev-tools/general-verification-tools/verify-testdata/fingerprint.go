package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// fingerprint 是生成目录的可比较摘要：非 .git 文件内容摘要 + 每个仓库的 HEAD 提交。
//
// Git 索引文件里带有文件时间戳，因此 .git 内部不参与逐字节比较；
// 提交历史用 HEAD 与文件内容共同锁定，足以证明「同参数同种子内容等价」。
type fingerprint struct {
	Files map[string]string
	Heads map[string]string
}

// takeFingerprint 为目录生成一份完整摘要。
func takeFingerprint(root string) (fingerprint, error) {
	result := fingerprint{Files: make(map[string]string), Heads: make(map[string]string)}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return fingerprintDirectory(root, path, &result)
		}
		return fingerprintFile(root, path, &result)
	})
	if err != nil {
		return fingerprint{}, fmt.Errorf("采集目录摘要失败：%w", err)
	}
	return result, nil
}

// fingerprintDirectory 处理目录节点：跳过 .git 内部，并记录仓库 HEAD。
func fingerprintDirectory(root string, path string, result *fingerprint) error {
	if filepath.Base(path) == ".git" {
		return filepath.SkipDir
	}
	if path == root || !hasGitMetadata(path) {
		return nil
	}
	head, err := gitHead(path)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	result.Heads[filepath.ToSlash(relative)] = head
	return nil
}

// fingerprintFile 处理文件节点：记录内容摘要。
func fingerprintFile(root string, path string, result *fingerprint) error {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	digest := sha256.Sum256(payload)
	result.Files[filepath.ToSlash(relative)] = hex.EncodeToString(digest[:])
	return nil
}

// hasGitMetadata 判断目录是否是一个真实仓库的根（存在 .git 目录）。
func hasGitMetadata(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && info.IsDir()
}

// gitHead 读取仓库当前 HEAD 提交。
func gitHead(dir string) (string, error) {
	command := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("读取 %s 的 HEAD 失败：%w\n%s", dir, err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

// compareFingerprints 断言两份摘要完全一致。
func compareFingerprints(left fingerprint, right fingerprint) error {
	if diff := describeMapDifferences(left.Files, right.Files); diff != "" {
		return fmt.Errorf("非 Git 文件内容不一致：\n%s", diff)
	}
	if diff := describeMapDifferences(left.Heads, right.Heads); diff != "" {
		return fmt.Errorf("仓库提交历史不一致：\n%s", diff)
	}
	return nil
}

// ensurePreserved 断言增量动作没有改动任何既有条目。
func ensurePreserved(before fingerprint, after fingerprint) error {
	for relative, digest := range before.Files {
		current, ok := after.Files[relative]
		if !ok {
			return fmt.Errorf("既有文件被删除：%s", relative)
		}
		if current != digest {
			return fmt.Errorf("既有文件被改写：%s", relative)
		}
	}
	for relative, head := range before.Heads {
		current, ok := after.Heads[relative]
		if !ok {
			return fmt.Errorf("既有仓库被删除：%s", relative)
		}
		if current != head {
			return fmt.Errorf("既有仓库提交历史被改写：%s", relative)
		}
	}
	return nil
}

// ensureNewEntriesUnder 断言增量动作只写入了预期的命名空间。
func ensureNewEntriesUnder(before fingerprint, after fingerprint, namespaces []string) error {
	for relative := range after.Files {
		if _, existed := before.Files[relative]; existed {
			continue
		}
		if !underAnyNamespace(relative, namespaces) {
			return fmt.Errorf("新增文件落在预期命名空间之外：%s", relative)
		}
	}
	for relative := range after.Heads {
		if _, existed := before.Heads[relative]; existed {
			continue
		}
		if !underAnyNamespace(relative, namespaces) {
			return fmt.Errorf("新增仓库落在预期命名空间之外：%s", relative)
		}
	}
	return nil
}

// underAnyNamespace 判断相对路径是否位于任一命名空间之下。
func underAnyNamespace(relative string, namespaces []string) bool {
	for _, namespace := range namespaces {
		if relative == namespace || strings.HasPrefix(relative, namespace+"/") {
			return true
		}
	}
	return false
}

// describeMapDifferences 比较两份摘要并返回可读差异；一致时返回空串。
func describeMapDifferences(left map[string]string, right map[string]string) string {
	keys := make([]string, 0, len(left)+len(right))
	seen := make(map[string]struct{}, len(left)+len(right))
	for key := range left {
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	for key := range right {
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	var builder strings.Builder
	lines := 0
	for _, key := range keys {
		leftValue, leftOK := left[key]
		rightValue, rightOK := right[key]
		if leftOK && rightOK && leftValue == rightValue {
			continue
		}
		lines++
		_, _ = fmt.Fprintf(&builder, "  %s：%s / %s", key, leftValue, rightValue)
		if !leftOK {
			_, _ = builder.WriteString("（仅右侧存在）")
		}
		if !rightOK {
			_, _ = builder.WriteString("（仅左侧存在）")
		}
		_, _ = builder.WriteString("\n")
	}
	if lines == 0 {
		return ""
	}
	return strings.TrimRight(builder.String(), "\n")
}
