package localinst

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultReadyTimeout = 30 * time.Second
	defaultStopTimeout  = 5 * time.Second
	pollInterval        = 40 * time.Millisecond
	healthProbeTimeout  = time.Second
	portProbeInterval   = 100 * time.Millisecond
	portDialTimeout     = 200 * time.Millisecond
)

var readyAddrPattern = regexp.MustCompile(`is ready\s*(?:—|--|-)\s*listening on https?://(\S+)`)

// EnvOptions 控制隔离实例的子进程环境变量构造。
type EnvOptions struct {
	GitCA   string
	HomeDir string
	Extra   map[string]string
}

// StartOptions 描述启动一个独立隔离的 eucli-deep-wiki-server 进程所需的参数。
type StartOptions struct {
	// ServerExe 是编译好的 eucli-deep-wiki-server 可执行文件。
	ServerExe string
	// InstanceDir 是本实例独占的隔离根目录（其下创建 logs/、可选 data/、home/）。
	InstanceDir string
	// ConfigPath 是配置文件路径；留空时自动在 InstanceDir 下生成一份标准隔离配置。
	ConfigPath string
	// DataDir 可选：通过命令行 -data-dir 显式传入的数据根目录。
	DataDir string
	// InstanceName 可选：通过命令行 -instance 显式传入的实例标识。
	InstanceName string
	// HTTPAddress 可选：覆盖监听地址（如 "127.0.0.1:0" 或固定端口）；留空且未传 ExtraEnv 时默认 "127.0.0.1:0"。
	HTTPAddress string
	// OmitHTTPAddressFlag 为 true 时不传命令行 -http-address，用于测试环境变量或配置回退。
	OmitHTTPAddressFlag bool
	// GitCA 可选：本地参考 Git 服务的自签名 CA 证书路径。
	GitCA string
	// IsolateHome 为 true 时把 HOME / XDG_* / USERPROFILE / APPDATA 指向独占哨兵目录以检测越界写入。
	IsolateHome bool
	// ExtraEnv 可选：追加或覆盖的子进程环境变量。
	ExtraEnv map[string]string
	// ReadyTimeout 等待服务就绪的超时时间；<= 0 时使用默认值。
	ReadyTimeout time.Duration
}

// Handle 表示一个已启动并处于受管状态的隔离服务端进程。
type Handle struct {
	Port        uint16
	Address     string
	BaseURL     string
	InstanceDir string
	DataDir     string
	ConfigPath  string
	HomeDir     string
	LogFile     string

	command *exec.Cmd
	logFile *os.File
	done    chan struct{}
	waitErr error

	stopOnce sync.Once
	stopErr  error
}

// ReservePort 向操作系统申请一个当前空闲的 127.0.0.1 TCP 端口。
func ReservePort() (uint16, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("申请空闲端口失败：%w", err)
	}
	defer func() { _ = listener.Close() }()
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || addr.Port <= 0 || addr.Port > 65535 {
		return 0, errors.New("申请空闲端口失败：无效地址类型")
	}
	return uint16(addr.Port), nil
}

// WriteDefaultConfig 在 path 写入一份只含相对数据目录名的标准隔离服务端配置。
func WriteDefaultConfig(path string, seedPort uint16) error {
	if seedPort == 0 {
		seedPort = 19997
	}
	doc := map[string]any{
		"dataRoot":          "data",
		"repositoryRoot":    "repository",
		"repositoryIndex":   "repositories.json",
		"syncInterval":      "6h",
		"gitCommandTimeout": "2m",
		"maxParallelSyncs":  1,
		"httpAddress":       fmt.Sprintf("127.0.0.1:%d", seedPort),
		"defaultHistory":    "shallow",
		"gcThresholdMB":     2048,
		"gcGrowthMB":        300,
		"sizeLimitMB":       5120,
	}
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化默认隔离配置失败：%w", err)
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建配置目录失败：%w", err)
	}
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		return fmt.Errorf("写入默认隔离配置 %s 失败：%w", path, err)
	}
	return nil
}

// BuildIsolatedEnv 基于当前环境构造纯净隔离的子进程环境变量。
func BuildIsolatedEnv(base []string, opts EnvOptions) []string {
	return buildIsolatedEnvForOS(base, opts, runtime.GOOS)
}

