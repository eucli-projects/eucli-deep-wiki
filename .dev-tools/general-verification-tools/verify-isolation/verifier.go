package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"devtools/common/gitserve"
	"devtools/common/localinst"
)

const (
	refRepoName   = "iso-ref"
	refRepoBranch = "main"
)

type serviceProfile struct {
	Port int    `json:"port"`
	Key  string `json:"key"`
}

type reposPayload struct {
	Repositories []struct {
		Name   string `json:"name"`
		OnDisk bool   `json:"onDisk"`
	} `json:"repositories"`
}

type verifier struct {
	root       string
	workspace  *localinst.Workspace
	serverExe  string
	clientExe  string
	gitServer  *gitserve.Server
	gitBefore  []string
	dataBefore localinst.DirSnapshot
	homeDirs   []string
	handles    []*localinst.Handle
}

func (v *verifier) Run(ctx context.Context) (err error) {
	if err := v.prepare(ctx); err != nil {
		return err
	}
	defer v.cleanup(ctx, &err)

	alpha, beta, err := v.checkDualConcurrentInstances(ctx)
	if err != nil {
		return err
	}
	if err := v.checkPortCollisionRejected(ctx, alpha.Address); err != nil {
		return err
	}
	if err := v.checkEnvAndFlagPrecedence(ctx); err != nil {
		return err
	}
	if err := v.stopAll(ctx); err != nil {
		return err
	}
	if err := v.checkZeroLeakage(ctx, alpha, beta); err != nil {
		return err
	}

	fmt.Println("[隔离自检] 全部通过：双实例并发、端口冲突拒绝、参数优先级、零越界与停机清零均满足")
	return nil
}

func (v *verifier) prepare(ctx context.Context) error {
	bins, err := localinst.BuildBinaries(ctx, v.root, v.workspace.Path("bin"))
	if err != nil {
		return err
	}
	v.serverExe = bins.Server
	v.clientExe = bins.Client

	gitSrv, err := startLocalGitFixture(ctx, v.workspace.Path("git"))
	if err != nil {
		return err
	}
	v.gitServer = gitSrv

	gitBefore, err := localinst.SnapshotGitStatus(ctx, v.root)
	if err != nil {
		return err
	}
	dataBefore, err := localinst.SnapshotDir(filepath.Join(v.root, "data"))
	if err != nil {
		return err
	}
	v.gitBefore = gitBefore
	v.dataBefore = dataBefore
	return nil
}

func (v *verifier) cleanup(ctx context.Context, retErr *error) {
	if stopErr := v.stopAll(ctx); stopErr != nil && *retErr == nil {
		*retErr = stopErr
	}
	if v.gitServer != nil {
		_ = v.gitServer.Close()
	}
}

func (v *verifier) trackHandle(handle *localinst.Handle) {
	v.handles = append(v.handles, handle)
	if handle.HomeDir != "" {
		v.homeDirs = append(v.homeDirs, handle.HomeDir)
	}
}

