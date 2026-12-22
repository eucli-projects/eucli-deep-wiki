package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveRepositoryRoot(t *testing.T) {
	t.Run("空目录缺少应用清单时拒绝", func(t *testing.T) {
		if _, err := resolveRepositoryRoot(t.TempDir()); err == nil {
			t.Fatal("resolveRepositoryRoot() error = nil，期望错误")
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
	err := run(context.Background(), []string{"-root", t.TempDir()})
	if err == nil {
		t.Fatal("run() error = nil，期望非法根目录错误")
	}
	if !strings.Contains(err.Error(), "fw-app.json") {
		t.Fatalf("错误 %q 缺少片段 %q", err, "fw-app.json")
	}
}

func TestReadServiceProfile(t *testing.T) {
	dataDir := t.TempDir()
	writeTestFile(t, filepath.Join(dataDir, "service-profile.json"), "{\n  \"port\": 43111,\n  \"key\": \"0123456789abcdef\"\n}\n")

	profile, err := readServiceProfile(dataDir)
	if err != nil {
		t.Fatalf("readServiceProfile() error = %v", err)
	}
	if profile.Port != 43111 || profile.Key != "0123456789abcdef" {
		t.Fatalf("画像 = %+v", profile)
	}

	if _, err := readServiceProfile(t.TempDir()); err == nil {
		t.Fatal("readServiceProfile() error = nil，期望缺少文件错误")
	}
}

func TestWriteCLIConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := writeCLIConfig(path, "http://127.0.0.1:43111", ""); err != nil {
		t.Fatalf("writeCLIConfig() error = %v", err)
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取配置失败：%v", err)
	}
	text := string(payload)
	if !strings.Contains(text, `"server": "http://127.0.0.1:43111"`) {
		t.Fatalf("配置缺少服务地址：%s", text)
	}
	if strings.Contains(text, "apiKey") {
		t.Fatalf("无钥匙配置不应写入 apiKey：%s", text)
	}

	if err := writeCLIConfig(path, "http://127.0.0.1:43111", "0123456789abcdef"); err != nil {
		t.Fatalf("writeCLIConfig() error = %v", err)
	}
	payload, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取配置失败：%v", err)
	}
	if !strings.Contains(string(payload), `"apiKey": "0123456789abcdef"`) {
		t.Fatalf("配置缺少钥匙：%s", payload)
	}
}

func TestExpectationHelpers(t *testing.T) {
	result := commandResult{Stdout: "已加入 reference", Stderr: "失败: unauthorized", ExitCode: 4}
	if err := expectExit(result, 4, "demo"); err != nil {
		t.Fatalf("expectExit() error = %v", err)
	}
	if err := expectExit(result, 0, "demo"); err == nil {
		t.Fatal("expectExit() error = nil，期望退出码不符")
	}
	if err := expectContains(result.Stdout, "已加入", "demo"); err != nil {
		t.Fatalf("expectContains() error = %v", err)
	}
	if err := expectContains(result.Stdout, "不存在", "demo"); err == nil {
		t.Fatal("expectContains() error = nil，期望缺少片段")
	}
	if err := expectNoSecret(result, "top-secret-key", "demo"); err != nil {
		t.Fatalf("expectNoSecret() error = %v", err)
	}
	if err := expectNoSecret(commandResult{Stdout: "top-secret-key"}, "top-secret-key", "demo"); err == nil {
		t.Fatal("expectNoSecret() error = nil，期望发现口令回显")
	}
}

func TestDecodePayloads(t *testing.T) {
	syncValue, err := decodeJSON[syncPayload](`{"name":"reference","action":"cloned","branch":"main"}`)
	if err != nil || syncValue.Action != "cloned" || syncValue.Branch != "main" {
		t.Fatalf("syncPayload = %+v, %v", syncValue, err)
	}

	repos, err := decodeJSON[reposPayload](`{"repositories":[{"name":"reference","onDisk":true,"shallow":true,"effectiveHistory":"shallow"}]}`)
	if err != nil {
		t.Fatalf("reposPayload error = %v", err)
	}
	entry, ok := repos.find("reference")
	if !ok || !entry.OnDisk || entry.EffectiveHistory != "shallow" {
		t.Fatalf("repos.find() = %+v, %t", entry, ok)
	}

	tree, err := decodeJSON[treePayload](`{"entries":[{"name":"docs","path":"docs","type":"dir"},{"name":"README.md","path":"README.md","type":"file"}]}`)
	if err != nil {
		t.Fatalf("treePayload error = %v", err)
	}
	if !tree.hasEntry("docs", "dir") || !tree.hasEntry("README.md", "file") {
		t.Fatalf("tree.hasEntry() 未命中：%+v", tree.Entries)
	}

	search, err := decodeJSON[searchPayload](`{"matches":[{"path":"README.md","line":5,"text":"verify-inst-needle"}]}`)
	if err != nil || len(search.Matches) != 1 || search.Matches[0].Path != "README.md" {
		t.Fatalf("searchPayload = %+v, %v", search, err)
	}

	reload, err := decodeJSON[reloadPayload](`{"configReloaded":true,"indexReloaded":true,"repositories":1}`)
	if err != nil || !reload.ConfigReloaded || !reload.IndexReloaded || reload.Repositories != 1 {
		t.Fatalf("reloadPayload = %+v, %v", reload, err)
	}

	status, err := decodeJSON[statusPayload](`{"running":false,"repositoryCount":1,"syncInterval":"6h","configLoadedAt":"2026-01-01T00:00:00Z","indexLoadedAt":"2026-01-01T00:00:00Z"}`)
	if err != nil || status.RepositoryCount != 1 || status.SyncInterval != "6h" || status.Running {
		t.Fatalf("statusPayload = %+v, %v", status, err)
	}

	if _, err := decodeJSON[syncPayload]("不是 JSON"); err == nil {
		t.Fatal("decodeJSON() error = nil，期望解析失败")
	}
}

func TestWriteReferenceFiles(t *testing.T) {
	sourceDir := t.TempDir()
	if err := writeReferenceFiles(sourceDir); err != nil {
		t.Fatalf("writeReferenceFiles() error = %v", err)
	}
	for _, relative := range []string{referenceReadmePath, referenceGuidePath, referenceSourcePath} {
		if _, err := os.Stat(filepath.Join(sourceDir, filepath.FromSlash(relative))); err != nil {
			t.Fatalf("参考仓库缺少 %s：%v", relative, err)
		}
	}
	readme, err := os.ReadFile(filepath.Join(sourceDir, referenceReadmePath))
	if err != nil {
		t.Fatalf("读取 README 失败：%v", err)
	}
	if !strings.Contains(string(readme), referenceNeedle) {
		t.Fatalf("README 缺少关键字 %q", referenceNeedle)
	}
}

func createRepositoryFixture(t *testing.T, root string) {
	t.Helper()
	writeTestFile(t, filepath.Join(root, "fw-app.json"), "{\"id\":\"fixture\"}\n")
	writeTestFile(t, filepath.Join(root, "go.work"), "go 1.25\n")
	writeTestFile(t, filepath.Join(root, "server", "go.mod"), "module example.com/server\n\ngo 1.25\n")
	writeTestFile(t, filepath.Join(root, "cli", "go.mod"), "module example.com/cli\n\ngo 1.25\n")
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录 %s 失败：%v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("写入临时文件 %s 失败：%v", path, err)
	}
}
