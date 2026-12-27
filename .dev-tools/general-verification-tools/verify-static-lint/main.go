// Command verify-static-lint 是静态检查原子：
// 逐个模块执行 gofmt、golangci-lint（使用模块级 .golangci.yml）与 go vet，
// 并在 GOWORK=off 下硬校验两侧独立编译。
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// goModule 是仓库内一个独立构建的 Go 模块。
type goModule struct {
	name string
	dir  string
}

// 仓库内全部 Go 模块；新增模块必须在这里登记，否则不会进入静态门禁。
var goModules = []goModule{
	{name: "server", dir: "server"},
	{name: "cli", dir: "cli"},
	{name: "guard", dir: "guard"},
	{name: "tools/pack", dir: filepath.Join("tools", "pack")},
	{name: "tools/version", dir: filepath.Join("tools", "version")},
	{name: ".dev-tools", dir: ".dev-tools"},
}

// 宪章红线 1 的硬校验对象：两侧必须能在 GOWORK=off 下各自独立编译。
var independentModules = []goModule{
	{name: "server", dir: "server"},
	{name: "cli", dir: "cli"},
}

var skipFormatDirs = map[string]bool{
	".git": true, "vendor": true, "dist": true, ".tmp": true, ".cache": true,
}

// checkStep 是一条按顺序执行的检查命令。
type checkStep struct {
	name    string
	dir     string
	command string
	args    []string
	// env 为 nil 表示继承当前进程环境；否则使用给定环境（用于 GOWORK=off 硬校验）。
	env []string
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("verify-static-lint", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	rootValue := flags.String("root", ".", "仓库根目录")
	binFlag := flags.String("golangci-lint-bin", "", "golangci-lint 可执行文件；留空时依次回退到 GOLANGCI_LINT_BIN 环境变量与 PATH 查找")
	if err := flags.Parse(args); err != nil {
		return err
	}
	root, err := resolveRepositoryRoot(*rootValue)
	if err != nil {
		return err
	}
	lintBin, err := resolveGolangciLint(*binFlag, os.Getenv, exec.LookPath)
	if err != nil {
		return err
	}

	for _, module := range goModules {
		if err := checkGofmt(ctx, filepath.Join(root, module.dir), module.name); err != nil {
			return err
		}
	}

	steps := make([]checkStep, 0, len(goModules)*3+len(independentModules))
	steps = append(steps, buildLintSteps(root, lintBin)...)
	steps = append(steps, buildVetSteps(root)...)
	steps = append(steps, buildIndependentBuildSteps(root, os.Environ())...)
	for _, step := range steps {
		if err := runStep(ctx, step); err != nil {
			return err
		}
	}
	fmt.Printf("静态检查全部通过（%d 个模块，%d 步）\n", len(goModules), len(steps))
	return nil
}

// resolveRepositoryRoot 规范化仓库根目录，并确认应用清单、工作区与每个模块的 go.mod/.golangci.yml 齐备。
func resolveRepositoryRoot(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("仓库根目录不能为空")
	}
	root, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("解析仓库根目录失败：%w", err)
	}
	for _, required := range []string{"fw-app.json", "go.work"} {
		if err := requireFile(root, required); err != nil {
			return "", err
		}
	}
	for _, module := range goModules {
		modDir := filepath.Join(root, module.dir)
		if err := requireFile(modDir, "go.mod"); err != nil {
			return "", fmt.Errorf("模块 %s 不完整：%w", module.name, err)
		}
		if err := requireFile(modDir, ".golangci.yml"); err != nil {
			return "", fmt.Errorf("模块 %s 缺少版本化 lint 配置：%w", module.name, err)
		}
	}
	return root, nil
}

// requireFile 确认 dir 下的 name 是普通文件。
func requireFile(dir string, name string) error {
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("缺少 %s：%w", path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s 必须是文件", path)
	}
	return nil
}

