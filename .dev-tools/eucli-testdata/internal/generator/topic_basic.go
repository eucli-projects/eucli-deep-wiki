package generator

import (
	"context"
	"fmt"

	"devtools/common/testdataspec"
)

const (
	basicReadme = `# basic-repo 参考仓库

由 eucli-testdata 生成的确定性最小参考仓库，用于托管、同步、目录树与文件读取验证。

## 内容

- ` + "`src/main.go`" + `：标准 Go 入口文件
- ` + "`docs/notes.md`" + `：使用说明
`
	basicSource = `package main

import "fmt"

func main() {
	fmt.Println("basic-repo")
}
`
	basicNotes = `# 使用说明

本仓库只包含最小合法结构，提交历史固定为两次提交，便于验证同步与目录树。
`
)

// createBasicRepo 生成最小合法本地参考 Git 仓库。
func createBasicRepo(ctx context.Context, target string, seed int64, count int) (string, error) {
	repositoryDir, _, err := allocateNamespace(target, testdataspec.TopicBasicRepo)
	if err != nil {
		return "", err
	}
	if err := initRepository(ctx, repositoryDir); err != nil {
		return "", fmt.Errorf("初始化 %s 失败：%w", testdataspec.TopicBasicRepo, err)
	}

	first := []repoFile{
		{path: "README.md", content: []byte(basicReadme)},
		{path: "src/main.go", content: []byte(basicSource)},
	}
	if err := commitFiles(ctx, repositoryDir, first, "basic-repo: 初始化最小参考仓库", firstCommitDate); err != nil {
		return "", err
	}
	second := []repoFile{
		{path: "docs/notes.md", content: []byte(basicNotes)},
	}
	if err := commitFiles(ctx, repositoryDir, second, "basic-repo: 补充使用说明", secondCommitDate); err != nil {
		return "", err
	}
	return repositoryDir, nil
}
