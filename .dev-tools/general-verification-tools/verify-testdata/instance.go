package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"devtools/common/gitserve"
	"devtools/common/localinst"
	"devtools/common/testdataspec"
)

// prepareShowcase 生成一份全新的 showcase 场景包，作为端到端验收的数据源。
func (v *verifier) prepareShowcase(ctx context.Context) error {
	root := v.workspace.Path("showcase")
	if _, err := v.generateShowcase(ctx, root); err != nil {
		return err
	}
	key, err := inspectShowcase(root)
	if err != nil {
		return err
	}
	v.apiKey = key
	fmt.Printf("[验证] showcase 场景包就绪：%s\n", root)
	return nil
}

// prepareReference 把生成出的 multi-lang-repo 做成裸仓库，并以只读 HTTPS 提供。
func (v *verifier) prepareReference(ctx context.Context) error {
	served, err := v.ensureWorkspaceDirectory("served")
	if err != nil {
		return err
	}
	bareRoot := filepath.Join(served, "repos")
	if err := os.MkdirAll(bareRoot, 0o755); err != nil {
		return fmt.Errorf("创建裸仓库根目录失败：%w", err)
	}
	source := v.workspace.Path("showcase", testdataspec.TopicMultiLangRepo)
	bare := filepath.Join(bareRoot, servedRepositoryName+".git")
	if err := runGit(ctx, "", nil, "clone", "-q", "--bare", source, bare); err != nil {
		return fmt.Errorf("制作生成仓库的裸仓库失败：%w", err)
	}
	if err := runGit(ctx, bare, nil, "update-server-info"); err != nil {
		return fmt.Errorf("刷新仓库静态索引失败：%w", err)
	}

	server, err := gitserve.Start(served, bareRoot)
	if err != nil {
		return err
	}
	v.reference = server
	fmt.Printf("[验证] 本地只读参考仓库就绪：%s\n", server.URL(servedRepositoryName))
	return nil
}

func (v *verifier) closeReference() {
	if v.reference == nil {
		return
	}
	if err := v.reference.Close(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "关闭参考仓库服务失败：%v\n", err)
	}
}

// startInstance 使用生成的配置与动态空闲端口拉起隔离服务端实例。
func (v *verifier) startInstance(ctx context.Context) error {
	configPath := v.workspace.Path("showcase", testdataspec.ConfigFileName)
	handle, err := localinst.StartServer(ctx, localinst.StartOptions{
		ServerExe:    v.serverExe,
		InstanceDir:  v.workspace.Path("instance"),
		ConfigPath:   configPath,
		InstanceName: "verify-testdata",
		HTTPAddress:  "127.0.0.1:0",
		GitCA:        v.reference.CAFilePath(),
		IsolateHome:  true,
	})
	if err != nil {
		return fmt.Errorf("拉起隔离实例失败：%w", err)
	}
	v.instance = handle
	return nil
}

// checkInstance 核对进程就绪、实例日志与生成画像的钥匙不外泄。
func (v *verifier) checkInstance() error {
	logText, err := v.instance.LogText()
	if err != nil {
		return err
	}
	if !strings.Contains(logText, "is ready") {
		return fmt.Errorf("服务端日志未出现就绪行 is ready：\n%s", logText)
	}
	if strings.Contains(logText, v.apiKey) {
		return fmt.Errorf("服务端日志泄露了生成画像的接口口令")
	}

	configPath := v.workspace.Path("cli", "config.json")
	if err := writeCLIConfig(configPath, v.instance.BaseURL, v.apiKey); err != nil {
		return err
	}
	v.cliConfig = configPath

	fmt.Printf("[验证] 隔离实例已就绪：instance=verify-testdata api=%d data=%s\n",
		v.instance.Port, v.instance.DataDir)
	return nil
}

func (v *verifier) stopInstance(ctx context.Context) error {
	if err := v.instance.Stop(ctx); err != nil {
		return fmt.Errorf("停止隔离实例失败：%w", err)
	}
	v.stopped = true
	fmt.Printf("[验证] 停机完成且隔离端口 %d 已关闭\n", v.instance.Port)
	return nil
}

func writeCLIConfig(path string, server string, key string) error {
	document := map[string]string{"server": server, "apiKey": key}
	payload, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("生成命令行配置失败：%w", err)
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建命令行配置目录失败：%w", err)
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return fmt.Errorf("写入命令行配置 %s 失败：%w", path, err)
	}
	return nil
}
