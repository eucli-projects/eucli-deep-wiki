package launchconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromDirMissingReturnsEmpty(t *testing.T) {
	cfg, err := LoadFromDir(t.TempDir())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Instance != "" || cfg.DataDir != "" || cfg.Port != nil {
		t.Fatalf("expected empty config, got %+v", cfg)
	}
}

func TestParseValidConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	raw := []byte(`{"instance":"012-fix","dataDir":` + jsonString(dir) + `,"port":20001}`)
	cfg, err := Parse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Instance != "012-fix" {
		t.Fatalf("instance = %q", cfg.Instance)
	}
	if cfg.DataDir != filepath.Clean(dir) {
		t.Fatalf("dataDir = %q, want %q", cfg.DataDir, filepath.Clean(dir))
	}
	if cfg.Port == nil || *cfg.Port != 20001 {
		t.Fatalf("port = %v", cfg.Port)
	}
}

func TestParseRejectsInvalidValues(t *testing.T) {
	cases := []string{
		`{"instance":""}`,
		`{"instance":"../prod"}`,
		`{"dataDir":"relative/path"}`,
		`{"port":0}`,
		`{"port":70000}`,
		`{"unknown":1}`,
		`not json`,
	}
	for _, tc := range cases {
		if _, err := Parse([]byte(tc)); err == nil {
			t.Fatalf("expected error for %s", tc)
		}
	}
}

func TestInstanceRootFromExeDir(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "package")
	if got := InstanceRootFromExeDir(pkg); got != filepath.Clean(root) {
		t.Fatalf("got %q, want %q", got, filepath.Clean(root))
	}
	if got := InstanceRootFromExeDir(root); got != filepath.Clean(root) {
		t.Fatalf("got %q, want %q", got, filepath.Clean(root))
	}
}

func TestResolvePathsForPortableAndExternalDeploy(t *testing.T) {
	base := t.TempDir()
	exeDir := filepath.Join(base, "deploy")
	if err := os.MkdirAll(filepath.Join(exeDir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	winCfg := filepath.Join(exeDir, "config", "config.json")
	if err := os.WriteFile(winCfg, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Windows 部署脚本场景：配置在 exeDir\config\config.json，相对 data 应落在 exeDir\data
	if got := ResolveDataRoot("data", winCfg, exeDir); got != filepath.Join(exeDir, "data") {
		t.Fatalf("windows deploy dataRoot = %q, want %q", got, filepath.Join(exeDir, "data"))
	}

	// Docker 场景：程序在 /usr/local/bin 类似位置，配置在外部 /app/config.json，相对 data 应落在 /app/data
	externalApp := filepath.Join(base, "app")
	externalCfg := filepath.Join(externalApp, "config.json")
	if got := ResolveDataRoot("data", externalCfg, exeDir); got != filepath.Join(externalApp, "data") {
		t.Fatalf("external deploy dataRoot = %q, want %q", got, filepath.Join(externalApp, "data"))
	}

	// 打包形态：程序在 app/package，配置在 app/package/config.json，相对 data 应落在 app/data
	pkgDir := filepath.Join(base, "fw-app", "package")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pkgCfg := filepath.Join(pkgDir, "config.json")
	if err := os.WriteFile(pkgCfg, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved := ResolveConfigPath("config.json", true, pkgDir)
	if resolved != pkgCfg {
		t.Fatalf("resolved config = %q, want %q", resolved, pkgCfg)
	}
	if got := ResolveDataRoot("data", resolved, pkgDir); got != filepath.Join(base, "fw-app", "data") {
		t.Fatalf("package dataRoot = %q, want %q", got, filepath.Join(base, "fw-app", "data"))
	}
}

func jsonString(s string) string {
	b := make([]byte, 0, len(s)+2)
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' || s[i] == '"' {
			b = append(b, '\\')
		}
		b = append(b, s[i])
	}
	b = append(b, '"')
	return string(b)
}
