package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveGolangciLint(t *testing.T) {
	lookPathUnavailable := errors.New("PATH 中不存在 golangci-lint")
	tests := []struct {
		name         string
		flagValue    string
		envValue     string
		pathValue    string
		pathErr      error
		wantLookPath bool
		want         string
		wantErr      bool
	}{
		{
			name:      "参数优先于环境变量与 PATH",
			flagValue: "C:/flag/golangci-lint.exe",
			envValue:  "C:/env/golangci-lint.exe",
			pathValue: "C:/path/golangci-lint.exe",
			want:      "C:/flag/golangci-lint.exe",
		},
		{
			name:      "参数为空时环境变量优先于 PATH",
			envValue:  "C:/env/golangci-lint.exe",
			pathValue: "C:/path/golangci-lint.exe",
			want:      "C:/env/golangci-lint.exe",
		},
		{
			name:         "参数与环境变量为空时取 PATH 结果",
			pathValue:    "C:/path/golangci-lint.exe",
			wantLookPath: true,
			want:         "C:/path/golangci-lint.exe",
		},
		{
			name:         "三者都不可用时返回错误",
			pathErr:      lookPathUnavailable,
			wantLookPath: true,
			wantErr:      true,
		},
		{
			name:         "仅含空白的参数与环境变量视为未提供",
			flagValue:    " \t ",
			envValue:     "   ",
			pathValue:    "C:/path/golangci-lint.exe",
			wantLookPath: true,
			want:         "C:/path/golangci-lint.exe",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			getenv := func(key string) string {
				if key != "GOLANGCI_LINT_BIN" {
					t.Fatalf("getenv 键 = %q，期望 GOLANGCI_LINT_BIN", key)
				}
				return test.envValue
			}
			lookPathCalled := false
			lookPath := func(name string) (string, error) {
				lookPathCalled = true
				if name != "golangci-lint" {
					t.Fatalf("lookPath 名称 = %q，期望 golangci-lint", name)
				}
				return test.pathValue, test.pathErr
			}
			got, err := resolveGolangciLint(test.flagValue, getenv, lookPath)
			if lookPathCalled != test.wantLookPath {
				t.Fatalf("lookPath 调用 = %t，期望 %t", lookPathCalled, test.wantLookPath)
			}
			if test.wantErr {
				if err == nil {
					t.Fatal("resolveGolangciLint() error = nil，期望错误")
				}
				for _, fragment := range []string{"-golangci-lint-bin", "GOLANGCI_LINT_BIN"} {
					if !strings.Contains(err.Error(), fragment) {
						t.Fatalf("错误 %q 缺少片段 %q", err, fragment)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveGolangciLint() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("resolveGolangciLint() = %q，期望 %q", got, test.want)
			}
		})
	}
}

func TestResolveRepositoryRoot(t *testing.T) {
	t.Run("空目录缺少应用清单时拒绝", func(t *testing.T) {
		_, err := resolveRepositoryRoot(t.TempDir())
		if err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
		}
		if !strings.Contains(err.Error(), "fw-app.json") {
			t.Fatalf("错误 %q 缺少片段 %q", err, "fw-app.json")
		}
	})

	t.Run("缺少 go.work 时显式拒绝", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "repo")
		writeTestFile(t, filepath.Join(root, "fw-app.json"), "{}")
		_, err := resolveRepositoryRoot(root)
		if err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
		}
		if !strings.Contains(err.Error(), "go.work") {
			t.Fatalf("错误 %q 缺少片段 %q", err, "go.work")
		}
	})

	t.Run("缺少模块 go.mod 时显式拒绝", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "repo")
		createRepositoryFixture(t, root)
		if err := os.Remove(filepath.Join(root, "cli", "go.mod")); err != nil {
			t.Fatalf("移除夹具文件失败：%v", err)
		}
		_, err := resolveRepositoryRoot(root)
		if err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
		}
		if !strings.Contains(err.Error(), "cli") {
			t.Fatalf("错误 %q 缺少片段 %q", err, "cli")
		}
	})

	t.Run("缺少模块 .golangci.yml 时显式拒绝", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "repo")
		createRepositoryFixture(t, root)
		if err := os.Remove(filepath.Join(root, "server", ".golangci.yml")); err != nil {
			t.Fatalf("移除夹具文件失败：%v", err)
		}
		_, err := resolveRepositoryRoot(root)
		if err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
		}
		if !strings.Contains(err.Error(), ".golangci.yml") {
			t.Fatalf("错误 %q 缺少片段 %q", err, ".golangci.yml")
		}
	})

	t.Run("齐备时返回绝对路径", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "repo")
		createRepositoryFixture(t, root)
		got, err := resolveRepositoryRoot(root)
		if err != nil {
			t.Fatalf("resolveRepositoryRoot() error = %v", err)
		}
		want, err := filepath.Abs(root)
		if err != nil {
			t.Fatalf("解析期望路径失败：%v", err)
		}
		if got != want {
			t.Fatalf("resolveRepositoryRoot() = %q，期望 %q", got, want)
		}
	})
}