func (v *verifier) stopAll(ctx context.Context) error {
	var firstErr error
	for _, handle := range v.handles {
		if err := handle.Stop(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	v.handles = nil
	return firstErr
}

// checkDualConcurrentInstances 同时拉起两个同机隔离实例，验证端口、画像、数据与鉴权互不串扰。
func (v *verifier) checkDualConcurrentInstances(ctx context.Context) (*localinst.Handle, *localinst.Handle, error) {
	alpha, err := localinst.StartServer(ctx, localinst.StartOptions{
		ServerExe:    v.serverExe,
		InstanceDir:  v.workspace.Path("alpha"),
		DataDir:      v.workspace.Path("alpha", "custom-data"),
		InstanceName: "iso-alpha",
		HTTPAddress:  "127.0.0.1:0",
		GitCA:        v.gitServer.CAFilePath(),
		IsolateHome:  true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("启动实例 alpha 失败：%w", err)
	}
	v.trackHandle(alpha)

	beta, err := localinst.StartServer(ctx, localinst.StartOptions{
		ServerExe:    v.serverExe,
		InstanceDir:  v.workspace.Path("beta"),
		DataDir:      v.workspace.Path("beta", "custom-data"),
		InstanceName: "iso-beta",
		HTTPAddress:  "127.0.0.1:0",
		GitCA:        v.gitServer.CAFilePath(),
		IsolateHome:  true,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("并发启动实例 beta 失败：%w", err)
	}
	v.trackHandle(beta)

	if alpha.Port == beta.Port {
		return nil, nil, fmt.Errorf("双实例分配了相同端口 %d", alpha.Port)
	}

	profAlpha, err := verifyInstanceBoot(alpha, "iso-alpha")
	if err != nil {
		return nil, nil, err
	}
	profBeta, err := verifyInstanceBoot(beta, "iso-beta")
	if err != nil {
		return nil, nil, err
	}
	if profAlpha.Key == profBeta.Key {
		return nil, nil, errors.New("双实例生成了相同接口口令，期望相互独立")
	}

	// 验证数据与状态隔离：向 alpha 注册并同步仓库，beta 仍为空且拒绝 alpha 的口令。
	alphaCfg := v.workspace.Path("cli", "alpha.json")
	betaCfg := v.workspace.Path("cli", "beta.json")
	if err := writeCLIConfig(alphaCfg, alpha.BaseURL, profAlpha.Key); err != nil {
		return nil, nil, err
	}
	if err := writeCLIConfig(betaCfg, beta.BaseURL, profBeta.Key); err != nil {
		return nil, nil, err
	}

	if err := v.mustRunCLI(ctx, alphaCfg, "repo", "add", v.gitServer.URL(refRepoName), "--branch", refRepoBranch, "--history", "shallow"); err != nil {
		return nil, nil, err
	}
	if err := v.mustRunCLI(ctx, alphaCfg, "sync", "--json", refRepoName); err != nil {
		return nil, nil, err
	}

	alphaCount, err := v.queryRepoCount(ctx, alphaCfg)
	if err != nil {
		return nil, nil, err
	}
	betaCount, err := v.queryRepoCount(ctx, betaCfg)
	if err != nil {
		return nil, nil, err
	}
	if alphaCount != 1 || betaCount != 0 {
		return nil, nil, fmt.Errorf("双实例数据发生串扰：alpha 仓库数=%d（期望 1），beta 仓库数=%d（期望 0）", alphaCount, betaCount)
	}

	statusCode, err := httpGetStatus(ctx, beta.BaseURL+"/v1/repos", profAlpha.Key)
	if err != nil {
		return nil, nil, fmt.Errorf("跨实例口令隔离探测失败：%w", err)
	}
	if statusCode != http.StatusUnauthorized {
		return nil, nil, fmt.Errorf("alpha 的口令访问 beta 返回 %d，期望 401", statusCode)
	}

	fmt.Printf("[隔离自检] 双实例并发隔离通过：alpha=%d(repos=1) beta=%d(repos=0) 鉴权与数据零串扰\n", alpha.Port, beta.Port)
	return alpha, beta, nil
}

// checkPortCollisionRejected 断言向已被占用的监听地址重复启动时明确失败退出。
func (v *verifier) checkPortCollisionRejected(ctx context.Context, occupiedAddr string) error {
	dir := v.workspace.Path("collision")
	cfgPath := filepath.Join(dir, "config.json")
	if err := localinst.WriteDefaultConfig(cfgPath, 19997); err != nil {
		return err
	}
	dataDir := filepath.Join(dir, "data")
	command := exec.CommandContext(ctx, v.serverExe,
		"-config", cfgPath,
		"-data-dir", dataDir,
		"-instance", "iso-collide",
		"-http-address", occupiedAddr,
	)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err == nil {
		return fmt.Errorf("端口 %s 已被占用，冲突实例却正常退出", occupiedAddr)
	}
	if strings.Contains(string(output), "is ready") {
		return fmt.Errorf("端口冲突实例误报了就绪行：\n%s", output)
	}
	fmt.Printf("[隔离自检] 端口冲突显式拒绝通过：occupied=%s\n", occupiedAddr)
	return nil
}

// checkEnvAndFlagPrecedence 验证环境变量隔离参数生效，且命令行参数严格优先于环境变量。
func (v *verifier) checkEnvAndFlagPrecedence(ctx context.Context) error {
	envDataDir := v.workspace.Path("gamma", "env-data")
	gamma, err := localinst.StartServer(ctx, localinst.StartOptions{
		ServerExe:           v.serverExe,
		InstanceDir:         v.workspace.Path("gamma"),
		OmitHTTPAddressFlag: true,
		IsolateHome:         true,
		ExtraEnv: map[string]string{
			"EUCLI_DW_DATA_DIR":     envDataDir,
			"EUCLI_DW_INSTANCE":     "iso-env",
			"EUCLI_DW_HTTP_ADDRESS": "127.0.0.1:0",
		},
	})
	if err != nil {
		return fmt.Errorf("环境变量覆盖实例启动失败：%w", err)
	}
	v.trackHandle(gamma)

	if err := verifyProfileExistsAndLogged(envDataDir, gamma, "iso-env"); err != nil {
		return fmt.Errorf("环境变量隔离未生效：%w", err)
	}
	defaultSibling := filepath.Join(gamma.InstanceDir, "data")
	if _, statErr := os.Stat(filepath.Join(defaultSibling, "service-profile.json")); !os.IsNotExist(statErr) {
		return fmt.Errorf("EUCLI_DW_DATA_DIR 生效时不应写入默认数据目录 %s", defaultSibling)
	}

	ignoredEnvDir := v.workspace.Path("delta", "ignored-env-data")
	flagDataDir := v.workspace.Path("delta", "flag-data")
	delta, err := localinst.StartServer(ctx, localinst.StartOptions{
		ServerExe:    v.serverExe,
		InstanceDir:  v.workspace.Path("delta"),
		DataDir:      flagDataDir,
		InstanceName: "iso-flag",
		HTTPAddress:  "127.0.0.1:0",
		IsolateHome:  true,
		ExtraEnv: map[string]string{
			"EUCLI_DW_DATA_DIR": ignoredEnvDir,
			"EUCLI_DW_INSTANCE": "ignored-env-name",
		},
	})
	if err != nil {
		return fmt.Errorf("优先级验证实例启动失败：%w", err)
	}
	v.trackHandle(delta)

	if err := verifyProfileExistsAndLogged(flagDataDir, delta, "iso-flag"); err != nil {
		return fmt.Errorf("命令行覆盖优先级未生效：%w", err)
	}
	if _, statErr := os.Stat(filepath.Join(ignoredEnvDir, "service-profile.json")); !os.IsNotExist(statErr) {
		return fmt.Errorf("命令行 -data-dir 覆盖时不应写入环境变量目录 %s", ignoredEnvDir)
	}

	fmt.Printf("[隔离自检] 参数覆盖与优先级通过：env(port=%d) 与 flag>env(port=%d)\n", gamma.Port, delta.Port)
	return nil
}

func (v *verifier) checkZeroLeakage(ctx context.Context, alpha *localinst.Handle, beta *localinst.Handle) error {
	for _, homeDir := range v.homeDirs {
		if err := localinst.EnsureDirEmpty(homeDir); err != nil {
			return err
		}
	}
	for _, dir := range []string{
		filepath.Join(alpha.InstanceDir, "data"),
		filepath.Join(beta.InstanceDir, "data"),
	} {
		if _, err := os.Stat(filepath.Join(dir, "service-profile.json")); !os.IsNotExist(err) {
			return fmt.Errorf("传入 -data-dir 后不应在默认配置旁目录 %s 落盘", dir)
		}
	}
	dataAfter, err := localinst.SnapshotDir(filepath.Join(v.root, "data"))
	if err != nil {
		return err
	}
	if err := localinst.CompareDir(v.dataBefore, dataAfter); err != nil {
		return err
	}
	gitAfter, err := localinst.SnapshotGitStatus(ctx, v.root)
	if err != nil {
		return err
	}
	if err := localinst.CompareGitStatus(v.gitBefore, gitAfter); err != nil {
		return err
	}
	fmt.Printf("[隔离自检] 零越界与零污染通过：%d 个哨兵主目录全空、默认数据目录与源码树零改动\n", len(v.homeDirs))
	return nil
}

func verifyInstanceBoot(handle *localinst.Handle, wantInstance string) (serviceProfile, error) {
	profile, err := readServiceProfile(handle.DataDir)
	if err != nil {
		return serviceProfile{}, err
	}
	if len(profile.Key) < 16 {
		return serviceProfile{}, fmt.Errorf("实例 %s 画像口令长度不足", wantInstance)
	}
	logText, err := handle.LogText()
	if err != nil {
		return serviceProfile{}, err
	}
	if !strings.Contains(logText, "launch instance: "+wantInstance) {
		return serviceProfile{}, fmt.Errorf("实例 %s 日志缺少实例标识：\n%s", wantInstance, logText)
	}
	if strings.Contains(logText, profile.Key) {
		return serviceProfile{}, fmt.Errorf("实例 %s 日志泄露了接口口令", wantInstance)
	}
	return profile, nil
}

func verifyProfileExistsAndLogged(dataDir string, handle *localinst.Handle, wantInstance string) error {
	if _, err := readServiceProfile(dataDir); err != nil {
		return err
	}
	logText, err := handle.LogText()
	if err != nil {
		return err
	}
	if !strings.Contains(logText, "launch instance: "+wantInstance) {
		return fmt.Errorf("日志缺少 launch instance: %s\n%s", wantInstance, logText)
	}
	return nil
}

func readServiceProfile(dataDir string) (serviceProfile, error) {
	payload, err := os.ReadFile(filepath.Join(dataDir, "service-profile.json"))
	if err != nil {
		return serviceProfile{}, fmt.Errorf("读取 %s/service-profile.json 失败：%w", dataDir, err)
	}
	var prof serviceProfile
	if err := json.Unmarshal(payload, &prof); err != nil {
		return serviceProfile{}, fmt.Errorf("解析服务画像失败：%w", err)
	}
	return prof, nil
}

func writeCLIConfig(path string, server string, key string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(map[string]string{"server": server, "apiKey": key}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(payload, '\n'), 0o600)
}

func (v *verifier) mustRunCLI(ctx context.Context, configPath string, args ...string) error {
	full := append(append([]string{}, args...), "--config", configPath)
	cmd := exec.CommandContext(ctx, v.clientExe, full...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("eucli-dw %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (v *verifier) queryRepoCount(ctx context.Context, configPath string) (int, error) {
	cmd := exec.CommandContext(ctx, v.clientExe, "repos", "--json", "--config", configPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, fmt.Errorf("eucli-dw repos 失败：%w\n%s", err, stderr.String())
	}
	var payload reposPayload
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		return 0, fmt.Errorf("解析 repos JSON 失败：%w", err)
	}
	return len(payload.Repositories), nil
}

const httpProbeTimeout = 10 * time.Second

func httpGetStatus(ctx context.Context, url string, bearer string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	client := &http.Client{Timeout: httpProbeTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}

func startLocalGitFixture(ctx context.Context, dir string) (*gitserve.Server, error) {
	sourceDir := filepath.Join(dir, "source")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(sourceDir, "README.md"), []byte("# isolation fixture\n"), 0o644); err != nil {
		return nil, err
	}
	if err := runGit(ctx, "", "init", "-q", "-b", refRepoBranch, sourceDir); err != nil {
		return nil, err
	}
	if err := runGit(ctx, sourceDir, "add", "-A"); err != nil {
		return nil, err
	}
	if err := runGit(ctx, sourceDir, "commit", "-q", "-m", "isolation fixture"); err != nil {
		return nil, err
	}

	bareParent := filepath.Join(dir, "repos")
	if err := os.MkdirAll(bareParent, 0o755); err != nil {
		return nil, err
	}
	bareDir := filepath.Join(bareParent, refRepoName+".git")
	if err := runGit(ctx, "", "clone", "-q", "--bare", sourceDir, bareDir); err != nil {
		return nil, err
	}
	if err := runGit(ctx, bareDir, "update-server-info"); err != nil {
		return nil, err
	}
	return gitserve.Start(dir, bareParent)
}

func runGit(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=verify-isolation",
		"GIT_AUTHOR_EMAIL=verify-isolation@example.invalid",
		"GIT_COMMITTER_NAME=verify-isolation",
		"GIT_COMMITTER_EMAIL=verify-isolation@example.invalid",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
