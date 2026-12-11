package vault

import (
	"errors"
	"testing"
)

// FuzzVaultPathSafety 持续生成畸形与高危请求路径，驱动规整、读取、目录树、
// 内容检索与文件名查找：绝不 panic，越界必拒绝，成功结果必在仓库内。
func FuzzVaultPathSafety(f *testing.F) {
	for _, seed := range propertyHighRiskPaths() {
		f.Add(seed)
	}
	for _, seed := range []string{"docs", "docs/guide.md", "文档/源码 说明.md", "文档", ""} {
		f.Add(seed)
	}

	fixture := newVaultPathFixture(f)
	f.Fuzz(func(t *testing.T, raw string) {
		propertyAssertVaultPathSafety(t, fixture, raw)
	})
}

// FuzzFindPattern 用任意文件名模式驱动查找：通配语法错误必须收敛成
// ErrInvalidName，其余模式绝不 panic，命中结果必须落在仓库内。
func FuzzFindPattern(f *testing.F) {
	for _, seed := range []string{
		"*.md", "[a-z]*.md", "", "  ", "guide.md", "中文*", "a[b", `..\*`, "*", "?", "源码 说明.md",
	} {
		f.Add(seed)
	}

	fixture := newVaultPathFixture(f)
	f.Fuzz(func(t *testing.T, pattern string) {
		result, err := fixture.vault.Find(propertyRepoName, FindOptions{Pattern: pattern, Match: NameMatchSubstring})
		if err != nil {
			if !errors.Is(err, ErrInvalidName) {
				t.Fatalf("Find(%q) error = %v, want ErrInvalidName", pattern, err)
			}
			return
		}
		for _, entry := range result.Entries {
			propertyAssertContainedPath(t, fixture.repoDir, entry.Path)
		}
	})
}
