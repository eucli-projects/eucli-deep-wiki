// Command verify-inst-server 是隔离实例端到端验证原子：
// 在系统临时目录里用 GOWORK=off 分别编译真实的两侧程序，铺一份本地参考 Git 仓库，
// 直接通过仓内自隔离能力启动真实服务端，再用真实命令行完成纯网络黑盒验收，
// 最后停机并核对端口、零越界、受保护数据目录与仓库工作区。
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
	flags := flag.NewFlagSet("verify-inst-server", flag.ContinueOnError)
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

	workspace, err := localinst.NewWorkspace("eucli-verify-inst-server-")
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