func buildIsolatedEnvForOS(base []string, opts EnvOptions, goos string) []string {
	configCount := 2
	overrides := map[string]string{
		"GIT_CONFIG_KEY_0":    "http.proxy",
		"GIT_CONFIG_VALUE_0":  "",
		"GIT_CONFIG_KEY_1":    "https.proxy",
		"GIT_CONFIG_VALUE_1":  "",
		"NO_PROXY":            "127.0.0.1,localhost",
		"no_proxy":            "127.0.0.1,localhost",
		"GIT_TERMINAL_PROMPT": "0",
	}
	if strings.TrimSpace(opts.GitCA) != "" {
		overrides["GIT_SSL_CAINFO"] = opts.GitCA
		// Git for Windows 默认使用 schannel，会忽略 GIT_SSL_CAINFO；切到随附的 openssl 后端使本地自签名 CA 生效。
		if goos == "windows" {
			overrides["GIT_CONFIG_KEY_2"] = "http.sslBackend"
			overrides["GIT_CONFIG_VALUE_2"] = "openssl"
			configCount = 3
		}
	}
	overrides["GIT_CONFIG_COUNT"] = strconv.Itoa(configCount)
	if strings.TrimSpace(opts.HomeDir) != "" {
		for _, key := range []string{
			"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME",
			"USERPROFILE", "APPDATA", "LOCALAPPDATA",
		} {
			overrides[key] = opts.HomeDir
		}
	}
	for key, value := range opts.Extra {
		overrides[key] = value
	}

	skip := make(map[string]struct{}, len(overrides))
	for key := range overrides {
		skip[strings.ToUpper(key)] = struct{}{}
	}

	result := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := skip[strings.ToUpper(name)]; replaced {
			continue
		}
		result = append(result, entry)
	}
	for key, value := range overrides {
		result = append(result, key+"="+value)
	}
	return result
}

// StartServer 拉起隔离服务端实例并等待其打印就绪行且 /healthz 返回 200。
func StartServer(ctx context.Context, opts StartOptions) (*Handle, error) {
	if strings.TrimSpace(opts.ServerExe) == "" {
		return nil, errors.New("server 可执行文件路径不能为空")
	}
	if strings.TrimSpace(opts.InstanceDir) == "" {
		return nil, errors.New("实例隔离根目录不能为空")
	}
	instDir, err := filepath.Abs(opts.InstanceDir)
	if err != nil {
		return nil, fmt.Errorf("解析实例根目录失败：%w", err)
	}
	if err := os.MkdirAll(filepath.Join(instDir, "logs"), 0o755); err != nil {
		return nil, fmt.Errorf("创建实例日志目录失败：%w", err)
	}

	var homeDir string
	if opts.IsolateHome {
		homeDir = filepath.Join(instDir, "home")
		if err := os.MkdirAll(homeDir, 0o755); err != nil {
			return nil, fmt.Errorf("创建哨兵主目录失败：%w", err)
		}
	}

	configPath := opts.ConfigPath
	if strings.TrimSpace(configPath) == "" {
		configPath = filepath.Join(instDir, "config.json")
		if err := WriteDefaultConfig(configPath, 19997); err != nil {
			return nil, err
		}
	}

	dataDir := opts.DataDir
	if strings.TrimSpace(dataDir) == "" {
		dataDir = filepath.Join(filepath.Dir(configPath), "data")
	}

	args := buildServerArgs(configPath, opts)
	logPath := filepath.Join(instDir, "logs", "server.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("创建实例日志文件 %s 失败：%w", logPath, err)
	}

	command := exec.Command(opts.ServerExe, args...)
	command.Dir = instDir
	command.Stdout = logFile
	command.Stderr = logFile
	command.Env = BuildIsolatedEnv(os.Environ(), EnvOptions{
		GitCA:   opts.GitCA,
		HomeDir: homeDir,
		Extra:   opts.ExtraEnv,
	})
	if err := command.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf("启动服务端实例失败：%w", err)
	}

	handle := &Handle{
		InstanceDir: instDir,
		DataDir:     dataDir,
		ConfigPath:  configPath,
		HomeDir:     homeDir,
		LogFile:     logPath,
		command:     command,
		logFile:     logFile,
		done:        make(chan struct{}),
	}
	go func() {
		handle.waitErr = command.Wait()
		close(handle.done)
	}()

	timeout := opts.ReadyTimeout
	if timeout <= 0 {
		timeout = defaultReadyTimeout
	}
	if err := handle.waitReady(ctx, timeout); err != nil {
		_ = handle.Stop(context.Background())
		return nil, err
	}
	return handle, nil
}

