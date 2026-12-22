// Command verify-testdata 是测试数据生成器的全生命周期验证原子：
// 在隔离临时目录里校验必备基底、主题原子与场景预设，复证确定性、
// 防重追加、安全重置与非法目标拦截；随后直接通过仓内自隔离能力启动真实服务端，
// 用真实命令行完成纯网络业务验收，并验证异常样本被明确拒绝。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"devtools/common/localinst"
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

	workspace, err := localinst.NewWorkspace("eucli-verify-testdata-")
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

	verification := &verifier{root: root, workspace: workspace}
	return verification.Run(ctx)
}

var requiredRepositoryFiles = []string{
	"fw-app.json",
	"go.work",
	filepath.Join(".dev-tools", "go.mod"),
	filepath.Join(".dev-tools", "eucli-testdata", "main.go"),
	filepath.Join("server", "go.mod"),
	filepath.Join("cli", "go.mod"),
}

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
