package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"devtools/common/localinst"
	"devtools/common/testdataspec"
)

const (
	readyCheckTimeout   = 10 * time.Second
	shutdownGracePeriod = 10 * time.Second
	randomKeyBytes      = 32
)

type serviceProfile struct {
	Port int    `json:"port"`
	Key  string `json:"key"`
}

type previewWorkspace struct {
	Root        string
	Instance    string
	Data        string
	ConfigPath  string
	Home        string
	Logs        string
	LogPath     string
	autoCreated bool
	keepData    bool
}

func (w previewWorkspace) shouldDeleteOnExit() bool {
	return w.autoCreated && !w.keepData
}

// runPreview 编排 dev-preview 完整生命周期：准备隔离环境 -> 构建/复用二进制 -> 灌数 -> 启动 -> 健康与鉴权就绪检查 -> 输出状态 -> 等停机 -> 彻底清理。
func runPreview(ctx context.Context, opts Options, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	repoRoot, err := findRepoRoot(opts.Root)
	if err != nil {
		return err
	}
	branch := detectGitBranch(repoRoot)

	workspace, err := prepareWorkspace(opts.DataDir, opts.KeepData)
	if err != nil {
		return err
	}
	defer cleanupWorkspace(workspace, stderr)

	serverExe, cleanupBuild, err := resolveServerBinary(ctx, repoRoot, opts, stderr)
	if err != nil {
		return err
	}
	defer cleanupBuild()

	port, err := resolvePort(opts.Port)
	if err != nil {
		return err
	}
	instance, err := resolveInstance(opts.Instance)
	if err != nil {
		return err
	}

	apiKey, err := seedAndConfigureWorkspace(ctx, repoRoot, workspace, port, opts.Preset, stderr)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(stderr, "[dev-preview] launching eucli-deep-wiki-server (instance=%s, port=%d, preset=%s)\n", instance, port, opts.Preset)
	proc, err := startServer(ctx, serverStartConfig{
		ServerExe:  serverExe,
		ConfigPath: workspace.ConfigPath,
		DataDir:    workspace.Data,
		Instance:   instance,
		RootDir:    workspace.Root,
		HomeDir:    workspace.Home,
		LogPath:    workspace.LogPath,
		Port:       port,
	})
	if err != nil {
		return err
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
		defer cancel()
		if stopErr := proc.Stop(stopCtx); stopErr != nil {
			_, _ = fmt.Fprintf(stderr, "[dev-preview] stop eucli-deep-wiki-server warning: %v\n", stopErr)
		}
	}()

	if err := verifyServiceReady(ctx, proc.Endpoint(), apiKey); err != nil {
		return fmt.Errorf("健康与鉴权就绪门禁未通过：%w\n%s", err, proc.LogExcerpt())
	}

	status := ReadyStatus{
		App:      AppName,
		Branch:   branch,
		Instance: instance,
		PID:      proc.PID(),
		DataDir:  workspace.Data,
		URL:      proc.Endpoint(),
		Port:     proc.Port(),
		APIKey:   apiKey,
		Preset:   opts.Preset,
	}
	if opts.ReadyFile != "" {
		if err := WriteReadyFileAtomic(opts.ReadyFile, status); err != nil {
			return err
		}
	}
	payload, err := MarshalStatusCompact(status)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(stdout, string(payload)); err != nil {
		return fmt.Errorf("写入 stdout 就绪状态失败：%w", err)
	}

	return waitForShutdown(ctx, proc, opts.StopOnStdinEOF, stdin, stderr)
}

func findRepoRoot(start string) (string, error) {
	candidate := strings.TrimSpace(start)
	if candidate == "" {
		candidate = "."
	}
	root, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("解析仓库根目录失败：%w", err)
	}
	for _, relative := range []string{"fw-app.json", "go.work", filepath.Join("server", "go.mod")} {
		info, statErr := os.Stat(filepath.Join(root, relative))
		if statErr != nil || info.IsDir() {
			return "", fmt.Errorf("仓库根目录 %s 缺少 %s", root, filepath.ToSlash(relative))
		}
	}
	return root, nil
}

