// Command verify-isolation 是仓库的完整隔离自检器：
// 不依赖任何外部租约服务，直接编译真实程序并验证同机多实例并发隔离、
// 命令行与环境变量参数覆盖优先级、端口冲突显式拒绝、零宿主机越界写入与停机清零。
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
	flags := flag.NewFlagSet("verify-isolation", flag.ContinueOnError)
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

	workspace, err := localinst.NewWorkspace("eucli-verify-isolation-")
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

	v := &verifier{root: root, workspace: workspace}
	return v.Run(ctx)
}

var requiredRepositoryFiles = []string{
	"fw-app.json",
	"go.work",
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
