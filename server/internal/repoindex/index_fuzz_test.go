package repoindex

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

// FuzzFromURL 用任意地址驱动仓库名推导：绝不 panic；成功推导出的名字
// 必须是单层本地目录名，地址必须是带宿主名的 https 地址。
func FuzzFromURL(f *testing.F) {
	seeds := []string{
		"https://example.com/team/repo.git",
		"https://example.com/repo",
		"https://example.com/repo/",
		"https://example.com/",
		"https://example.com",
		"http://example.com/repo.git",
		"https://example.com/repo?ref=main",
		"https://example.com/repo#readme",
		"https://example.com/../escape.git",
		"https://example.com/%2e%2e/escape.git",
		"https://example.com/a/b/..%5C..%5Cescape.git",
		"ssh://example.com/repo.git",
		"repo.git",
		"",
		"https://",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		repo, err := FromURL(raw)
		if err != nil {
			if !errors.Is(err, ErrInvalidURL) && !errors.Is(err, ErrInvalidName) {
				t.Fatalf("FromURL(%q) error = %v, want ErrInvalidURL 或 ErrInvalidName", raw, err)
			}
			return
		}

		if repo.Name == "" || !filepath.IsLocal(repo.Name) || strings.ContainsAny(repo.Name, `/\`) {
			t.Fatalf("FromURL(%q) 推导出非法仓库名 %q", raw, repo.Name)
		}
		parsed, err := url.Parse(repo.URL)
		if err != nil {
			t.Fatalf("FromURL(%q) 返回了不可解析的地址 %q: %v", raw, repo.URL, err)
		}
		if parsed.Scheme != "https" || parsed.Host == "" {
			t.Fatalf("FromURL(%q) 返回了非 https 地址 %q", raw, repo.URL)
		}
	})
}
