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

	"devtools/common/instclient"
)

// serviceProfile 是服务画像里验证需要的两个事实。
type serviceProfile struct {
	Port int    `json:"port"`
	Key  string `json:"key"`
}

// commandResult 是一次外部命令的完整结果；非零退出不算执行失败。
type commandResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// checkServerStartup 核对冷启动事实：进程就绪、日志命中就绪行、画像合法。
func (v *verifier) checkServerStartup() error {
	process, ok := findProcess(v.lease, serverProcessName)
	if !ok {
		return fmt.Errorf("租约 %s 缺少受托管进程 %s", v.lease.LeaseID, serverProcessName)
	}
	if !process.Running || !process.Ready {
		return fmt.Errorf("受托管进程 %s 未就绪（running=%t ready=%t）", process.Name, process.Running, process.Ready)
	}

	logText, err := readProcessLog(process)
	if err != nil {
		return err
	}
	if !strings.Contains(logText, "is ready") {
		return fmt.Errorf("服务端日志未出现就绪行 is ready：\n%s", logText)
	}

	profile, err := v.checkProfile()
	if err != nil {
		return err
	}
	if strings.Contains(logText, profile.Key) {
		return errors.New("服务端日志泄露了接口口令")
	}
	v.profile = profile
	fmt.Printf("[验证] 冷启动就绪：日志命中 is ready，画像端口 %d 合法\n", profile.Port)
	return nil
}

// checkProfile 读取并校验隔离数据目录下的服务画像。
func (v *verifier) checkProfile() (serviceProfile, error) {
	profile, err := readServiceProfile(v.lease.Dirs.Data)
	if err != nil {
		return serviceProfile{}, err
	}
	port := int(v.lease.Ports["api"])
	if profile.Port != port {
		return serviceProfile{}, fmt.Errorf("服务画像端口 = %d，期望租约分配的 %d", profile.Port, port)
	}
	if len(profile.Key) < 16 {
		return serviceProfile{}, fmt.Errorf("服务画像口令长度 = %d，低于下限 16", len(profile.Key))
	}
	if strings.TrimSpace(profile.Key) != profile.Key {
		return serviceProfile{}, errors.New("服务画像口令带首尾空白")
	}
	return profile, nil
}

// checkNetworkSurface 核对公开探活面：健康检查匿名可用、受保护接口无钥匙被拒且不泄露口令。
func (v *verifier) checkNetworkSurface(ctx context.Context) error {
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", v.lease.Ports["api"])

	status, body, headers, err := httpGet(ctx, baseURL+"/healthz", "")
	if err != nil {
		return fmt.Errorf("请求健康检查失败：%w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("健康检查状态码 = %d，期望 200", status)
	}
	if strings.Contains(string(body), v.profile.Key) || headersContain(headers, v.profile.Key) {
		return errors.New("公开探活接口泄露了接口口令")
	}

	status, body, _, err = httpGet(ctx, baseURL+"/v1/repos", "")
	if err != nil {
		return fmt.Errorf("无钥匙请求受保护接口失败：%w", err)
	}
	if status != http.StatusUnauthorized {
		return fmt.Errorf("无钥匙请求 /v1/repos 状态码 = %d，期望 401", status)
	}
	if strings.Contains(string(body), v.profile.Key) {
		return errors.New("未授权响应泄露了接口口令")
	}
	fmt.Println("[验证] 公开探活接口不泄露口令，受保护接口无钥匙返回 401")
	return nil
}

// checkAuthGate 用真实命令行核对无钥匙与错钥匙两条拒绝路径。
func (v *verifier) checkAuthGate(ctx context.Context) error {
	serverURL := fmt.Sprintf("http://127.0.0.1:%d", v.lease.Ports["api"])
	configDir := v.workspace.Path("cli")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return fmt.Errorf("创建命令行配置目录失败：%w", err)
	}

	v.cliConfig = filepath.Join(configDir, "config.json")
	noKeyConfig := filepath.Join(configDir, "no-key.json")
	wrongKeyConfig := filepath.Join(configDir, "wrong-key.json")
	if err := writeCLIConfig(v.cliConfig, serverURL, v.profile.Key); err != nil {
		return err
	}
	if err := writeCLIConfig(noKeyConfig, serverURL, ""); err != nil {
		return err
	}
	if err := writeCLIConfig(wrongKeyConfig, serverURL, "verify-inst-wrong-key-0123456789"); err != nil {
		return err
	}

	noKeyResult, err := v.runCLI(ctx, noKeyConfig, "repos")
	if err != nil {
		return err
	}
	if noKeyResult.ExitCode == 0 {
		return fmt.Errorf("无钥匙请求应以非零退出：\n%s", noKeyResult.Stdout)
	}
	if err := expectContains(noKeyResult.Stderr, "尚未配置连接信息", "无钥匙请求"); err != nil {
		return err
	}
	if err := expectNoSecret(noKeyResult, v.profile.Key, "无钥匙请求"); err != nil {
		return err
	}

	wrongKeyResult, err := v.runCLI(ctx, wrongKeyConfig, "repos")
	if err != nil {
		return err
	}
	if wrongKeyResult.ExitCode != 4 {
		return fmt.Errorf("错钥匙请求退出码 = %d，期望 4\n标准错误：\n%s", wrongKeyResult.ExitCode, wrongKeyResult.Stderr)
	}
	for _, fragment := range []string{"401", "unauthorized"} {
		if err := expectContains(wrongKeyResult.Stderr, fragment, "错钥匙请求"); err != nil {
			return err
		}
	}
	if err := expectNoSecret(wrongKeyResult, v.profile.Key, "错钥匙请求"); err != nil {
		return err
	}
	fmt.Println("[验证] 命令行无钥匙与错钥匙均被拒绝，且未回显口令")
	return nil
}

