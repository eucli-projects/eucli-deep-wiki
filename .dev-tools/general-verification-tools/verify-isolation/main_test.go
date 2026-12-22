package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveRepositoryRoot(t *testing.T) {
	t.Run("缺少必需文件时拒绝", func(t *testing.T) {
		if _, err := resolveRepositoryRoot(t.TempDir()); err == nil {
			t.Fatal("期望返回错误")
		}
	})

	t.Run("结构完整时返回绝对路径", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "repo")
		for _, rel := range requiredRepositoryFiles {
			path := filepath.Join(root, rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(path, []byte("ok\n"), 0o600); err != nil {
				t.Fatalf("write: %v", err)
			}
		}
		got, err := resolveRepositoryRoot(root)
		if err != nil {
			t.Fatalf("resolveRepositoryRoot() error = %v", err)
		}
		want, _ := filepath.Abs(root)
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestRunHelpAndInvalidRoot(t *testing.T) {
	if err := run(context.Background(), []string{"-help"}); err != nil {
		t.Fatalf("run(-help) error = %v", err)
	}
	err := run(context.Background(), []string{"-root", t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "fw-app.json") {
		t.Fatalf("期望缺少 fw-app.json 错误，实际 %v", err)
	}
}
