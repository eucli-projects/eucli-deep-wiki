package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"devtools/common/localinst"
)

const (
	readyPollInterval   = 50 * time.Millisecond
	defaultReadyTimeout = 60 * time.Second
	defaultStopTimeout  = 5 * time.Second
	tcpDialTimeout      = 200 * time.Millisecond
	removeRetryCount    = 5
	removeRetryDelay    = 100 * time.Millisecond
)

type serverStartConfig struct {
	ServerExe    string
	ConfigPath   string
	DataDir      string
	Instance     string
	RootDir      string
	HomeDir      string
	LogPath      string
	Port         int
	ReadyTimeout time.Duration
}

type serverProcess struct {
	endpoint string
	port     int
	logPath  string

	cmd     *exec.Cmd
	logFile *os.File
	done    chan struct{}

	mu       sync.Mutex
	waitErr  error
	stopOnce sync.Once
	stopErr  error
}

// startServer 启动隔离 eucli-deep-wiki-server 子进程并等待其输出 is ready 且端口开始监听。
func startServer(ctx context.Context, cfg serverStartConfig) (*serverProcess, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.LogPath), 0o755); err != nil {
		return nil, fmt.Errorf("创建日志目录失败：%w", err)
	}
	logFile, err := os.OpenFile(cfg.LogPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("打开日志文件 %s 失败：%w", cfg.LogPath, err)
	}

	listenAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.Port))
	args := []string{
		"-config", cfg.ConfigPath,
		"-data-dir", cfg.DataDir,
		"-instance", cfg.Instance,
		"-http-address", listenAddr,
	}
	cmd := exec.Command(cfg.ServerExe, args...)
	cmd.Dir = cfg.RootDir
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = localinst.BuildIsolatedEnv(os.Environ(), localinst.EnvOptions{
		HomeDir: cfg.HomeDir,
	})
	configureServerCommand(cmd)

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, fmt.Errorf("启动 eucli-deep-wiki-server 失败：%w", err)
	}

	proc := &serverProcess{
		port:    cfg.Port,
		logPath: cfg.LogPath,
		cmd:     cmd,
		logFile: logFile,
		done:    make(chan struct{}),
	}
	go func() {
		waitErr := cmd.Wait()
		proc.mu.Lock()
		proc.waitErr = waitErr
		proc.mu.Unlock()
		close(proc.done)
	}()

	timeout := cfg.ReadyTimeout
	if timeout <= 0 {
		timeout = defaultReadyTimeout
	}
	endpoint, parsedPort, err := waitForReadyLog(ctx, cfg.LogPath, proc.done, proc.WaitErr, timeout)
	if err != nil {
		_ = proc.Stop(context.Background())
		return nil, err
	}
	proc.endpoint = endpoint
	proc.port = parsedPort
	return proc, nil
}

func (p *serverProcess) PID() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *serverProcess) Endpoint() string {
	return p.endpoint
}

func (p *serverProcess) Port() int {
	return p.port
}

func (p *serverProcess) Done() <-chan struct{} {
	return p.done
}

func (p *serverProcess) WaitErr() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.waitErr
}

func (p *serverProcess) LogExcerpt() string {
	payload, err := os.ReadFile(p.logPath)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(payload))
}

// Stop 终止子进程树、关闭日志文件并等待监听端口释放；重复调用幂等。
func (p *serverProcess) Stop(ctx context.Context) error {
	if p == nil {
		return nil
	}
	p.stopOnce.Do(func() {
		terminateProcessTree(p.cmd, p.done)
		if p.logFile != nil {
			_ = p.logFile.Close()
			p.logFile = nil
		}
		if p.port > 0 && p.port <= 65535 {
			p.stopErr = localinst.WaitPortClosed(ctx, uint16(p.port), defaultStopTimeout)
		}
	})
	return p.stopErr
}

func waitForReadyLog(
	ctx context.Context,
	logPath string,
	done <-chan struct{},
	waitErrFn func() error,
	timeout time.Duration,
) (string, int, error) {
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-ctx.Done():
			return "", 0, ctx.Err()
		case <-done:
			logBytes, _ := os.ReadFile(logPath)
			return "", 0, fmt.Errorf("eucli-deep-wiki-server 实例提前退出：%w\n%s", waitErrFn(), strings.TrimSpace(string(logBytes)))
		default:
		}

		if endpoint, port, ready := probeReadyFromLog(logPath); ready {
			return endpoint, port, nil
		}
		if time.Now().After(deadline) {
			logBytes, _ := os.ReadFile(logPath)
			return "", 0, fmt.Errorf("等待 eucli-deep-wiki-server 就绪超时（%s）：\n%s", timeout, strings.TrimSpace(string(logBytes)))
		}
		if err := waitTimer(ctx, readyPollInterval); err != nil {
			return "", 0, err
		}
	}
}

func probeReadyFromLog(logPath string) (string, int, bool) {
	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		return "", 0, false
	}
	addr, port, ok := localinst.ParseReadyAddress(string(logBytes))
	if !ok || !portAcceptsTCP(int(port)) {
		return "", 0, false
	}
	return "http://" + addr, int(port), true
}

func parsePortFromEndpoint(endpoint string) (int, bool) {
	trimmed := strings.TrimPrefix(strings.TrimPrefix(endpoint, "http://"), "https://")
	_, portText, err := net.SplitHostPort(trimmed)
	if err != nil {
		return 0, false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return 0, false
	}
	return port, true
}

func portAcceptsTCP(port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, tcpDialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func waitTimer(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func removeDirWithRetry(ctx context.Context, dir string) error {
	var lastErr error
	for attempt := 0; attempt < removeRetryCount; attempt++ {
		err := os.RemoveAll(dir)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return nil
		}
		lastErr = err
		if waitErr := waitTimer(ctx, removeRetryDelay); waitErr != nil {
			return lastErr
		}
	}
	return lastErr
}
