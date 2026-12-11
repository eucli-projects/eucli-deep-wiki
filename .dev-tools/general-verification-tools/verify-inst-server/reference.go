package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"devtools/common/gitserve"
	"devtools/common/instclient"
)

// 参考仓库的固定事实：内容里带一个独一无二的关键字，供检索与读取断言。
const (
	referenceRepositoryName = "reference"
	referenceBranch         = "main"
	referenceNeedle         = "verify-inst-needle"
	referenceReadmePath     = "README.md"
	referenceGuidePath      = "docs/guide.md"
	referenceSourcePath     = "src/main.go"
)

const (
	referenceReadme = "# eucli-deep-wiki 验证参考仓库\n" +
		"\n" +
		"本仓库由 verify-inst-server 在隔离临时目录生成，不依赖外网仓库服务。\n" +
		"\n" +
		referenceNeedle + " 出现在这里，供内容检索与文件读取验证使用。\n"
	referenceGuide = "# 验证指南\n" +
		"\n" +
		"目录树、文件读取与内容检索都经由同一条本地 HTTPS 链路。\n"
	referenceSource = "package main\n\nfunc main() {}\n"
)

// referenceRepository 是一份本地只读参考仓库与它的 HTTPS smart HTTP 服务。
type referenceRepository struct {
	// URL 是命令行注册仓库时使用的地址。
	URL string
	// CAPath 是签发本地服务证书的 CA 文件，供服务端子进程校验。
	CAPath string

	server *gitserve.Server
}

// startReferenceRepository 铺一份真实 Git 仓库，并在本机回环上以自签名 TLS 提供只读访问。
func startReferenceRepository(ctx context.Context, workspace *instclient.Workspace) (*referenceRepository, error) {
	projectRoot := workspace.Path("git")
	sourceDir := filepath.Join(projectRoot, "source")
	if err := writeReferenceFiles(sourceDir); err != nil {
		return nil, err
	}
	if err := createGitRepository(ctx, sourceDir); err != nil {
		return nil, err
	}

	bareParent := filepath.Join(projectRoot, "repos")
	if err := os.MkdirAll(bareParent, 0o755); err != nil {
		return nil, fmt.Errorf("创建裸仓库目录失败：%w", err)
	}
	bareDir := filepath.Join(bareParent, referenceRepositoryName+".git")
	if err := runGit(ctx, "", "clone", "-q", "--bare", sourceDir, bareDir); err != nil {
		return nil, fmt.Errorf("制作裸仓库失败：%w", err)
	}
	if err := runGit(ctx, bareDir, "update-server-info"); err != nil {
		return nil, fmt.Errorf("刷新仓库静态索引失败：%w", err)
	}

	server, err := gitserve.Start(projectRoot, bareParent)
	if err != nil {
		return nil, err
	}
	return &referenceRepository{
		URL:    server.URL(referenceRepositoryName),
		CAPath: server.CAFilePath(),
		server: server,
	}, nil
}

// Close 关闭参考仓库服务。
func (repository *referenceRepository) Close() error {
	if repository == nil || repository.server == nil {
		return nil
	}
	err := repository.server.Close()
	repository.server = nil
	return err
}

// writeReferenceFiles 铺出含多个目录与文件的参考仓库工作树。
func writeReferenceFiles(sourceDir string) error {
	files := map[string]string{
		referenceReadmePath: referenceReadme,
		referenceGuidePath:  referenceGuide,
		referenceSourcePath: referenceSource,
	}
	for relative, content := range files {
		path := filepath.Join(sourceDir, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("创建参考仓库目录失败：%w", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fmt.Errorf("写入参考仓库文件 %s 失败：%w", relative, err)
		}
	}
	return nil
}

// createGitRepository 把参考仓库工作树提交成一个 main 分支仓库。
func createGitRepository(ctx context.Context, sourceDir string) error {
	if err := runGit(ctx, "", "init", "-q", "-b", referenceBranch, sourceDir); err != nil {
		return fmt.Errorf("初始化参考仓库失败：%w", err)
	}
	if err := runGit(ctx, sourceDir, "add", "-A"); err != nil {
		return fmt.Errorf("暂存参考仓库文件失败：%w", err)
	}
	if err := runGit(ctx, sourceDir, "commit", "-q", "-m", "verify-inst-server reference"); err != nil {
		return fmt.Errorf("提交参考仓库失败：%w", err)
	}
	return nil
}

// runGit 跑一条真实 git 命令；身份与交互开关全部显式给出，不读取用户配置。
func runGit(ctx context.Context, dir string, args ...string) error {
	command := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		command.Dir = dir
	}
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=verify-inst-server",
		"GIT_AUTHOR_EMAIL=verify-inst-server@example.invalid",
		"GIT_COMMITTER_NAME=verify-inst-server",
		"GIT_COMMITTER_EMAIL=verify-inst-server@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
	)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
