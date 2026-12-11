package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"devtools/common/testdataspec"
)

func TestResolveInstBinary(t *testing.T) {
	lookPathUnavailable := errors.New("PATH 中不存在 eucli-inst")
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
			flagValue: "tools/flag/eucli-inst.exe",
			envValue:  "tools/env/eucli-inst.exe",
			pathValue: "tools/path/eucli-inst.exe",
			want:      "tools/flag/eucli-inst.exe",
		},
		{
			name:      "参数为空时环境变量优先于 PATH",
			envValue:  "tools/env/eucli-inst.exe",
			pathValue: "tools/path/eucli-inst.exe",
			want:      "tools/env/eucli-inst.exe",
		},
		{
			name:         "参数与环境变量为空时取 PATH 结果",
			pathValue:    "tools/path/eucli-inst.exe",
			wantLookPath: true,
			want:         "tools/path/eucli-inst.exe",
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
			pathValue:    "tools/path/eucli-inst.exe",
			wantLookPath: true,
			want:         "tools/path/eucli-inst.exe",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			getenv := func(key string) string {
				if key != "EUCLI_INST_BIN" {
					t.Fatalf("getenv 键 = %q，期望 EUCLI_INST_BIN", key)
				}
				return test.envValue
			}
			lookPathCalled := false
			lookPath := func(name string) (string, error) {
				lookPathCalled = true
				if name != "eucli-inst" {
					t.Fatalf("lookPath 名称 = %q，期望 eucli-inst", name)
				}
				return test.pathValue, test.pathErr
			}
			got, err := resolveInstBinary(test.flagValue, getenv, lookPath)
			if lookPathCalled != test.wantLookPath {
				t.Fatalf("lookPath 调用 = %t，期望 %t", lookPathCalled, test.wantLookPath)
			}
			if test.wantErr {
				if err == nil {
					t.Fatal("resolveInstBinary() error = nil，期望错误")
				}
				for _, fragment := range []string{"-inst-bin", "EUCLI_INST_BIN"} {
					if !strings.Contains(err.Error(), fragment) {
						t.Fatalf("错误 %q 缺少片段 %q", err, fragment)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveInstBinary() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("resolveInstBinary() = %q，期望 %q", got, test.want)
			}
		})
	}
}