// checkBusinessChain 用真实命令行走完注册、同步、浏览、检索、读取、重载与状态检查。
func (v *verifier) checkBusinessChain(ctx context.Context) error {
	if err := v.checkRepoAdd(ctx); err != nil {
		return err
	}
	if err := v.checkSync(ctx); err != nil {
		return err
	}
	if err := v.checkRepos(ctx); err != nil {
		return err
	}
	if err := v.checkTree(ctx); err != nil {
		return err
	}
	if err := v.checkSearch(ctx); err != nil {
		return err
	}
	if err := v.checkRead(ctx); err != nil {
		return err
	}
	if err := v.checkReload(ctx); err != nil {
		return err
	}
	return v.checkStatus(ctx)
}

// checkRepoAdd 通过命令行把本地参考仓库注册进服务端名单。
func (v *verifier) checkRepoAdd(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "repo", "add", v.reference.URL, "--branch", referenceBranch, "--history", "shallow")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "repo add"); err != nil {
		return err
	}
	for _, fragment := range []string{"已加入 " + referenceRepositoryName, "名单共 1 个仓库"} {
		if err := expectContains(result.Stdout, fragment, "repo add"); err != nil {
			return err
		}
	}
	fmt.Println("[验证] 注册参考仓库成功")
	return nil
}

// checkSync 触发一次真实同步，断言仓库被克隆且分支正确。
func (v *verifier) checkSync(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "sync", "--json", referenceRepositoryName)
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "sync"); err != nil {
		return err
	}
	payload, err := decodeJSON[syncPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 sync 输出失败：%w", err)
	}
	if payload.Action != "cloned" {
		return fmt.Errorf("同步动作 = %q，期望 cloned", payload.Action)
	}
	if payload.Error != "" {
		return fmt.Errorf("同步失败：%s", payload.Error)
	}
	if payload.Branch != referenceBranch {
		return fmt.Errorf("同步分支 = %q，期望 %s", payload.Branch, referenceBranch)
	}
	fmt.Printf("[验证] 参考仓库同步完成：%s %s\n", payload.Action, payload.Branch)
	return nil
}

// checkRepos 列出仓库，断言已落盘且历史档位生效。
func (v *verifier) checkRepos(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "repos", "--json")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "repos"); err != nil {
		return err
	}
	payload, err := decodeJSON[reposPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 repos 输出失败：%w", err)
	}
	repository, ok := payload.find(referenceRepositoryName)
	if !ok {
		return fmt.Errorf("repos 输出缺少 %s", referenceRepositoryName)
	}
	if !repository.OnDisk {
		return fmt.Errorf("仓库 %s 未落盘", referenceRepositoryName)
	}
	if !repository.Shallow {
		return fmt.Errorf("仓库 %s 不是浅克隆", referenceRepositoryName)
	}
	if repository.EffectiveHistory != "shallow" {
		return fmt.Errorf("仓库 %s 生效档位 = %q，期望 shallow", referenceRepositoryName, repository.EffectiveHistory)
	}
	fmt.Printf("[验证] 仓库清单可见：%s onDisk=%t history=%s\n",
		repository.Name, repository.OnDisk, repository.EffectiveHistory)
	return nil
}