func buildServerArgs(configPath string, opts StartOptions) []string {
	args := []string{"-config", configPath}
	if strings.TrimSpace(opts.DataDir) != "" {
		args = append(args, "-data-dir", opts.DataDir)
	}
	if strings.TrimSpace(opts.InstanceName) != "" {
		args = append(args, "-instance", opts.InstanceName)
	}
	if !opts.OmitHTTPAddressFlag {
		addr := strings.TrimSpace(opts.HTTPAddress)
		if addr == "" {
			addr = "127.0.0.1:0"
		}
		args = append(args, "-http-address", addr)
	}
	return args
}

func (h *Handle) waitReady(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: healthProbeTimeout}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-h.done:
			logText, _ := h.LogText()
			return fmt.Errorf("服务端实例提前退出：%w\n%s", h.waitErr, strings.TrimSpace(logText))
		default:
		}

		if logText, err := h.LogText(); err == nil {
			if addr, port, ok := ParseReadyAddress(logText); ok {
				h.Address = addr
				h.Port = port
				h.BaseURL = "http://" + addr
				if checkHealthz(ctx, client, h.BaseURL+"/healthz") {
					return nil
				}
			}
		}

		if time.Now().After(deadline) {
			logText, _ := h.LogText()
			return fmt.Errorf("服务端实例在 %s 内未就绪\n%s", timeout, strings.TrimSpace(logText))
		}
		if err := sleepWithContext(ctx, pollInterval); err != nil {
			return err
		}
	}
}

func checkHealthz(ctx context.Context, client *http.Client, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// ParseReadyAddress 从服务端日志中提取实际监听地址与端口号。
func ParseReadyAddress(logText string) (string, uint16, bool) {
	match := readyAddrPattern.FindStringSubmatch(logText)
	if len(match) < 2 {
		return "", 0, false
	}
	addr := strings.TrimSpace(match[1])
	_, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return "", 0, false
	}
	portNumber, err := strconv.Atoi(portText)
	if err != nil || portNumber <= 0 || portNumber > 65535 {
		return "", 0, false
	}
	return addr, uint16(portNumber), true
}

// LogText 读取本实例当前的全部日志输出。
func (h *Handle) LogText() (string, error) {
	payload, err := os.ReadFile(h.LogFile)
	if err != nil {
		return "", fmt.Errorf("读取实例日志 %s 失败：%w", h.LogFile, err)
	}
	return string(payload), nil
}

// Stop 停止实例进程并等待其监听端口完全关闭；重复调用幂等。
func (h *Handle) Stop(ctx context.Context) error {
	if h == nil {
		return nil
	}
	h.stopOnce.Do(func() {
		terminateProcess(h.command, h.done)
		if h.logFile != nil {
			_ = h.logFile.Close()
			h.logFile = nil
		}
		if h.Port > 0 {
			h.stopErr = WaitPortClosed(ctx, h.Port, defaultStopTimeout)
		}
	})
	return h.stopErr
}

// WaitPortClosed 在有限时间内等待 127.0.0.1:<port> 不再接受 TCP 连接。
func WaitPortClosed(ctx context.Context, port uint16, timeout time.Duration) error {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(int(port)))
	deadline := time.Now().Add(timeout)
	for {
		if !portAcceptsConnection(address) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("端口 %s 在实例停止后仍在监听", address)
		}
		if err := sleepWithContext(ctx, portProbeInterval); err != nil {
			return err
		}
	}
}

func portAcceptsConnection(address string) bool {
	conn, err := net.DialTimeout("tcp", address, portDialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func sleepWithContext(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
