// Command verify-testdata 是测试数据生成器的全生命周期验证原子：
// 在隔离临时目录里校验必备基底、主题原子与场景预设，复证确定性、
// 防重追加、安全重置与非法目标拦截；随后经 eucli-inst 托管真实服务端，
// 用真实命令行完成纯网络业务验收，并验证异常样本被明确拒绝。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"devtools/common/instclient"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) (err error) {
	flags := flag.NewFlagSet("verify-testdata", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	rootValue := flags.String("root", ".", "仓库根目录")
	instBinValue := flags.String("inst-bin", "", "eucli-inst 可执行文件；留空时依次回退到 EUCLI_INST_BIN 环境变量与 PATH 查找")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	root, err := resolveRepositoryRoot(*rootValue)
	if err != nil {
		return err
	}
	instBinary, err := resolveInstBinary(*instBinValue, os.Getenv, exec.LookPath)
	if err != nil {
		return err
	}
	inst, err := instclient.New(instBinary)
	if err != nil {
		return err
	}

	workspace, err := instclient.NewWorkspace("eucli-verify-testdata-")
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := workspace.Close(); closeErr != nil {
			if err == nil {
				err = closeErr
				return
			}
			_, _ = fmt.Fprintf(os.Stderr, "清理临时工作目录失败：%v\n", closeErr)
		}
	}()

	verification := &verifier{root: root, workspace: workspace, inst: inst}
	return verification.Run(ctx)
}

// requiredRepositoryFiles 是一次验证跑起来所依赖的仓库事实。
var requiredRepositoryFiles = []string{
	"fw-app.json",
	"go.work",
	filepath.Join(".dev-tools", "go.mod"),
	filepath.Join(".dev-tools", "eucli-testdata", "main.go"),
	filepath.Join(".dev-tools", "general-verification-tools", "verify-testdata", "eucli-inst.toml"),
	filepath.Join("server", "go.mod"),
	filepath.Join("cli", "go.mod"),
}

// resolveRepositoryRoot 规范化仓库根目录，并确认验证需要的文件齐备。
func resolveRepositoryRoot(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", errors.New("仓库根目录不能为空")
	}
	root, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("解析仓库根目录失败：%w", err)
	}
	for _, required := range requiredRepositoryFiles {
		path := filepath.Join(root, required)
		info, statErr := os.Stat(path)
		if statErr != nil {
			return "", fmt.Errorf("仓库根目录 %s 缺少 %s：%w", root, required, statErr)
		}
		if info.IsDir() {
			return "", fmt.Errorf("仓库根目录 %s 的 %s 必须是文件", root, required)
		}
	}
	return root, nil
}

// resolveInstBinary 按「命令行参数 > 环境变量 EUCLI_INST_BIN > PATH 查找」的顺序确定可执行文件。
func resolveInstBinary(flagValue string, getenv func(string) string, lookPath func(string) (string, error)) (string, error) {
	if trimmed := strings.TrimSpace(flagValue); trimmed != "" {
		return trimmed, nil
	}
	if trimmed := strings.TrimSpace(getenv("EUCLI_INST_BIN")); trimmed != "" {
		return trimmed, nil
	}
	path, err := lookPath("eucli-inst")
	if err != nil {
		return "", errors.New("未找到 eucli-inst：请通过 -inst-bin 参数、EUCLI_INST_BIN 环境变量或将其加入 PATH 提供")
	}
	return path, nil
}