func TestRunRejectsInvalidRoot(t *testing.T) {
	err := run(context.Background(), []string{"-root", t.TempDir()})
	if err == nil {
		t.Fatal("run() error = nil，期望非法根目录错误")
	}
	if !strings.Contains(err.Error(), "fw-app.json") {
		t.Fatalf("错误 %q 缺少片段 %q", err, "fw-app.json")
	}
}

func TestBuildLintStepsCoversEveryModule(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	steps := buildLintSteps(root, "golangci-lint")
	if len(steps) != len(goModules)*2 {
		t.Fatalf("步骤数 = %d，期望 %d", len(steps), len(goModules)*2)
	}
	for index, module := range goModules {
		verifyStep := steps[index*2]
		runStep := steps[index*2+1]
		wantDir := filepath.Join(root, module.dir)
		wantCfg := filepath.Join(wantDir, ".golangci.yml")
		if verifyStep.dir != wantDir || len(verifyStep.args) != 4 || verifyStep.args[0] != "config" || verifyStep.args[3] != wantCfg {
			t.Fatalf("模块 %s 的配置校验步骤不正确：%s %v", module.name, verifyStep.dir, verifyStep.args)
		}
		if runStep.dir != wantDir || runStep.command != "golangci-lint" {
			t.Fatalf("模块 %s 的运行步骤不正确：%s %s", module.name, runStep.dir, runStep.command)
		}
		if len(runStep.args) != 7 || runStep.args[0] != "run" || runStep.args[1] != "--allow-serial-runners" ||
			runStep.args[2] != "--config" || runStep.args[3] != wantCfg ||
			runStep.args[4] != "--max-issues-per-linter=0" || runStep.args[5] != "--max-same-issues=0" ||
			runStep.args[6] != "./..." {
			t.Fatalf("模块 %s 的参数 = %v，期望 run --allow-serial-runners --config <mod>/.golangci.yml --max-issues-per-linter=0 --max-same-issues=0 ./...", module.name, runStep.args)
		}
	}
}

func TestBuildVetStepsCoversEveryModule(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	steps := buildVetSteps(root)
	if len(steps) != len(goModules) {
		t.Fatalf("步骤数 = %d，期望 %d", len(steps), len(goModules))
	}
	for _, step := range steps {
		if step.command != "go" || len(step.args) != 2 || step.args[0] != "vet" || step.args[1] != "./..." {
			t.Fatalf("go vet 步骤参数不正确：%v %v", step.command, step.args)
		}
	}
}

func TestBuildIndependentBuildSteps(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	baseEnv := []string{"PATH=/bin", "GOWORK=/somewhere/go.work", "gowork=/another/go.work", "LANG=C"}
	steps := buildIndependentBuildSteps(root, baseEnv)
	if len(steps) != 2 {
		t.Fatalf("独立编译步骤数 = %d，期望 2（server 与 cli）", len(steps))
	}
	for index, module := range independentModules {
		step := steps[index]
		wantDir := filepath.Join(root, module.dir)
		if step.dir != wantDir {
			t.Fatalf("模块 %s 的目录 = %q，期望 %q", module.name, step.dir, wantDir)
		}
		if step.command != "go" || len(step.args) != 2 || step.args[0] != "build" || step.args[1] != "./..." {
			t.Fatalf("模块 %s 的独立编译命令不正确：%s %v", module.name, step.command, step.args)
		}
		if countEnv(step.env, "GOWORK") != 1 {
			t.Fatalf("模块 %s 的环境必须只保留一个 GOWORK，实际 = %v", module.name, step.env)
		}
		if !containsEnv(step.env, "GOWORK=off") {
			t.Fatalf("模块 %s 的环境缺少 GOWORK=off，实际 = %v", module.name, step.env)
		}
		for _, inherited := range []string{"GOWORK=/somewhere/go.work", "gowork=/another/go.work"} {
			if containsEnv(step.env, inherited) {
				t.Fatalf("模块 %s 保留了继承的 GOWORK 项 %q", module.name, inherited)
			}
		}
		if !containsEnv(step.env, "PATH=/bin") || !containsEnv(step.env, "LANG=C") {
			t.Fatalf("模块 %s 丢失了其它继承环境：%v", module.name, step.env)
		}
	}
}

