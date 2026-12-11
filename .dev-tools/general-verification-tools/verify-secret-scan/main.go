// Command verify-secret-scan 是静态密钥扫描原子：
// 基于 gitleaks 对工作区、暂存区与全量提交历史执行扫描，统一使用仓库根 .gitleaks.toml。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// scanMode 是 gitleaks 的扫描范围模式。
type scanMode string

const (
	modeAll    scanMode = "all"
	modeDir    scanMode = "dir"
	modeStaged scanMode = "staged"
	modeGit    scanMode = "git"

	supportedModes = "all、dir、staged 或 git"
)

// scanStep 是一条按顺序执行的密钥扫描命令。
type scanStep struct {
	name string
	args []string
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("verify-secret-scan", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	rootValue := flags.String("root", ".", "仓库根目录")
	binFlag := flags.String("gitleaks-bin", "", "gitleaks 可执行文件；留空时依次回退到 GITLEAKS_BIN 环境变量与 PATH 查找")
	modeValue := flags.String("mode", string(modeAll), "扫描模式："+supportedModes)
	if err := flags.Parse(args); err != nil {
		return err
	}
	mode, err := parseScanMode(*modeValue)
	if err != nil {
		return err
	}
	root, err := resolveRepositoryRoot(*rootValue)
	if err != nil {
		return err
	}
	gitleaksBin, err := resolveGitleaksBin(*binFlag, os.Getenv, exec.LookPath)
	if err != nil {
		return err
	}
	steps, err := buildScanSteps(mode, filepath.Join(root, ".gitleaks.toml"), root)
	if err != nil {
		return err
	}
	for _, step := range steps {
		if err := runStep(ctx, gitleaksBin, step, os.Stdout, os.Stderr); err != nil {
			return err
		}
	}
	fmt.Printf("静态密钥扫描全部通过（模式 %s，共 %d 项）\n", mode, len(steps))
	return nil
}

// parseScanMode 校验并规范化扫描模式，未知模式显式报错。
func parseScanMode(value string) (scanMode, error) {
	mode := scanMode(strings.TrimSpace(value))
	switch mode {
	case modeAll, modeDir, modeStaged, modeGit:
		return mode, nil
	default:
		return "", fmt.Errorf("未知扫描模式 %q：只支持 %s", value, supportedModes)
	}
}

// resolveRepositoryRoot 规范化仓库根目录，并校验应用清单、工作区与密钥扫描配置。
func resolveRepositoryRoot(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("仓库根目录不能为空")
	}
	root, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("解析仓库根目录失败：%w", err)
	}
	for _, required := range []string{"fw-app.json", "go.work", ".gitleaks.toml"} {
		path := filepath.Join(root, required)
		info, err := os.Stat(path)
		if err != nil {
			return "", fmt.Errorf("仓库根目录 %s 缺少 %s：%w", root, required, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("仓库根目录 %s 的 %s 必须是文件", root, required)
		}
	}
	if err := validateFwApp(filepath.Join(root, "fw-app.json")); err != nil {
		return "", err
	}
	if err := validateGitleaksConfig(filepath.Join(root, ".gitleaks.toml")); err != nil {
		return "", err
	}
	return root, nil
}

// validateFwApp 确认 fw-app.json 是合法 JSON 对象。
func validateFwApp(path string) error {
	payload, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	var document map[string]any
	if err := json.Unmarshal(payload, &document); err != nil {
		return fmt.Errorf("解析 %s 失败：%w", path, err)
	}
	return nil
}

// validateGitleaksConfig 确认 [extend] 显式声明 useDefault = true，保证继承官方规则集。
func validateGitleaksConfig(path string) error {
	payload, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	section := ""
	for _, rawLine := range strings.Split(string(payload), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.Index(line, "]")
			if end < 0 {
				section = ""
				continue
			}
			section = strings.TrimSpace(strings.TrimPrefix(line[:end], "["))
			continue
		}
		if section != "extend" {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) != "useDefault" {
			continue
		}
		if strings.EqualFold(stripInlineComment(value), "true") {
			return nil
		}
	}
	return fmt.Errorf("%s 的 [extend] 必须显式声明 useDefault = true", path)
}

// stripInlineComment 去掉 TOML 行内注释；布尔值场景无需处理字符串内的 #。
func stripInlineComment(value string) string {
	if index := strings.Index(value, "#"); index >= 0 {
		value = value[:index]
	}
	return strings.TrimSpace(value)
}

// resolveGitleaksBin 按「命令行参数 > 环境变量 GITLEAKS_BIN > PATH 查找」的顺序确定可执行文件。
func resolveGitleaksBin(flagValue string, getenv func(string) string, lookPath func(string) (string, error)) (string, error) {
	if trimmed := strings.TrimSpace(flagValue); trimmed != "" {
		return trimmed, nil
	}
	if trimmed := strings.TrimSpace(getenv("GITLEAKS_BIN")); trimmed != "" {
		return trimmed, nil
	}
	path, err := lookPath("gitleaks")
	if err != nil {
		return "", errors.New("未找到 gitleaks：请通过 -gitleaks-bin 参数、GITLEAKS_BIN 环境变量或将其加入 PATH 提供")
	}
	return path, nil
}

// buildScanSteps 按扫描模式组装 gitleaks 命令；每条命令均显式指定仓内配置、去横幅与脱敏。
func buildScanSteps(mode scanMode, configPath, target string) ([]scanStep, error) {
	dirStep := scanStep{
		name: "工作区扫描（含未跟踪文件）",
		args: []string{"dir", "--config", configPath, "--no-banner", "--redact", "--verbose", target},
	}
	stagedStep := scanStep{
		name: "暂存区扫描",
		args: []string{"git", "--config", configPath, "--no-banner", "--redact", "--verbose", "--staged", target},
	}
	gitStep := scanStep{
		name: "全量提交历史扫描",
		args: []string{"git", "--config", configPath, "--no-banner", "--redact", "--verbose", "--log-opts=--all", target},
	}
	switch mode {
	case modeDir:
		return []scanStep{dirStep}, nil
	case modeStaged:
		return []scanStep{stagedStep}, nil
	case modeGit:
		return []scanStep{gitStep}, nil
	case modeAll:
		return []scanStep{dirStep, stagedStep, gitStep}, nil
	default:
		return nil, fmt.Errorf("未知扫描模式 %q：只支持 %s", mode, supportedModes)
	}
}

// runStep 执行一条扫描命令，输出原样透传，失败即中止。
func runStep(ctx context.Context, gitleaksBin string, step scanStep, stdout, stderr io.Writer) error {
	if _, err := fmt.Fprintf(stdout, "[密钥扫描] %s\n", step.name); err != nil {
		return fmt.Errorf("输出扫描步骤标题失败：%w", err)
	}
	cmd := exec.CommandContext(ctx, gitleaksBin, step.args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s 失败：%w", step.name, err)
	}
	return nil
}