func TestResolveRepositoryRoot(t *testing.T) {
	t.Run("空目录缺少仓库事实时拒绝", func(t *testing.T) {
		if _, err := resolveRepositoryRoot(t.TempDir()); err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
		}
	})

	t.Run("缺少生成器入口时显式拒绝", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "repo")
		createRepositoryFixture(t, root)
		if err := os.Remove(filepath.Join(root, ".dev-tools", "eucli-testdata", "main.go")); err != nil {
			t.Fatalf("移除夹具文件失败：%v", err)
		}
		_, err := resolveRepositoryRoot(root)
		if err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
		}
		if !strings.Contains(err.Error(), "eucli-testdata") {
			t.Fatalf("错误 %q 缺少片段 %q", err, "eucli-testdata")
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

func TestRunHelpSucceeds(t *testing.T) {
	if err := run(context.Background(), []string{"-help"}); err != nil {
		t.Fatalf("run(-help) error = %v，期望帮助请求不算失败", err)
	}
}

func TestRunRejectsInvalidRoot(t *testing.T) {
	err := run(context.Background(), []string{"-root", t.TempDir(), "-inst-bin", "eucli-inst"})
	if err == nil {
		t.Fatal("run() error = nil，期望非法根目录错误")
	}
	if !strings.Contains(err.Error(), "fw-app.json") {
		t.Fatalf("错误 %q 缺少片段 %q", err, "fw-app.json")
	}
}

func TestValidateGeneratedKey(t *testing.T) {
	valid := strings.Repeat("ab", testdataspec.APIKeyHexLength/2)
	if err := validateGeneratedKey(valid); err != nil {
		t.Fatalf("合法钥匙被拒绝：%v", err)
	}
	for _, key := range []string{"", "short", strings.Repeat("AB", 32), strings.Repeat("zz", 32)} {
		if err := validateGeneratedKey(key); err == nil {
			t.Fatalf("非法钥匙 %q 未被拒绝", key)
		}
	}
}

func TestExpectNames(t *testing.T) {
	if err := expectNames("demo", []string{"a", "b"}, []string{"a", "b"}); err != nil {
		t.Fatalf("一致序列被拒绝：%v", err)
	}
	if err := expectNames("demo", []string{"b", "a"}, []string{"a", "b"}); err == nil {
		t.Fatal("顺序不同未被拒绝")
	}
	if err := expectNames("demo", []string{"a"}, []string{"a", "b"}); err == nil {
		t.Fatal("长度不同未被拒绝")
	}
}

func TestFingerprintLifecycle(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "config.json"), "{}\n")
	initializeRepository(t, filepath.Join(root, "repo"), map[string]string{"README.md": "# demo\n"})

	before, err := takeFingerprint(root)
	if err != nil {
		t.Fatalf("takeFingerprint() error = %v", err)
	}
	if len(before.Files) != 2 || len(before.Heads) != 1 {
		t.Fatalf("摘要不完整：files=%d heads=%d", len(before.Files), len(before.Heads))
	}

	after, err := takeFingerprint(root)
	if err != nil {
		t.Fatalf("takeFingerprint() error = %v", err)
	}
	if err := compareFingerprints(before, after); err != nil {
		t.Fatalf("相同目录的摘要不一致：%v", err)
	}
	if err := ensurePreserved(before, after); err != nil {
		t.Fatalf("相同目录被判定为改写：%v", err)
	}
	if err := ensureNewEntriesUnder(before, after, []string{"anything"}); err != nil {
		t.Fatalf("没有新增条目却报告越界：%v", err)
	}

	writeTestFile(t, filepath.Join(root, "new-topic", "data.txt"), "data\n")
	created, err := takeFingerprint(root)
	if err != nil {
		t.Fatalf("takeFingerprint() error = %v", err)
	}
	if err := ensurePreserved(before, created); err != nil {
		t.Fatalf("既有条目被误判为改写：%v", err)
	}
	if err := ensureNewEntriesUnder(before, created, []string{"new-topic"}); err != nil {
		t.Fatalf("合法新增被拒绝：%v", err)
	}
	if err := ensureNewEntriesUnder(before, created, []string{"other"}); err == nil {
		t.Fatal("越界新增未被拒绝")
	}

	writeTestFile(t, filepath.Join(root, "config.json"), "{\"changed\":true}\n")
	changed, err := takeFingerprint(root)
	if err != nil {
		t.Fatalf("takeFingerprint() error = %v", err)
	}
	if err := ensurePreserved(before, changed); err == nil {
		t.Fatal("既有文件被改写却未被发现")
	}
	if err := compareFingerprints(before, changed); err == nil {
		t.Fatal("内容变化却未产生摘要差异")
	}
}

func TestInspectShowcaseRejectsIncompleteDirectory(t *testing.T) {
	_, err := inspectShowcase(t.TempDir())
	if err == nil {
		t.Fatal("inspectShowcase() error = nil，期望错误")
	}
	if !strings.Contains(err.Error(), testdataspec.MarkerFileName) {
		t.Fatalf("错误 %q 缺少片段 %q", err, testdataspec.MarkerFileName)
	}
}

func TestWriteCLIConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	if err := writeCLIConfig(path, "http://127.0.0.1:43111", "0123456789abcdef"); err != nil {
		t.Fatalf("writeCLIConfig() error = %v", err)
	}
	var decoded map[string]string
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取配置失败：%v", err)
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("解析配置失败：%v", err)
	}
	if decoded["server"] != "http://127.0.0.1:43111" || decoded["apiKey"] != "0123456789abcdef" {
		t.Fatalf("配置内容不正确：%v", decoded)
	}
}

