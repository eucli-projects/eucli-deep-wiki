package instclient

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sampleLease 是一份完整的租约 JSON，字段名与 eucli-inst 输出保持一致。
const sampleLease = `{
  "leaseId": "lease-test-01",
  "name": null,
  "app": "eucli-deep-wiki",
  "state": "running",
  "instance": "eucli-deep-wiki-abcd",
  "repoRoot": "work/repo",
  "ports": {"api": 43111},
  "dirs": {
    "root": "leases/lease-test-01",
    "data": "leases/lease-test-01/data",
    "temp": "leases/lease-test-01/temp",
    "logs": "leases/lease-test-01/logs",
    "userData": "leases/lease-test-01/user_data",
    "evidence": "evidence/eucli-deep-wiki/lease-test-01"
  },
  "processes": [
    {"name": "api", "pid": 4242, "running": true, "exitCode": null, "logFile": "leases/lease-test-01/logs/api.log", "ready": true}
  ]
}`

// stubClient 返回一个执行器已被替换的客户端。
func stubClient(t *testing.T, responder func(args []string) (string, string, error)) (*Client, *[]string) {
	t.Helper()
	client, err := New("eucli-inst-stub")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	var captured []string
	client.run = func(_ context.Context, binary string, args []string, env []string) (string, string, error) {
		if binary != "eucli-inst-stub" {
			t.Fatalf("binary = %q，期望 eucli-inst-stub", binary)
		}
		if env != nil {
			t.Fatalf("env = %v，期望继承当前环境", env)
		}
		captured = append([]string{}, args...)
		return responder(args)
	}
	return client, &captured
}

func TestUpBuildsArgumentsAndParsesLease(t *testing.T) {
	client, captured := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":true,"data":` + sampleLease + `}`, "", nil
	})

	lease, err := client.Up(context.Background(), UpOptions{
		RepoRoot:   "work/repo",
		Manifest:   "launch/eucli-inst.toml",
		Profile:    "ci",
		Name:       "verify",
		TTLSeconds: 900,
		Vars:       map[string]string{"server_exe": "work/bin/server.exe", "git_ca": "work/tmp/ca.pem"},
	})
	if err != nil {
		t.Fatalf("Up() error = %v", err)
	}

	wantArgs := []string{
		"up", "--json",
		"--repo", "work/repo",
		"--manifest", "launch/eucli-inst.toml",
		"--profile", "ci",
		"--name", "verify",
		"--ttl", "900",
		"--var", "git_ca=work/tmp/ca.pem",
		"--var", "server_exe=work/bin/server.exe",
	}
	if got := strings.Join(*captured, "\x00"); got != strings.Join(wantArgs, "\x00") {
		t.Fatalf("参数 = %v，期望 %v", *captured, wantArgs)
	}
	if lease.LeaseID != "lease-test-01" {
		t.Fatalf("LeaseID = %q", lease.LeaseID)
	}
	if lease.Ports["api"] != 43111 {
		t.Fatalf("api 端口 = %d", lease.Ports["api"])
	}
	if len(lease.Processes) != 1 || !lease.Processes[0].Ready || lease.Processes[0].Name != "api" {
		t.Fatalf("进程状态不正确：%+v", lease.Processes)
	}
}

func TestDownBuildsArgumentsAndParsesProtectReport(t *testing.T) {
	client, captured := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":true,"data":{"lease":` + sampleLease + `,"protectReport":{"clean":true,"directories":[],"git":{"cleanBefore":true,"cleanAfter":true,"beforeStatus":[],"afterStatus":[],"changed":false}}}}`, "", nil
	})

	result, err := client.Down(context.Background(), "lease-test-01", true)
	if err != nil {
		t.Fatalf("Down() error = %v", err)
	}
	wantArgs := []string{"down", "--json", "--purge-evidence", "lease-test-01"}
	if got := strings.Join(*captured, "\x00"); got != strings.Join(wantArgs, "\x00") {
		t.Fatalf("参数 = %v，期望 %v", *captured, wantArgs)
	}
	if result.ProtectReport == nil || !result.ProtectReport.Clean {
		t.Fatalf("protectReport = %+v，期望 clean", result.ProtectReport)
	}
	if result.ProtectReport.Git == nil || result.ProtectReport.Git.Changed {
		t.Fatalf("git 比对 = %+v，期望未变化", result.ProtectReport.Git)
	}
	if result.Lease.State != "running" {
		t.Fatalf("lease.State = %q", result.Lease.State)
	}
}

