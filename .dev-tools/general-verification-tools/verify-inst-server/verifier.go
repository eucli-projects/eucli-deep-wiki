package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"devtools/common/instclient"
)

const (
	// manifestPath 是仓库里声明隔离实例的默认清单位置。
	manifestPath = "launch/eucli-inst.toml"
	// serverProcessName 是清单里受托管服务端进程的逻辑名。
	serverProcessName = "api"
	// leaseTTLSeconds 给租约一个明确上限：验证异常中断时也不会长期占住资源。
	leaseTTLSeconds = 900
	// portCloseDeadline 是停机后等待端口关闭的上限。
	portCloseDeadline = 5 * time.Second
)

// verifier 持有一次端到端验证的全部上下文。
type verifier struct {
	root      string
	inst      *instclient.Client
	workspace *instclient.Workspace

	serverExe string
	clientExe string
	reference *referenceRepository
	cliConfig string
	profile   serviceProfile

	gitBefore []string
	lease     instclient.Lease
	stopped   bool
}

// Run 按顺序推进全部验收阶段；任何一步失败都保留已获得的诊断信息。
func (v *verifier) Run(ctx context.Context) (err error) {
	if err := v.validateManifest(ctx); err != nil {
		return err
	}
	if err := v.buildBinaries(ctx); err != nil {
		return err
	}
	if err := v.prepareReference(ctx); err != nil {
		return err
	}
	defer v.closeReference()

	if err := v.snapshotWorkspace(ctx); err != nil {
		return err
	}
	if err := v.startInstance(ctx); err != nil {
		return err
	}
	defer func() {
		if v.stopped {
			return
		}
		stopErr := v.stopInstance(ctx)
		if stopErr == nil {
			return
		}
		if err == nil {
			err = stopErr
			return
		}
		_, _ = fmt.Fprintf(os.Stderr, "清理隔离实例失败：%v\n", stopErr)
	}()

	if err := v.checkInstanceRecord(); err != nil {
		return err
	}
	if err := v.checkServerStartup(); err != nil {
		return err
	}
	if err := v.checkNetworkSurface(ctx); err != nil {
		return err
	}
	if err := v.checkAuthGate(ctx); err != nil {
		return err
	}
	if err := v.checkBusinessChain(ctx); err != nil {
		return err
	}
	if err := v.stopInstance(ctx); err != nil {
		return err
	}
	if err := v.checkShutdown(ctx); err != nil {
		return err
	}

	fmt.Println("[验证] 隔离实例端到端验收全部通过")
	return nil
}

// validateManifest 先离线校验接入清单，避免把清单错误拖到拉起阶段。
func (v *verifier) validateManifest(ctx context.Context) error {
	summary, err := v.inst.Validate(ctx, v.root, manifestPath)
	if err != nil {
		return fmt.Errorf("接入清单校验失败：%w", err)
	}
	if !containsString(summary.Ports, "api") {
		return fmt.Errorf("接入清单缺少 api 端口：%v", summary.Ports)
	}
	fmt.Printf("[验证] 清单校验通过：app=%s ports=%v processes=%d render=%d\n",
		summary.App, summary.Ports, summary.Processes, summary.RenderTargets)
	return nil
}

// buildBinaries 在隔离临时目录内分别独立编译两侧真实程序。
func (v *verifier) buildBinaries(ctx context.Context) error {
	binaries, err := instclient.BuildBinaries(ctx, v.root, v.workspace.Path("bin"))
	if err != nil {
		return err
	}
	v.serverExe = binaries.Server
	v.clientExe = binaries.Client
	fmt.Printf("[验证] GOWORK=off 双侧独立编译完成：\n  服务端 %s\n  命令行 %s\n", v.serverExe, v.clientExe)
	return nil
}

