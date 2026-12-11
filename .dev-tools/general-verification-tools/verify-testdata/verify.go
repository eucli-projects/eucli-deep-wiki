package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"devtools/common/gitserve"
	"devtools/common/instclient"
	"devtools/common/testdataspec"
)

const (
	// manifestPath 是本工具使用的隔离实例接入清单。
	manifestPath = ".dev-tools/general-verification-tools/verify-testdata/eucli-inst.toml"
	// serverProcessName 是清单里受托管服务端进程的逻辑名。
	serverProcessName = "api"
	// leaseTTLSeconds 给租约一个明确上限：验证异常中断时也不会长期占住资源。
	leaseTTLSeconds = 900
	// portCloseDeadline 是停机后等待端口关闭的上限。
	portCloseDeadline = 5 * time.Second
	// servedRepositoryName 是被托管的生成仓库名，与主题目录同名。
	servedRepositoryName = testdataspec.TopicMultiLangRepo
)

// verifier 持有一次全生命周期验证的全部上下文。
type verifier struct {
	root      string
	inst      *instclient.Client
	workspace *instclient.Workspace

	generatorExe string
	serverExe    string
	clientExe    string

	gitBefore []string
	reference *gitserve.Server
	lease     instclient.Lease
	cliConfig string
	apiKey    string
	stopped   bool
}

// Run 按顺序推进全部验收阶段；任何一步失败都保留已获得的诊断信息。
func (v *verifier) Run(ctx context.Context) (err error) {
	if err := v.buildBinaries(ctx); err != nil {
		return err
	}
	if err := v.checkCatalog(ctx); err != nil {
		return err
	}
	if err := v.checkLifecycle(ctx); err != nil {
		return err
	}
	if err := v.checkCorruptSamples(ctx); err != nil {
		return err
	}
	if err := v.snapshotWorkspace(ctx); err != nil {
		return err
	}
	if err := v.prepareShowcase(ctx); err != nil {
		return err
	}
	if err := v.prepareReference(ctx); err != nil {
		return err
	}
	defer v.closeReference()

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

	if err := v.checkInstance(); err != nil {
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

	fmt.Println("[验证] 测试数据生成器全生命周期与隔离实例业务验收全部通过")
	return nil
}

// buildBinaries 在隔离临时目录内编译生成器、服务端与命令行。
func (v *verifier) buildBinaries(ctx context.Context) error {
	if err := v.buildGenerator(ctx); err != nil {
		return err
	}
	binaries, err := instclient.BuildBinaries(ctx, v.root, v.workspace.Path("bin"))
	if err != nil {
		return err
	}
	v.serverExe = binaries.Server
	v.clientExe = binaries.Client
	fmt.Printf("[验证] 编译完成：\n  生成器 %s\n  服务端 %s\n  命令行 %s\n", v.generatorExe, v.serverExe, v.clientExe)
	return nil
}

// buildGenerator 在 workspace/bin 下编译测试数据生成器。
func (v *verifier) buildGenerator(ctx context.Context) error {
	binDir := v.workspace.Path("bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("创建编译产物目录失败：%w", err)
	}
	output := filepath.Join(binDir, instclient.ExecutableName(testdataspec.ToolName))
	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", output, "./eucli-testdata")
	command.Dir = filepath.Join(v.root, ".dev-tools")
	buildOutput, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("编译生成器失败：%w\n%s", err, strings.TrimSpace(string(buildOutput)))
	}
	v.generatorExe = output
	return nil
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

// ensureWorkspaceDirectory 在临时工作目录里准备一个子目录。
func (v *verifier) ensureWorkspaceDirectory(elements ...string) (string, error) {
	path := v.workspace.Path(elements...)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", fmt.Errorf("创建临时目录 %s 失败：%w", path, err)
	}
	return path, nil
}

// runGit 执行一条真实 git 命令；身份与代理等运行期事实由调用方显式给出。
func runGit(ctx context.Context, dir string, environment map[string]string, args ...string) error {
	command := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		command.Dir = dir
	}
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	for key, value := range environment {
		env = append(env, key+"="+value)
	}
	command.Env = env
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