func TestDownWithoutPurgeKeepsEvidence(t *testing.T) {
	client, captured := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":true,"data":{"lease":` + sampleLease + `,"protectReport":null}}`, "", nil
	})

	if _, err := client.Down(context.Background(), "verify", false); err != nil {
		t.Fatalf("Down() error = %v", err)
	}
	wantArgs := []string{"down", "--json", "verify"}
	if got := strings.Join(*captured, "\x00"); got != strings.Join(wantArgs, "\x00") {
		t.Fatalf("参数 = %v，期望 %v", *captured, wantArgs)
	}
}

func TestRunBuildsManagedCommandAfterDoubleDash(t *testing.T) {
	client, captured := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":true,"data":{"leaseId":"lease-1","instance":"inst","evidence":"evidence/run","ports":{"api":43111},"commandExit":0,"protectClean":true}}`, "", nil
	})

	summary, err := client.Run(context.Background(), RunOptions{
		RepoRoot:      "work/repo",
		Manifest:      "launch/eucli-inst.toml",
		TTLSeconds:    60,
		PurgeEvidence: true,
		Vars:          map[string]string{"server_exe": "work/bin/server.exe"},
		Command:       []string{"verify-inst-server", "-root", "work/repo"},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	wantArgs := []string{
		"run", "--json", "--purge-evidence",
		"--repo", "work/repo",
		"--manifest", "launch/eucli-inst.toml",
		"--ttl", "60",
		"--var", "server_exe=work/bin/server.exe",
		"--", "verify-inst-server", "-root", "work/repo",
	}
	if got := strings.Join(*captured, "\x00"); got != strings.Join(wantArgs, "\x00") {
		t.Fatalf("参数 = %v，期望 %v", *captured, wantArgs)
	}
	if !summary.ProtectClean || summary.CommandExit != 0 {
		t.Fatalf("run 汇总不正确：%+v", summary)
	}
}

func TestListParsesLeaseArray(t *testing.T) {
	client, _ := stubClient(t, func(args []string) (string, string, error) {
		if strings.Join(args, " ") != "ls --json" {
			t.Fatalf("参数 = %v", args)
		}
		return `{"ok":true,"data":[` + sampleLease + `]}`, "", nil
	})

	leases, err := client.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(leases) != 1 || leases[0].LeaseID != "lease-test-01" {
		t.Fatalf("leases = %+v", leases)
	}
}

func TestListParsesEmptyArray(t *testing.T) {
	client, _ := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":true,"data":[]}`, "", nil
	})

	leases, err := client.List(context.Background())
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(leases) != 0 {
		t.Fatalf("leases = %+v，期望空列表", leases)
	}
}

func TestValidateBuildsArguments(t *testing.T) {
	client, captured := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":true,"data":{"manifestPath":"work/repo/launch/eucli-inst.toml","app":"eucli-deep-wiki","profile":null,"ports":["api"],"processes":1,"renderTargets":1}}`, "", nil
	})

	summary, err := client.Validate(context.Background(), "work/repo", "launch/eucli-inst.toml")
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	wantArgs := []string{"validate", "--json", "--repo", "work/repo", "--manifest", "launch/eucli-inst.toml"}
	if got := strings.Join(*captured, "\x00"); got != strings.Join(wantArgs, "\x00") {
		t.Fatalf("参数 = %v，期望 %v", *captured, wantArgs)
	}
	if summary.App != "eucli-deep-wiki" || len(summary.Ports) != 1 || summary.Ports[0] != "api" {
		t.Fatalf("校验摘要不正确：%+v", summary)
	}
}

func TestInvokeReportsFailureEnvelope(t *testing.T) {
	client, _ := stubClient(t, func(args []string) (string, string, error) {
		return `{"ok":false,"error":{"code":"DAEMON_UNAVAILABLE","message":"daemon is not running","hint":"start it"}}`, "", nil
	})

	_, err := client.List(context.Background())
	if err == nil {
		t.Fatal("List() error = nil，期望失败信封错误")
	}
	var responseErr *ResponseError
	if !errors.As(err, &responseErr) {
		t.Fatalf("错误类型 = %T，期望 *ResponseError", err)
	}
	if responseErr.Code != "DAEMON_UNAVAILABLE" || !strings.Contains(responseErr.Error(), "start it") {
		t.Fatalf("错误 = %v", responseErr)
	}
}