// prepareReference 铺本地参考 Git 仓库并启动只读 HTTPS 服务。
func (v *verifier) prepareReference(ctx context.Context) error {
	repository, err := startReferenceRepository(ctx, v.workspace)
	if err != nil {
		return err
	}
	v.reference = repository
	fmt.Printf("[验证] 本地参考 Git 仓库就绪：%s\n", repository.URL)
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

// snapshotWorkspace 记录验证开始前仓库工作区的只读状态。
func (v *verifier) snapshotWorkspace(ctx context.Context) error {
	status, err := instclient.SnapshotGitStatus(ctx, v.root)
	if err != nil {
		return err
	}
	v.gitBefore = status
	return nil
}

// startInstance 经 eucli-inst 拉起隔离服务端实例。
func (v *verifier) startInstance(ctx context.Context) error {
	lease, err := v.inst.Up(ctx, instclient.UpOptions{
		RepoRoot:   v.root,
		Manifest:   manifestPath,
		TTLSeconds: leaseTTLSeconds,
		Vars: map[string]string{
			"server_exe": v.serverExe,
			"git_ca":     v.reference.CAPath,
		},
	})
	if err != nil {
		return fmt.Errorf("拉起隔离实例失败：%w", err)
	}
	// 先把租约记下来：此后任何断言失败都必须走统一的停机清理。
	v.lease = lease
	return nil
}

// checkInstanceRecord 核对租约记录本身：状态、进程与 api 端口。
func (v *verifier) checkInstanceRecord() error {
	port, ok := v.lease.Ports["api"]
	if !ok {
		return fmt.Errorf("租约 %s 未分配 api 端口：%v", v.lease.LeaseID, v.lease.Ports)
	}
	if v.lease.State != "running" {
		return fmt.Errorf("租约 %s 状态 = %q，期望 running", v.lease.LeaseID, v.lease.State)
	}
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

// checkShutdown 核对停机后的事实：端口关闭、无残留租约、仓库工作区未变。
func (v *verifier) checkShutdown(ctx context.Context) error {
	if err := waitPortClosed(ctx, v.lease.Ports["api"]); err != nil {
		return err
	}
	fmt.Printf("[验证] 隔离端口 %d 已关闭\n", v.lease.Ports["api"])

	leases, err := v.inst.List(ctx)
	if err != nil {
		return fmt.Errorf("读取租约列表失败：%w", err)
	}
	for _, lease := range leases {
		if lease.LeaseID == v.lease.LeaseID {
			return fmt.Errorf("租约 %s 在停机后仍出现在 ls 输出中", lease.LeaseID)
		}
		if lease.State == "running" && samePath(lease.RepoRoot, v.root) {
			return fmt.Errorf("仓库 %s 仍残留运行中的租约 %s", v.root, lease.LeaseID)
		}
	}
	fmt.Printf("[验证] 本次租约已释放，无同仓库残留活跃租约（服务端当前租约总数 %d）\n", len(leases))

	status, err := instclient.SnapshotGitStatus(ctx, v.root)
	if err != nil {
		return err
	}
	if err := instclient.CompareGitStatus(v.gitBefore, status); err != nil {
		return err
	}
	fmt.Println("[验证] 源码树 git status 验证前后一致")
	return nil
}

// waitPortClosed 在有限时间内等待端口不再接受连接。
func waitPortClosed(ctx context.Context, port uint16) error {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	deadline := time.Now().Add(portCloseDeadline)
	for {
		if !portAcceptsConnection(address) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("端口 %s 在实例停止后仍在监听", address)
		}
		timer := time.NewTimer(100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// portAcceptsConnection 探测地址是否仍能建立 TCP 连接。
func portAcceptsConnection(address string) bool {
	connection, err := net.DialTimeout("tcp", address, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = connection.Close()
	return true
}

// describeProtectReport 把零污染报告渲染成一段可读文字。
func describeProtectReport(report *instclient.ProtectReport) string {
	var builder strings.Builder
	_, _ = fmt.Fprintf(&builder, "clean=%t", report.Clean)
	for _, directory := range report.Directories {
		if len(directory.Added) == 0 && len(directory.Removed) == 0 && len(directory.Modified) == 0 {
			continue
		}
		_, _ = fmt.Fprintf(&builder, "\n目录 %s：新增 %v 删除 %v 修改 %v", directory.Path, directory.Added, directory.Removed, directory.Modified)
	}
	if report.Git != nil {
		_, _ = fmt.Fprintf(&builder, "\ngit：changed=%t before=%v after=%v", report.Git.Changed, report.Git.BeforeStatus, report.Git.AfterStatus)
	}
	return builder.String()
}

// findProcess 按逻辑名取受托管进程的状态。
func findProcess(lease instclient.Lease, name string) (instclient.ProcessStatus, bool) {
	for _, process := range lease.Processes {
		if process.Name == name {
			return process, true
		}
	}
	return instclient.ProcessStatus{}, false
}

// containsString 判断切片中是否存在目标值。
func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// samePath 以平台语义比较两个路径是否指向同一处。
func samePath(left string, right string) bool {
	leftClean := filepath.Clean(left)
	rightClean := filepath.Clean(right)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(leftClean, rightClean)
	}
	return leftClean == rightClean
}

// readServiceProfile 读取隔离数据目录下的服务画像。
func readServiceProfile(dataDir string) (serviceProfile, error) {
	path := filepath.Join(dataDir, "service-profile.json")
	payload, err := os.ReadFile(path)
	if err != nil {
		return serviceProfile{}, fmt.Errorf("读取服务画像失败：%w", err)
	}
	var profile serviceProfile
	if err := json.Unmarshal(payload, &profile); err != nil {
		return serviceProfile{}, fmt.Errorf("解析服务画像失败：%w", err)
	}
	return profile, nil
}
