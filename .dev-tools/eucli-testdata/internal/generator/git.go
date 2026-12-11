package generator

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// 固定提交身份与时间：同一棵文件树在同一平台与 Git 版本下产出同一个提交 ID。
const (
	firstCommitDate  = "2026-12-11T00:00:00+00:00"
	secondCommitDate = "2026-12-11T00:30:00+00:00"

	gitAuthorName  = "eucli-testdata"
	gitAuthorEmail = "eucli-testdata@example.invalid"
)

// gitConfigArgs 逐条覆盖会影响提交结果的用户级配置，不依赖宿主机 Git 设置。
var gitConfigArgs = []string{
	"-c", "user.name=" + gitAuthorName,
	"-c", "user.email=" + gitAuthorEmail,
	"-c", "commit.gpgsign=false",
	"-c", "tag.gpgsign=false",
	"-c", "core.autocrlf=false",
	"-c", "core.eol=lf",
}

// initRepository 在目录里建一个 main 分支仓库；目录不存在时先建出来。
func initRepository(ctx context.Context, dir string) error {
	if err := ensureDirectory(dir); err != nil {
		return err
	}
	return runGit(ctx, dir, nil, "init", "-q", "-b", "main")
}

// commitFiles 在指定目录写下一批相对路径文件并提交。
//
// files 的顺序由调用方决定；写盘内容与顺序都稳定，因此树对象也稳定。
func commitFiles(ctx context.Context, dir string, files []repoFile, message string, date string) error {
	if err := writeRepoFiles(dir, files); err != nil {
		return err
	}
	if err := runGit(ctx, dir, nil, "add", "-A"); err != nil {
		return err
	}
	environment := map[string]string{
		"GIT_AUTHOR_DATE":    date,
		"GIT_COMMITTER_DATE": date,
	}
	return runGit(ctx, dir, environment, "commit", "-q", "-m", message)
}

// repoFile 是一个待写入仓库的文件，内容用字节承载以容纳二进制占位样本。
type repoFile struct {
	path    string
	content []byte
}

// writeRepoFiles 按给定顺序铺出文件树。
func writeRepoFiles(root string, files []repoFile) error {
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败：%w", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, file.content, 0o644); err != nil {
			return fmt.Errorf("写入文件 %s 失败：%w", file.path, err)
		}
	}
	return nil
}

// runGit 执行一条 git 命令；调用方显式给出目录与环境覆盖。
//
// 环境先剔除同名项再追加，避免继承的 GIT_* 参数把结果带偏；交互提示一律关闭。
func runGit(ctx context.Context, dir string, overrides map[string]string, args ...string) error {
	full := make([]string, 0, len(gitConfigArgs)+len(args))
	full = append(full, gitConfigArgs...)
	full = append(full, args...)

	command := exec.CommandContext(ctx, "git", full...)
	command.Dir = dir
	environment := mergedEnvironment(os.Environ(), map[string]string{
		"GIT_TERMINAL_PROMPT": "0",
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     gitAuthorName,
		"GIT_AUTHOR_EMAIL":    gitAuthorEmail,
		"GIT_COMMITTER_NAME":  gitAuthorName,
		"GIT_COMMITTER_EMAIL": gitAuthorEmail,
	})
	for key, value := range overrides {
		environment = setEnvironment(environment, key, value)
	}
	command.Env = environment

	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

// mergedEnvironment 复制继承环境并写入覆盖项（同名项不区分大小写）。
func mergedEnvironment(base []string, overrides map[string]string) []string {
	environment := append([]string(nil), base...)
	for key, value := range overrides {
		environment = setEnvironment(environment, key, value)
	}
	return environment
}

// setEnvironment 删除同名项后追加一项，保持其余环境原样。
func setEnvironment(environment []string, key string, value string) []string {
	filtered := make([]string, 0, len(environment)+1)
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, key) {
			continue
		}
		filtered = append(filtered, entry)
	}
	return append(filtered, key+"="+value)
}