func prepareWorkspace(explicitRoot string, keepData bool) (previewWorkspace, error) {
	var (
		rootDir     string
		autoCreated bool
		err         error
	)
	if explicitRoot == "" {
		rootDir, err = os.MkdirTemp("", "eucli-deep-wiki-preview-*")
		if err != nil {
			return previewWorkspace{}, fmt.Errorf("创建临时预览目录失败：%w", err)
		}
		autoCreated = true
	} else {
		rootDir = explicitRoot
		if err := os.MkdirAll(rootDir, 0o755); err != nil {
			return previewWorkspace{}, fmt.Errorf("创建隔离根目录 %s 失败：%w", rootDir, err)
		}
	}

	instanceDir := filepath.Join(rootDir, "instance")
	ws := previewWorkspace{
		Root:        rootDir,
		Instance:    instanceDir,
		Data:        filepath.Join(instanceDir, testdataspec.DataDirName),
		ConfigPath:  filepath.Join(instanceDir, testdataspec.ConfigFileName),
		Home:        filepath.Join(rootDir, "home"),
		Logs:        filepath.Join(rootDir, "logs"),
		LogPath:     filepath.Join(rootDir, "logs", "server.log"),
		autoCreated: autoCreated,
		keepData:    keepData,
	}
	for _, dir := range []string{ws.Home, ws.Logs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			if autoCreated {
				_ = os.RemoveAll(rootDir)
			}
			return previewWorkspace{}, fmt.Errorf("创建隔离目录 %s 失败：%w", dir, err)
		}
	}
	return ws, nil
}

func cleanupWorkspace(ws previewWorkspace, stderr io.Writer) {
	if !ws.shouldDeleteOnExit() {
		return
	}
	if err := removeDirWithRetry(context.Background(), ws.Root); err != nil {
		_, _ = fmt.Fprintf(stderr, "[dev-preview] cleanup temp dir %s failed: %v\n", ws.Root, err)
	}
}

func resolveServerBinary(ctx context.Context, repoRoot string, opts Options, stderr io.Writer) (string, func(), error) {
	if opts.Exe != "" {
		_, _ = fmt.Fprintf(stderr, "[dev-preview] using prebuilt eucli-deep-wiki-server: %s\n", opts.Exe)
		return opts.Exe, func() {}, nil
	}
	_, _ = fmt.Fprintf(stderr, "[dev-preview] building eucli-deep-wiki-server from %s...\n", repoRoot)
	return buildTempServer(ctx, repoRoot, "eucli-deep-wiki-preview-bin")
}

func buildTempServer(ctx context.Context, repoRoot string, prefix string) (string, func(), error) {
	tempDir, err := os.MkdirTemp("", prefix+"-*")
	if err != nil {
		return "", nil, fmt.Errorf("创建临时构建目录失败：%w", err)
	}
	serverExe := filepath.Join(tempDir, localinst.ExecutableName("eucli-deep-wiki-server"))
	cmd := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", serverExe, "./cmd/eucli-deep-wiki-server")
	cmd.Dir = filepath.Join(repoRoot, "server")
	cmd.Env = overrideEnv(os.Environ(), map[string]string{
		"GOWORK":      "off",
		"CGO_ENABLED": "0",
	})
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		_ = os.RemoveAll(tempDir)
		return "", nil, fmt.Errorf("在 GOWORK=off 下编译 eucli-deep-wiki-server 失败：%w\n%s", err, strings.TrimSpace(output.String()))
	}
	return serverExe, func() { _ = os.RemoveAll(tempDir) }, nil
}

func overrideEnv(base []string, overrides map[string]string) []string {
	result := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		replaced := false
		for key := range overrides {
			if strings.EqualFold(name, key) {
				replaced = true
				break
			}
		}
		if replaced {
			continue
		}
		result = append(result, entry)
	}
	for key, value := range overrides {
		result = append(result, key+"="+value)
	}
	return result
}

