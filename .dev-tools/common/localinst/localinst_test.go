package localinst

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseReadyAddress(t *testing.T) {
	t.Parallel()

	logText := "2026/12/22 21:00:00 launch instance: alpha\n2026/12/22 21:00:00 eucli-deep-wiki-server is ready — listening on http://127.0.0.1:43210\n"
	addr, port, ok := ParseReadyAddress(logText)
	if !ok {
		t.Fatalf("ParseReadyAddress() 未命中日志：%q", logText)
	}
	if addr != "127.0.0.1:43210" || port != 43210 {
		t.Fatalf("got (%q, %d), want (127.0.0.1:43210, 43210)", addr, port)
	}
	if _, _, ok := ParseReadyAddress("still booting..."); ok {
		t.Fatal("未就绪日志不应命中")
	}
}

func TestBuildIsolatedEnvReplacesProxyAndHome(t *testing.T) {
	t.Parallel()

	home := filepath.Join(t.TempDir(), "sentinel-home")
	base := []string{"PATH=/usr/bin", "HOME=/real/home", "NO_PROXY=old", "KEEP=1"}
	env := BuildIsolatedEnv(base, EnvOptions{
		GitCA:   "/tmp/ca.pem",
		HomeDir: home,
		Extra:   map[string]string{"EUCLI_DW_INSTANCE": "iso-env"},
	})

	kv := make(map[string]string, len(env))
	for _, entry := range env {
		k, v, _ := strings.Cut(entry, "=")
		kv[k] = v
	}
	if kv["HOME"] != home || kv["XDG_CONFIG_HOME"] != home || kv["APPDATA"] != home {
		t.Fatalf("哨兵主目录未覆盖完整：%v", kv)
	}
	if kv["GIT_SSL_CAINFO"] != "/tmp/ca.pem" || kv["EUCLI_DW_INSTANCE"] != "iso-env" {
		t.Fatalf("自定义变量缺失：%v", kv)
	}
	if kv["KEEP"] != "1" {
		t.Fatalf("未冲突的基础变量不应丢失：%v", kv)
	}

	winEnv := buildIsolatedEnvForOS(base, EnvOptions{GitCA: "C:\\tmp\\ca.pem"}, "windows")
	winKV := make(map[string]string, len(winEnv))
	for _, entry := range winEnv {
		k, v, _ := strings.Cut(entry, "=")
		winKV[k] = v
	}
	if winKV["GIT_CONFIG_COUNT"] != "3" || winKV["GIT_CONFIG_KEY_2"] != "http.sslBackend" || winKV["GIT_CONFIG_VALUE_2"] != "openssl" {
		t.Fatalf("Windows 自签名 CA 应切换到 openssl 后端：%v", winKV)
	}
}

func TestSnapshotAndCompareDir(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "absent")
	beforeMissing, err := SnapshotDir(missing)
	if err != nil {
		t.Fatalf("SnapshotDir(absent) error = %v", err)
	}
	if beforeMissing.Exists {
		t.Fatal("不存在目录应标记 Exists=false")
	}
	if err := CompareDir(beforeMissing, beforeMissing); err != nil {
		t.Fatalf("未变目录比对失败：%v", err)
	}

	dir := t.TempDir()
	if err := EnsureDirEmpty(dir); err != nil {
		t.Fatalf("空目录应通过 EnsureDirEmpty：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "leak.txt"), []byte("oops"), 0o600); err != nil {
		t.Fatalf("写测试文件失败：%v", err)
	}
	if err := EnsureDirEmpty(dir); err == nil {
		t.Fatal("非空目录应触发 EnsureDirEmpty 失败")
	}

	before, err := SnapshotDir(dir)
	if err != nil {
		t.Fatalf("SnapshotDir() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "leak.txt"), []byte("mutated"), 0o600); err != nil {
		t.Fatalf("修改测试文件失败：%v", err)
	}
	after, err := SnapshotDir(dir)
	if err != nil {
		t.Fatalf("SnapshotDir(after) error = %v", err)
	}
	if err := CompareDir(before, after); err == nil {
		t.Fatal("修改文件应触发 CompareDir 失败")
	}
}

func TestReservePortAndDefaultConfig(t *testing.T) {
	t.Parallel()

	port, err := ReservePort()
	if err != nil || port == 0 {
		t.Fatalf("ReservePort() = %d, %v", port, err)
	}

	cfgPath := filepath.Join(t.TempDir(), "nested", "config.json")
	if err := WriteDefaultConfig(cfgPath, port); err != nil {
		t.Fatalf("WriteDefaultConfig() error = %v", err)
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("读取配置失败：%v", err)
	}
	if !strings.Contains(string(data), `"dataRoot": "data"`) {
		t.Fatalf("默认配置缺少 dataRoot：%s", data)
	}
}

func TestWorkspaceLifecycle(t *testing.T) {
	t.Parallel()

	ws, err := NewWorkspace("localinst-test-")
	if err != nil {
		t.Fatalf("NewWorkspace() error = %v", err)
	}
	dir := ws.Dir()
	if err := ws.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := ws.Close(); err != nil {
		t.Fatalf("重复 Close() 应幂等：%v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("临时目录应已删除：%v", err)
	}
}
