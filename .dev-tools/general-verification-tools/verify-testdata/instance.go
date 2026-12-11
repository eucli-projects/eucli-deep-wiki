package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"devtools/common/gitserve"
	"devtools/common/instclient"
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

// closeReference 关闭参考仓库服务；错误只报告，不覆盖主流程结论。
func (v *verifier) closeReference() {
	if v.reference == nil {
		return
	}
	if err := v.reference.Close(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "关闭参考仓库服务失败：%v\n", err)
	}
}

// startInstance 经 eucli-inst 拉起使用生成配置的隔离服务端实例。
func (v *verifier) startInstance(ctx context.Context) error {
	summary, err := v.inst.Validate(ctx, v.root, manifestPath)
	if err != nil {
		return fmt.Errorf("接入清单校验失败：%w", err)
	}
	if !containsString(summary.Ports, serverProcessName) {
		return fmt.Errorf("接入清单缺少 %s 端口：%v", serverProcessName, summary.Ports)
	}

	lease, err := v.inst.Up(ctx, instclient.UpOptions{
		RepoRoot:   v.root,
		Manifest:   manifestPath,
		TTLSeconds: leaseTTLSeconds,
		Vars: map[string]string{
			"server_exe":  v.serverExe,
			"git_ca":      v.reference.CAFilePath(),
			"data_config": v.workspace.Path("showcase", testdataspec.ConfigFileName),
		},
	})
	if err != nil {
		return fmt.Errorf("拉起隔离实例失败：%w", err)
	}
	// 先把租约记下来：此后任何断言失败都必须走统一的停机清理。
	v.lease = lease
	return nil
}

// checkInstance 核对租约记录、进程就绪与生成画像的钥匙不外泄。
func (v *verifier) checkInstance() error {
	port, ok := v.lease.Ports[serverProcessName]
	if !ok {
		return fmt.Errorf("租约 %s 未分配 %s 端口：%v", v.lease.LeaseID, serverProcessName, v.lease.Ports)
	}
	if v.lease.State != "running" {
		return fmt.Errorf("租约 %s 状态 = %q，期望 running", v.lease.LeaseID, v.lease.State)
	}
	process, ok := findProcess(v.lease, serverProcessName)
	if !ok {
		return fmt.Errorf("租约 %s 缺少受托管进程 %s", v.lease.LeaseID, serverProcessName)
	}
	if !process.Running || !process.Ready {
		return fmt.Errorf("受托管进程 %s 未就绪（running=%t ready=%t）", process.Name, process.Running, process.Ready)
	}

	logPayload, err := os.ReadFile(process.LogFile)
	if err != nil {
		return fmt.Errorf("读取进程日志 %s 失败：%w", process.LogFile, err)
	}
	logText := string(logPayload)
	if !strings.Contains(logText, "is ready") {
		return fmt.Errorf("服务端日志未出现就绪行 is ready：\n%s", logText)
	}
	if strings.Contains(logText, v.apiKey) {
		return fmt.Errorf("服务端日志泄露了生成画像的接口口令")
	}

	configPath := v.workspace.Path("cli", "config.json")
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	if err := writeCLIConfig(configPath, serverURL, v.apiKey); err != nil {
		return err
	}
	v.cliConfig = configPath

	fmt.Printf("[验证] 隔离实例已就绪：lease=%s instance=%s api=%d data=%s\n",
		v.lease.LeaseID, v.lease.Instance, port, v.lease.Dirs.Data)
	return nil
}

// stopInstance 经 eucli-inst 停机，并核对零污染核验报告。
func (v *verifier) stopInstance(ctx context.Context) error {
	result, err := v.inst.Down(ctx, v.lease.LeaseID, true)
	if err != nil {
		return fmt.Errorf("停止隔离实例失败：%w", err)
	}
	if result.Lease.State != "stopped" {
		return fmt.Errorf("租约 %s 停机后状态 = %q，期望 stopped", result.Lease.LeaseID, result.Lease.State)
	}
	if result.ProtectReport == nil {
		return fmt.Errorf("eucli-inst 未返回零污染核验报告")
	}
	if !result.ProtectReport.Clean {
		return fmt.Errorf("零污染核验未通过：%s", describeProtectReport(result.ProtectReport))
	}
	if result.ProtectReport.Git == nil || result.ProtectReport.Git.Changed {
		return fmt.Errorf("仓库工作区在实例运行期间发生了变化：%s", describeProtectReport(result.ProtectReport))
	}
	v.stopped = true
	fmt.Printf("[验证] 停机与零污染核验通过：lease=%s protect=clean git=unchanged\n", result.Lease.LeaseID)
	return nil
}

// writeCLIConfig 写一份只含连接事实的命令行配置。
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