func TestDecodePayloads(t *testing.T) {
	syncValue, err := decodeJSON[syncPayload](`{"name":"multi-lang-repo","action":"cloned","branch":"main"}`)
	if err != nil || syncValue.Action != "cloned" || syncValue.Branch != "main" {
		t.Fatalf("syncPayload = %+v, %v", syncValue, err)
	}

	repos, err := decodeJSON[reposPayload](`{"repositories":[{"name":"multi-lang-repo","onDisk":true,"shallow":true,"effectiveHistory":"shallow"}]}`)
	if err != nil {
		t.Fatalf("reposPayload error = %v", err)
	}
	entry, ok := repos.find("multi-lang-repo")
	if !ok || !entry.OnDisk || entry.EffectiveHistory != "shallow" {
		t.Fatalf("repos.find() = %+v, %t", entry, ok)
	}

	tree, err := decodeJSON[treePayload](`{"entries":[{"name":"文档","path":"文档","type":"dir"},{"name":"中文 说明.md","path":"文档/中文 说明.md","type":"file"}]}`)
	if err != nil {
		t.Fatalf("treePayload error = %v", err)
	}
	if !tree.hasEntry("文档", "文档", "dir") || !tree.hasEntry("中文 说明.md", "文档/中文 说明.md", "file") {
		t.Fatalf("tree.hasEntry() 未命中：%+v", tree.Entries)
	}
	if tree.hasEntry("文档", "文档", "file") {
		t.Fatal("tree.hasEntry() 对类型不敏感")
	}

	search, err := decodeJSON[searchPayload](`{"matches":[{"path":"docs/notes with spaces.md","line":6,"text":"符号=<萤火虫#42>"}]}`)
	if err != nil || len(search.Matches) != 1 {
		t.Fatalf("searchPayload = %+v, %v", search, err)
	}

	if _, err := decodeJSON[syncPayload]("不是 JSON"); err == nil {
		t.Fatal("decodeJSON() error = nil，期望解析失败")
	}
}

// createRepositoryFixture 造一份通过根目录校验的最小仓库结构。
func createRepositoryFixture(t *testing.T, root string) {
	t.Helper()
	writeTestFile(t, filepath.Join(root, "fw-app.json"), "{\"id\":\"fixture\"}\n")
	writeTestFile(t, filepath.Join(root, "go.work"), "go 1.25\n")
	writeTestFile(t, filepath.Join(root, ".dev-tools", "go.mod"), "module devtools\n\ngo 1.25\n")
	writeTestFile(t, filepath.Join(root, ".dev-tools", "eucli-testdata", "main.go"), "package main\n")
	writeTestFile(t, filepath.Join(root, ".dev-tools", "general-verification-tools", "verify-testdata", "eucli-inst.toml"), "version = 1\n")
	writeTestFile(t, filepath.Join(root, "server", "go.mod"), "module example.com/server\n\ngo 1.25\n")
	writeTestFile(t, filepath.Join(root, "cli", "go.mod"), "module example.com/cli\n\ngo 1.25\n")
}

// writeTestFile 写入测试临时文件，失败时终止当前子测试。
func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录 %s 失败：%v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入临时文件 %s 失败：%v", path, err)
	}
}

// requireGit 在 PATH 缺少 git 时跳过需要真实仓库的用例。
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("PATH 中缺少 git，跳过需要真实仓库的用例")
	}
}

// initializeRepository 造一个带单次提交的仓库。
func initializeRepository(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("创建仓库目录失败：%v", err)
	}
	for relative, content := range files {
		writeTestFile(t, filepath.Join(dir, relative), content)
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "commit", "-q", "-m", "fixture"},
	} {
		command := exec.Command("git", args...)
		command.Dir = dir
		command.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %s 失败：%v\n%s", strings.Join(args, " "), err, output)
		}
	}
}