func resolvePort(requested int) (int, error) {
	if requested != 0 {
		return requested, nil
	}
	port, err := localinst.ReservePort()
	if err != nil {
		return 0, err
	}
	return int(port), nil
}

func resolveInstance(explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("生成实例标识失败：%w", err)
	}
	return "preview-" + hex.EncodeToString(buf), nil
}

func seedAndConfigureWorkspace(
	ctx context.Context,
	repoRoot string,
	ws previewWorkspace,
	port int,
	preset string,
	stderr io.Writer,
) (string, error) {
	if preset == PresetNone {
		return configureEmptyWorkspace(ws, port)
	}

	_, _ = fmt.Fprintf(stderr, "[dev-preview] seeding preset %q into %s...\n", preset, ws.Instance)
	if err := runTestdataGenerator(ctx, repoRoot, ws.Instance, preset); err != nil {
		return "", err
	}
	profile, err := readServiceProfile(ws.Data)
	if err != nil {
		return "", fmt.Errorf("读取生成结果中的服务画像失败：%w", err)
	}
	apiKey := strings.TrimSpace(profile.Key)
	if apiKey == "" {
		return "", errors.New("测试数据生成器未生成有效的接口口令")
	}
	if err := writeServiceProfile(ws.Data, port, apiKey); err != nil {
		return "", err
	}
	if err := writeClientConfig(filepath.Join(ws.Instance, testdataspec.ClientConfigFileName), port, apiKey); err != nil {
		return "", err
	}
	return apiKey, nil
}

func configureEmptyWorkspace(ws previewWorkspace, port int) (string, error) {
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("监听端口 %d 无效", port)
	}
	apiKey, err := generateRandomAPIKey()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(ws.Data, testdataspec.RepositoryDirName), 0o755); err != nil {
		return "", fmt.Errorf("创建隔离数据目录失败：%w", err)
	}
	if err := localinst.WriteDefaultConfig(ws.ConfigPath, uint16(port)); err != nil {
		return "", err
	}
	indexPath := filepath.Join(ws.Data, testdataspec.RepositoryIndexFileName)
	if err := writeJSONFile(indexPath, map[string]any{"repositories": []struct{}{}}, 0o644); err != nil {
		return "", err
	}
	if err := writeServiceProfile(ws.Data, port, apiKey); err != nil {
		return "", err
	}
	if err := writeClientConfig(filepath.Join(ws.Instance, testdataspec.ClientConfigFileName), port, apiKey); err != nil {
		return "", err
	}
	return apiKey, nil
}

func runTestdataGenerator(ctx context.Context, repoRoot string, outDir string, preset string) error {
	args := []string{
		"run", "./eucli-testdata", "generate",
		"-out", outDir,
		"-preset", preset,
		"-seed", strconv.FormatInt(testdataspec.DefaultSeed, 10),
		"-json",
	}
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = filepath.Join(repoRoot, ".dev-tools")
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("灌入测试数据预设 %q 失败：%w\n%s", preset, err, strings.TrimSpace(output.String()))
	}
	return nil
}

func readServiceProfile(dataDir string) (serviceProfile, error) {
	path := filepath.Join(dataDir, testdataspec.ProfileFileName)
	payload, err := os.ReadFile(path)
	if err != nil {
		return serviceProfile{}, fmt.Errorf("读取服务画像 %s 失败：%w", path, err)
	}
	var profile serviceProfile
	if err := json.Unmarshal(payload, &profile); err != nil {
		return serviceProfile{}, fmt.Errorf("解析服务画像 %s 失败：%w", path, err)
	}
	return profile, nil
}

func writeServiceProfile(dataDir string, port int, key string) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("创建数据目录 %s 失败：%w", dataDir, err)
	}
	return writeJSONFile(filepath.Join(dataDir, testdataspec.ProfileFileName), serviceProfile{
		Port: port,
		Key:  key,
	}, 0o600)
}