func TestInvokeReportsExitCodeAndOutputs(t *testing.T) {
	client, _ := stubClient(t, func(args []string) (string, string, error) {
		return "", "manifest invalid", &exec.ExitError{}
	})

	_, err := client.List(context.Background())
	if err == nil {
		t.Fatal("List() error = nil，期望命令错误")
	}
	var commandErr *CommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("错误类型 = %T，期望 *CommandError", err)
	}
	if !strings.Contains(commandErr.Error(), "manifest invalid") {
		t.Fatalf("错误 = %v，期望带上标准错误", commandErr)
	}
}

func TestInvokeRejectsMalformedJSON(t *testing.T) {
	client, _ := stubClient(t, func(args []string) (string, string, error) {
		return "not json", "", nil
	})

	_, err := client.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("错误 = %v，期望 JSON 解析失败", err)
	}
}

func TestBuildSpecsCoverBothModules(t *testing.T) {
	specs := buildSpecs(filepath.Join("repo"), filepath.Join("out"))
	if len(specs) != 2 {
		t.Fatalf("编译目标数 = %d，期望 2", len(specs))
	}
	if specs[0].moduleDir != filepath.Join("repo", "server") {
		t.Fatalf("服务端模块 = %q", specs[0].moduleDir)
	}
	if specs[0].pkg != "./cmd/eucli-deep-wiki-server" {
		t.Fatalf("服务端包 = %q", specs[0].pkg)
	}
	if specs[1].moduleDir != filepath.Join("repo", "cli") {
		t.Fatalf("命令行模块 = %q", specs[1].moduleDir)
	}
	if specs[1].pkg != "./cmd/eucli-dw" {
		t.Fatalf("命令行包 = %q", specs[1].pkg)
	}
	for _, spec := range specs {
		if !strings.Contains(spec.output, "out") {
			t.Fatalf("产物路径 = %q，期望落在 out 下", spec.output)
		}
	}
}

func TestGoworkOffEnvReplacesEveryExistingEntry(t *testing.T) {
	env := goworkOffEnv([]string{"PATH=/bin", "GOWORK=/somewhere/go.work", "gowork=/other", "LANG=C"})
	count := 0
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "GOWORK") {
			count++
			if entry != "GOWORK=off" {
				t.Fatalf("GOWORK 项 = %q，期望 GOWORK=off", entry)
			}
		}
	}
	if count != 1 {
		t.Fatalf("GOWORK 项数 = %d，期望 1：%v", count, env)
	}
	if !contains(env, "PATH=/bin") || !contains(env, "LANG=C") {
		t.Fatalf("继承环境丢失：%v", env)
	}
}

func TestCompareGitStatus(t *testing.T) {
	if err := CompareGitStatus(nil, nil); err != nil {
		t.Fatalf("CompareGitStatus() error = %v", err)
	}
	before := []string{" M README.md"}
	if err := CompareGitStatus(before, before); err != nil {
		t.Fatalf("CompareGitStatus() error = %v", err)
	}

	err := CompareGitStatus(before, []string{" M README.md", "?? new.txt"})
	if err == nil {
		t.Fatal("CompareGitStatus() error = nil，期望差异错误")
	}
	for _, fragment := range []string{"?? new.txt", "验证前", "验证后"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("错误 %q 缺少片段 %q", err, fragment)
		}
	}
}

func TestWorkspaceLifecycle(t *testing.T) {
	workspace, err := NewWorkspace("instclient-test-")
	if err != nil {
		t.Fatalf("NewWorkspace() error = %v", err)
	}
	dir := workspace.Dir()
	if !strings.Contains(dir, "instclient-test-") {
		t.Fatalf("目录 = %q，期望带前缀", dir)
	}
	nested := workspace.Path("bin", "server.exe")
	if filepath.Dir(nested) != filepath.Join(dir, "bin") {
		t.Fatalf("Path() = %q", nested)
	}
	if err := os.MkdirAll(filepath.Dir(nested), 0o755); err != nil {
		t.Fatalf("创建临时子目录失败：%v", err)
	}
	if err := os.WriteFile(nested, []byte("x"), 0o600); err != nil {
		t.Fatalf("写入临时文件失败：%v", err)
	}
	if err := workspace.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("临时目录仍然存在：%v", err)
	}
	if err := workspace.Close(); err != nil {
		t.Fatalf("重复 Close() error = %v", err)
	}
}

func TestNewRejectsBlankBinary(t *testing.T) {
	if _, err := New("   "); err == nil {
		t.Fatal("New() error = nil，期望拒绝空路径")
	}
}

func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