// TestDepguardRejectsForbiddenImport 是 depguard 负向反证：
// 用仓库真实 server/.golangci.yml 扫描一个导入禁用模块的临时模块，必须被判红且报出规则依据。
func TestDepguardRejectsForbiddenImport(t *testing.T) {
	lintBin, err := resolveGolangciLint("", os.Getenv, exec.LookPath)
	if err != nil {
		t.Fatalf("负向反证测试需要可用的 golangci-lint：%v", err)
	}
	root, err := resolveRepositoryRoot(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatalf("定位仓库根目录失败：%v", err)
	}

	probeRoot := filepath.Join(t.TempDir(), "probe")
	writeTestFile(t, filepath.Join(probeRoot, "fakecli", "go.mod"), "module eucli-dw\n\ngo 1.25\n")
	writeTestFile(t, filepath.Join(probeRoot, "fakecli", "fake.go"), "package fake\n\n// Value 是夹具占位值。\nconst Value = 1\n")
	writeTestFile(t, filepath.Join(probeRoot, "server", "go.mod"), strings.Join([]string{
		"module eucli-deep-wiki-server",
		"",
		"go 1.25",
		"",
		"require eucli-dw v0.0.0",
		"",
		"replace eucli-dw => ../fakecli",
		"",
	}, "\n"))
	writeTestFile(t, filepath.Join(probeRoot, "server", "check.go"), "package server\n\nimport _ \"eucli-dw\"\n")

	command := exec.Command(lintBin, "run", "--config", filepath.Join(root, "server", ".golangci.yml"), "./...")
	command.Dir = filepath.Join(probeRoot, "server")
	output, runErr := command.CombinedOutput()
	if runErr == nil {
		t.Fatalf("禁用导入未被拦截，golangci-lint 输出：%s", output)
	}
	text := string(output)
	for _, fragment := range []string{"depguard", "eucli-dw", "双侧零共享代码"} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("golangci-lint 输出缺少片段 %q：%s", fragment, text)
		}
	}
}

// createRepositoryFixture 造一份通过根目录校验的最小仓库结构。
func createRepositoryFixture(t *testing.T, root string) {
	t.Helper()
	writeTestFile(t, filepath.Join(root, "fw-app.json"), "{\"id\":\"fixture\"}\n")
	writeTestFile(t, filepath.Join(root, "go.work"), "go 1.25\n")
	for _, module := range goModules {
		dir := filepath.Join(root, module.dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("创建模块目录 %s 失败：%v", dir, err)
		}
		moduleName := "example.com/" + strings.ReplaceAll(module.name, "/", "-")
		writeTestFile(t, filepath.Join(dir, "go.mod"), "module "+moduleName+"\n\ngo 1.25\n")
		writeTestFile(t, filepath.Join(dir, ".golangci.yml"), "version: \"2\"\n")
	}
}

// writeTestFile 写入测试临时文件，失败时终止当前子测试。
func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录 %s 失败：%v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入临时文件 %s 失败：%v", path, err)
	}
}

// countEnv 统计环境变量名（大小写不敏感）出现次数。
func countEnv(env []string, name string) int {
	count := 0
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, name) {
			count++
		}
	}
	return count
}

// containsEnv 判断环境列表里是否有完全匹配的项。
func containsEnv(env []string, target string) bool {
	for _, entry := range env {
		if entry == target {
			return true
		}
	}
	return false
}