// checkTree 浏览目录树，断言根层同时出现目录与文件。
func (v *verifier) checkTree(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "tree", "--json", referenceRepositoryName, "--depth", "2")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "tree"); err != nil {
		return err
	}
	payload, err := decodeJSON[treePayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 tree 输出失败：%w", err)
	}
	if !payload.hasEntry("docs", "dir") {
		return fmt.Errorf("目录树缺少 docs 目录：%+v", payload.Entries)
	}
	if !payload.hasEntry("README.md", "file") {
		return fmt.Errorf("目录树缺少 README.md 文件：%+v", payload.Entries)
	}
	fmt.Printf("[验证] 目录树展开 %d 项\n", len(payload.Entries))
	return nil
}

// checkSearch 检索内容，断言关键字在 README 中被命中。
func (v *verifier) checkSearch(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "search", "--json", referenceRepositoryName, referenceNeedle)
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "search"); err != nil {
		return err
	}
	payload, err := decodeJSON[searchPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 search 输出失败：%w", err)
	}
	if len(payload.Matches) == 0 {
		return fmt.Errorf("检索 %q 没有命中", referenceNeedle)
	}
	found := false
	for _, match := range payload.Matches {
		if match.Path == referenceReadmePath && strings.Contains(match.Text, referenceNeedle) {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("检索结果未命中 %s：%+v", referenceReadmePath, payload.Matches)
	}
	fmt.Printf("[验证] 内容检索命中 %d 处\n", len(payload.Matches))
	return nil
}

// checkRead 读取文件，断言返回正文与参考仓库内容一致。
func (v *verifier) checkRead(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "get", referenceRepositoryName, referenceReadmePath)
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "get"); err != nil {
		return err
	}
	for _, fragment := range []string{"# eucli-deep-wiki 验证参考仓库", referenceNeedle} {
		if err := expectContains(result.Stdout, fragment, "get"); err != nil {
			return err
		}
	}
	fmt.Println("[验证] 文件读取返回参考仓库正文")
	return nil
}

// checkReload 让服务立刻重载配置与索引，断言两项都生效。
func (v *verifier) checkReload(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "reload", "--json")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "reload"); err != nil {
		return err
	}
	payload, err := decodeJSON[reloadPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 reload 输出失败：%w", err)
	}
	if !payload.ConfigReloaded || !payload.IndexReloaded {
		return fmt.Errorf("重载结果不完整：config=%t index=%t", payload.ConfigReloaded, payload.IndexReloaded)
	}
	if payload.Repositories != 1 {
		return fmt.Errorf("重载后仓库数 = %d，期望 1", payload.Repositories)
	}
	if payload.Error != "" {
		return fmt.Errorf("重载失败：%s", payload.Error)
	}
	fmt.Println("[验证] 配置与索引重载均生效")
	return nil
}

// checkStatus 检查服务状态的运行期事实。
func (v *verifier) checkStatus(ctx context.Context) error {
	result, err := v.runCLI(ctx, v.cliConfig, "status", "--json")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "status"); err != nil {
		return err
	}
	payload, err := decodeJSON[statusPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 status 输出失败：%w", err)
	}
	if payload.RepositoryCount != 1 {
		return fmt.Errorf("状态里的仓库数 = %d，期望 1", payload.RepositoryCount)
	}
	if payload.SyncInterval != "6h" {
		return fmt.Errorf("同步周期 = %q，期望 6h", payload.SyncInterval)
	}
	if payload.ConfigLoadedAt == "" || payload.IndexLoadedAt == "" {
		return fmt.Errorf("状态缺少加载时间：config=%q index=%q", payload.ConfigLoadedAt, payload.IndexLoadedAt)
	}
	if payload.Running {
		return errors.New("状态显示同步仍在运行，期望空闲")
	}
	fmt.Println("[验证] 服务状态检查通过")
	return nil
}

// syncPayload 是 sync --json 的稳定结构。
type syncPayload struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	Branch string `json:"branch"`
	Error  string `json:"error"`
}

// reposPayload 是 repos --json 的稳定结构。
type reposPayload struct {
	Repositories []reposEntry `json:"repositories"`
}

type reposEntry struct {
	Name             string `json:"name"`
	OnDisk           bool   `json:"onDisk"`
	Shallow          bool   `json:"shallow"`
	EffectiveHistory string `json:"effectiveHistory"`
}

// find 按名字取一条仓库事实。
func (payload reposPayload) find(name string) (reposEntry, bool) {
	for _, entry := range payload.Repositories {
		if entry.Name == name {
			return entry, true
		}
	}
	return reposEntry{}, false
}

// treePayload 是 tree --json 单段输出的稳定结构。
type treePayload struct {
	Entries []treeEntry `json:"entries"`
}

type treeEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
}

// hasEntry 判断目录树里是否出现指定名字与类型的条目。
func (payload treePayload) hasEntry(name string, entryType string) bool {
	for _, entry := range payload.Entries {
		if entry.Name == name && entry.Type == entryType {
			return true
		}
	}
	return false
}

// searchPayload 是 search --json 的稳定结构。
type searchPayload struct {
	Matches []searchMatch `json:"matches"`
}

type searchMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// reloadPayload 是 reload --json 的稳定结构。
type reloadPayload struct {
	ConfigReloaded bool   `json:"configReloaded"`
	IndexReloaded  bool   `json:"indexReloaded"`
	Repositories   int    `json:"repositories"`
	Error          string `json:"error"`
}

// statusPayload 是 status --json 里验证需要的事实。
type statusPayload struct {
	Running         bool   `json:"running"`
	RepositoryCount int    `json:"repositoryCount"`
	SyncInterval    string `json:"syncInterval"`
	ConfigLoadedAt  string `json:"configLoadedAt"`
	IndexLoadedAt   string `json:"indexLoadedAt"`
}

// readProcessLog 读取受托管进程的日志文件。
func readProcessLog(process instclient.ProcessStatus) (string, error) {
	payload, err := os.ReadFile(process.LogFile)
	if err != nil {
		return "", fmt.Errorf("读取进程日志 %s 失败：%w", process.LogFile, err)
	}
	return string(payload), nil
}

// writeCLIConfig 写一份只含连接事实的命令行配置。
func writeCLIConfig(path string, server string, key string) error {
	document := map[string]string{"server": server}
	if key != "" {
		document["apiKey"] = key
	}
	payload, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("生成命令行配置失败：%w", err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return fmt.Errorf("写入命令行配置 %s 失败：%w", path, err)
	}
	return nil
}

// runCLI 用真实命令行执行一次调用，连接配置始终来自显式 --config。
func (v *verifier) runCLI(ctx context.Context, configPath string, args ...string) (commandResult, error) {
	full := make([]string, 0, len(args)+2)
	full = append(full, args...)
	full = append(full, "--config", configPath)
	return runProcess(ctx, v.clientExe, full)
}

// runProcess 执行一条外部命令；非零退出以结果形式返回。
func runProcess(ctx context.Context, binary string, args []string) (commandResult, error) {
	command := exec.CommandContext(ctx, binary, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	err := command.Run()
	result := commandResult{Stdout: stdout.String(), Stderr: stderr.String()}
	if err == nil {
		return result, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
		return result, nil
	}
	return commandResult{}, fmt.Errorf("启动命令 %s 失败：%w", strings.Join(append([]string{binary}, args...), " "), err)
}

// expectExit 断言命令以指定退出码结束。
func expectExit(result commandResult, want int, label string) error {
	if result.ExitCode == want {
		return nil
	}
	return fmt.Errorf("%s：退出码 = %d，期望 %d\n标准输出：\n%s\n标准错误：\n%s",
		label, result.ExitCode, want, result.Stdout, result.Stderr)
}

// expectContains 断言文本包含片段。
func expectContains(text string, fragment string, label string) error {
	if strings.Contains(text, fragment) {
		return nil
	}
	return fmt.Errorf("%s：输出缺少 %q\n实际输出：\n%s", label, fragment, text)
}

// expectNoSecret 断言命令输出没有回显指定口令。
func expectNoSecret(result commandResult, secret string, label string) error {
	if strings.Contains(result.Stdout, secret) || strings.Contains(result.Stderr, secret) {
		return fmt.Errorf("%s：输出回显了接口口令", label)
	}
	return nil
}

// headersContain 判断响应头里是否出现指定片段。
func headersContain(headers http.Header, fragment string) bool {
	for name, values := range headers {
		if strings.Contains(name, fragment) {
			return true
		}
		for _, value := range values {
			if strings.Contains(value, fragment) {
				return true
			}
		}
	}
	return false
}

// httpGet 发一次 GET 请求并读回完整正文。
func httpGet(ctx context.Context, url string, bearer string) (int, []byte, http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, nil, err
	}
	body, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	if readErr != nil {
		return 0, nil, nil, readErr
	}
	if closeErr != nil {
		return 0, nil, nil, closeErr
	}
	return response.StatusCode, body, response.Header, nil
}

// decodeJSON 把一段 JSON 输出解成目标结构。
func decodeJSON[T any](payload string) (T, error) {
	var decoded T
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		return decoded, err
	}
	return decoded, nil
}