// resolveGolangciLint 按「命令行参数 > 环境变量 GOLANGCI_LINT_BIN > PATH 查找」的顺序确定可执行文件。
func resolveGolangciLint(flagValue string, getenv func(string) string, lookPath func(string) (string, error)) (string, error) {
	if trimmed := strings.TrimSpace(flagValue); trimmed != "" {
		return trimmed, nil
	}
	if trimmed := strings.TrimSpace(getenv("GOLANGCI_LINT_BIN")); trimmed != "" {
		return trimmed, nil
	}
	path, err := lookPath("golangci-lint")
	if err != nil {
		return "", errors.New("未找到 golangci-lint：请通过 -golangci-lint-bin 参数、GOLANGCI_LINT_BIN 环境变量或将其加入 PATH 提供")
	}
	return path, nil
}

// checkGofmt 核对模块内全部 .go 文件符合 gofmt 标准格式。
func checkGofmt(ctx context.Context, modDir, modName string) error {
	var goFiles []string
	err := filepath.WalkDir(modDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() && p != modDir {
			if skipFormatDirs[d.Name()] || fileExists(filepath.Join(p, "go.mod")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".go") {
			rel, rerr := filepath.Rel(modDir, p)
			if rerr != nil {
				return rerr
			}
			goFiles = append(goFiles, rel)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("扫描模块 %s 的 Go 文件失败：%w", modName, err)
	}
	if len(goFiles) == 0 {
		return nil
	}
	fmt.Printf("[静态检查] gofmt %s\n", modName)
	args := append([]string{"-l"}, goFiles...)
	cmd := exec.CommandContext(ctx, "gofmt", args...)
	cmd.Dir = modDir
	var outBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gofmt %s 执行失败：%w", modName, err)
	}
	if unformatted := strings.TrimSpace(outBuf.String()); unformatted != "" {
		return fmt.Errorf("gofmt %s 发现未格式化文件：\n%s", modName, unformatted)
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// buildLintSteps 对每个模块先校验其 .golangci.yml，再执行 golangci-lint run。
func buildLintSteps(root, lintBin string) []checkStep {
	steps := make([]checkStep, 0, len(goModules)*2)
	for _, module := range goModules {
		modDir := filepath.Join(root, module.dir)
		configPath := filepath.Join(modDir, ".golangci.yml")
		steps = append(steps,
			checkStep{
				name:    "golangci-lint 配置校验 " + module.name,
				dir:     modDir,
				command: lintBin,
				args:    []string{"config", "verify", "--config", configPath},
			},
			checkStep{
				name:    "golangci-lint " + module.name,
				dir:     modDir,
				command: lintBin,
				// 缓存目录由全机共享：与其它仓库的 lint 实例串行等待锁，避免并行检测直接失败。
				args: []string{
					"run", "--allow-serial-runners",
					"--config", configPath,
					"--max-issues-per-linter=0", "--max-same-issues=0",
					"./...",
				},
			},
		)
	}
	return steps
}

// buildVetSteps 对每个模块执行 go vet。
func buildVetSteps(root string) []checkStep {
	steps := make([]checkStep, 0, len(goModules))
	for _, module := range goModules {
		steps = append(steps, checkStep{
			name:    "go vet " + module.name,
			dir:     filepath.Join(root, module.dir),
			command: "go",
			args:    []string{"vet", "./..."},
		})
	}
	return steps
}

// buildIndependentBuildSteps 在显式 GOWORK=off 下分别独立编译两侧。
func buildIndependentBuildSteps(root string, baseEnv []string) []checkStep {
	steps := make([]checkStep, 0, len(independentModules))
	for _, module := range independentModules {
		steps = append(steps, checkStep{
			name:    module.name + " 在 GOWORK=off 下独立编译",
			dir:     filepath.Join(root, module.dir),
			command: "go",
			args:    []string{"build", "./..."},
			env:     goworkOffEnv(baseEnv),
		})
	}
	return steps
}

// goworkOffEnv 复制继承环境，移除大小写不敏感的既有 GOWORK 项，再显式写入 GOWORK=off。
func goworkOffEnv(base []string) []string {
	env := make([]string, 0, len(base)+1)
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "GOWORK") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "GOWORK=off")
}

// runStep 执行一条检查命令，输出原样透传，失败即中止。
func runStep(ctx context.Context, step checkStep) error {
	fmt.Printf("[静态检查] %s\n", step.name)
	cmd := exec.CommandContext(ctx, step.command, step.args...)
	cmd.Dir = step.dir
	cmd.Env = step.env
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s 失败：%w", step.name, err)
	}
	return nil
}