func writeClientConfig(path string, port int, apiKey string) error {
	doc := map[string]string{
		"server": fmt.Sprintf("http://127.0.0.1:%d", port),
		"apiKey": apiKey,
	}
	return writeJSONFile(path, doc, 0o600)
}

func writeJSONFile(path string, value any, perm os.FileMode) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 %s 失败：%w", path, err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(path, payload, perm); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}

func generateRandomAPIKey() (string, error) {
	buf := make([]byte, randomKeyBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("生成随机接口口令失败：%w", err)
	}
	return hex.EncodeToString(buf), nil
}

func verifyServiceReady(ctx context.Context, endpoint string, apiKey string) error {
	baseURL := strings.TrimRight(endpoint, "/")
	if err := checkHTTPHealth(ctx, baseURL+"/healthz"); err != nil {
		return err
	}
	return checkHTTPAuthStatus(ctx, baseURL+"/status", apiKey)
}

func checkHTTPHealth(ctx context.Context, targetURL string) error {
	checkCtx, cancel := context.WithTimeout(ctx, readyCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(checkCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return fmt.Errorf("构造健康探活请求失败：%w", err)
	}
	client := &http.Client{Timeout: readyCheckTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s 失败：%w", targetURL, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s 返回 HTTP %d：%s", targetURL, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Status != "ok" {
		return fmt.Errorf("GET %s 响应异常：%s", targetURL, strings.TrimSpace(string(body)))
	}
	return nil
}

func checkHTTPAuthStatus(ctx context.Context, targetURL string, apiKey string) error {
	checkCtx, cancel := context.WithTimeout(ctx, readyCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(checkCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return fmt.Errorf("构造鉴权探活请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: readyCheckTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求 %s 失败：%w", targetURL, err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s 返回 HTTP %d：%s", targetURL, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func waitForShutdown(
	ctx context.Context,
	proc *serverProcess,
	stopOnStdinEOF bool,
	stdin io.Reader,
	stderr io.Writer,
) error {
	var stdinStop <-chan struct{}
	if stopOnStdinEOF && stdin != nil {
		stdinStop = watchStdinStop(stdin)
	}

	select {
	case <-ctx.Done():
		_, _ = fmt.Fprintln(stderr, "[dev-preview] received shutdown signal, stopping eucli-deep-wiki-server...")
		return stopProcessCleanly(proc)
	case <-stdinStop:
		_, _ = fmt.Fprintln(stderr, "[dev-preview] received stdin stop/EOF, stopping eucli-deep-wiki-server...")
		return stopProcessCleanly(proc)
	case <-proc.Done():
		if waitErr := proc.WaitErr(); waitErr != nil {
			return fmt.Errorf("eucli-deep-wiki-server 意外退出：%w\n%s", waitErr, proc.LogExcerpt())
		}
		return errors.New("eucli-deep-wiki-server 在收到停机指令前提前退出")
	}
}

func stopProcessCleanly(proc *serverProcess) error {
	stopCtx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
	defer cancel()
	return proc.Stop(stopCtx)
}

func watchStdinStop(stdin io.Reader) <-chan struct{} {
	ch := make(chan struct{})
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(stdin)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == "stop" {
				return
			}
		}
	}()
	return ch
}

func detectGitBranch(repoRoot string) string {
	if branch := runGitQuery(repoRoot, "branch", "--show-current"); branch != "" {
		return branch
	}
	if sha := runGitQuery(repoRoot, "rev-parse", "--short", "HEAD"); sha != "" {
		return sha
	}
	return "unknown"
}

func runGitQuery(repoRoot string, args ...string) string {
	fullArgs := append([]string{"-C", repoRoot, "--no-optional-locks"}, args...)
	cmd := exec.Command("git", fullArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		return ""
	}
	return strings.TrimSpace(stdout.String())
}
