package generator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"devtools/common/testdataspec"
)

const testSeed = int64(20261211)

func TestFreshGenerateMinimalContract(t *testing.T) {
	requireGit(t)
	target := filepath.Join(t.TempDir(), "minimal")
	result := runGenerate(t, Request{
		OutDir: target,
		Preset: testdataspec.PresetMinimal,
		Seed:   testSeed,
		Count:  testdataspec.DefaultCount,
	})
	if result.Mode != ModeFresh {
		t.Fatalf("mode = %q，期望 %q", result.Mode, ModeFresh)
	}
	if strings.Join(result.Topics, ",") != testdataspec.TopicBasicRepo {
		t.Fatalf("topics = %v", result.Topics)
	}

	marker := readJSON[markerDocument](t, filepath.Join(target, testdataspec.MarkerFileName))
	if marker.Tool != testdataspec.ToolName || marker.Schema != testdataspec.MarkerSchema || marker.Seed != testSeed {
		t.Fatalf("标记文件不正确：%+v", marker)
	}

	profile := readJSON[profileDocument](t, filepath.Join(target, testdataspec.DataDirName, testdataspec.ProfileFileName))
	if profile.Port != testdataspec.BaselinePort {
		t.Fatalf("画像端口 = %d，期望 %d", profile.Port, testdataspec.BaselinePort)
	}
	assertAPIKey(t, profile.Key, testSeed)

	config := readJSON[baselineConfig](t, filepath.Join(target, testdataspec.ConfigFileName))
	if config.DataRoot != testdataspec.DataDirName {
		t.Fatalf("dataRoot = %q", config.DataRoot)
	}
	if config.HTTPAddress != "127.0.0.1:19997" {
		t.Fatalf("httpAddress = %q", config.HTTPAddress)
	}
	if len(config.APIKeys) != 1 || config.APIKeys[0] != profile.Key {
		t.Fatalf("配置钥匙与画像不一致：%v / %q", config.APIKeys, profile.Key)
	}
	if config.DefaultHistory != "shallow" || config.MaxParallelSyncs != 1 {
		t.Fatalf("配置取值不正确：%+v", config)
	}

	client := readJSON[clientConfigDocument](t, filepath.Join(target, testdataspec.ClientConfigFileName))
	if client.Server != "http://127.0.0.1:19997" || client.APIKey != profile.Key {
		t.Fatalf("命令行参考配置不正确：%+v", client)
	}

	indexPayload, err := os.ReadFile(filepath.Join(target, testdataspec.DataDirName, testdataspec.RepositoryIndexFileName))
	if err != nil {
		t.Fatalf("读取仓库索引失败：%v", err)
	}
	if !strings.Contains(string(indexPayload), `"repositories": []`) {
		t.Fatalf("仓库索引不是空清单：%s", indexPayload)
	}

	repositoryDir := filepath.Join(target, testdataspec.DataDirName, testdataspec.RepositoryDirName)
	if info, err := os.Stat(repositoryDir); err != nil || !info.IsDir() {
		t.Fatalf("数据根布局缺少 repository 目录：%v", err)
	}

	basicRepo := filepath.Join(target, testdataspec.TopicBasicRepo)
	if got := gitOutput(t, basicRepo, "rev-parse", "--abbrev-ref", "HEAD"); got != testdataspec.GitBranch {
		t.Fatalf("分支 = %q", got)
	}
	if got := gitOutput(t, basicRepo, "rev-list", "--count", "HEAD"); got != "2" {
		t.Fatalf("basic-repo 提交数 = %q，期望 2", got)
	}
}

func TestAPIKeyDerivationIsStableAndSeedScoped(t *testing.T) {
	first := deriveAPIKey(testSeed)
	second := deriveAPIKey(testSeed)
	other := deriveAPIKey(testSeed + 1)
	if first != second {
		t.Fatal("同一颗种子得到的钥匙不一致")
	}
	if first == other {
		t.Fatal("不同种子得到了同一把钥匙")
	}
	assertAPIKey(t, first, testSeed)
}

func TestGenerateIsDeterministic(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	left := filepath.Join(root, "left")
	right := filepath.Join(root, "right")
	request := Request{Preset: testdataspec.PresetShowcase, Seed: testSeed, Count: testdataspec.DefaultCount}
	request.OutDir = left
	runGenerate(t, request)
	request.OutDir = right
	runGenerate(t, request)

	leftFiles := collectFileHashes(t, left)
	rightFiles := collectFileHashes(t, right)
	if diff := compareMaps(leftFiles, rightFiles); diff != "" {
		t.Fatalf("同参数两次生成的文件不一致：\n%s", diff)
	}
	leftHeads := collectGitHeads(t, left)
	rightHeads := collectGitHeads(t, right)
	if diff := compareMaps(leftHeads, rightHeads); diff != "" {
		t.Fatalf("同参数两次生成的提交历史不一致：\n%s", diff)
	}
	if len(leftHeads) == 0 {
		t.Fatal("没有发现任何生成仓库")
	}
}

func TestAppendPreservesAndDeduplicates(t *testing.T) {
	requireGit(t)
	target := filepath.Join(t.TempDir(), "showcase")
	runGenerate(t, Request{OutDir: target, Preset: testdataspec.PresetShowcase, Seed: testSeed, Count: testdataspec.DefaultCount})

	beforeFiles := collectFileHashes(t, target)
	beforeHeads := collectGitHeads(t, target)
	beforeMarker := readJSON[markerDocument](t, filepath.Join(target, testdataspec.MarkerFileName))

	runGenerate(t, Request{OutDir: target, Topics: []string{testdataspec.TopicMultiLangRepo}, Seed: testSeed, Count: testdataspec.DefaultCount, Append: true})
	appended := filepath.Join(target, testdataspec.TopicMultiLangRepo+"-2")
	if _, err := os.Stat(appended); err != nil {
		t.Fatalf("追加后缺少带防重后缀的目录：%v", err)
	}
	if got := gitOutput(t, appended, "rev-list", "--count", "HEAD"); got != "2" {
		t.Fatalf("追加仓库提交数 = %q，期望 2", got)
	}

	afterFiles := collectFileHashes(t, target)
	for relative, digest := range beforeFiles {
		if afterFiles[relative] != digest {
			t.Fatalf("追加覆盖了既有文件 %s", relative)
		}
	}
	for relative := range afterFiles {
		if _, existed := beforeFiles[relative]; existed {
			continue
		}
		if !strings.HasPrefix(relative, testdataspec.TopicMultiLangRepo+"-2/") {
			t.Fatalf("追加把文件写到了意外位置：%s", relative)
		}
	}
	afterHeads := collectGitHeads(t, target)
	for relative, head := range beforeHeads {
		if afterHeads[relative] != head {
			t.Fatalf("追加改动了既有仓库 %s 的提交历史", relative)
		}
	}
	if readJSON[markerDocument](t, filepath.Join(target, testdataspec.MarkerFileName)) != beforeMarker {
		t.Fatal("追加模式不应改写标记文件")
	}
}

func TestAppendNewTopicAndSecondBatch(t *testing.T) {
	requireGit(t)
	target := filepath.Join(t.TempDir(), "managed")
	runGenerate(t, Request{OutDir: target, Preset: testdataspec.PresetMinimal, Seed: testSeed, Count: testdataspec.DefaultCount})

	runGenerate(t, Request{OutDir: target, Topics: []string{testdataspec.TopicBulkRandom}, Seed: testSeed, Count: 2, Append: true})
	firstBatch := filepath.Join(target, testdataspec.TopicBulkRandom)
	if _, err := os.Stat(filepath.Join(firstBatch, testdataspec.BulkRepoName(0))); err != nil {
		t.Fatalf("首批随机仓库缺少 %s：%v", testdataspec.BulkRepoName(0), err)
	}
	if _, err := os.Stat(filepath.Join(firstBatch, testdataspec.BulkRepoName(1))); err != nil {
		t.Fatalf("首批随机仓库缺少 %s：%v", testdataspec.BulkRepoName(1), err)
	}
	if _, err := os.Stat(filepath.Join(firstBatch, testdataspec.BulkRepoName(2))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("随机仓库数量超过 -count=2：%v", err)
	}

	runGenerate(t, Request{OutDir: target, Topics: []string{testdataspec.TopicBulkRandom}, Seed: testSeed, Count: 2, Append: true})
	secondBatch := filepath.Join(target, testdataspec.TopicBulkRandom+"-2")
	if _, err := os.Stat(secondBatch); err != nil {
		t.Fatalf("第二批缺少防重后缀目录：%v", err)
	}

	firstReadme, err := os.ReadFile(filepath.Join(firstBatch, testdataspec.BulkRepoName(0), "README.md"))
	if err != nil {
		t.Fatalf("读取首批 README 失败：%v", err)
	}
	secondReadme, err := os.ReadFile(filepath.Join(secondBatch, testdataspec.BulkRepoName(0), "README.md"))
	if err != nil {
		t.Fatalf("读取第二批 README 失败：%v", err)
	}
	if string(firstReadme) == string(secondReadme) {
		t.Fatal("不同批次生成了完全相同的随机仓库内容")
	}
}

func TestResetOnlyTouchesMarkerDirectory(t *testing.T) {
	requireGit(t)
	foreign := filepath.Join(t.TempDir(), "foreign")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatalf("创建陌生目录失败：%v", err)
	}
	foreignFile := filepath.Join(foreign, "keep.txt")
	if err := os.WriteFile(foreignFile, []byte("keep\n"), 0o644); err != nil {
		t.Fatalf("写入陌生目录文件失败：%v", err)
	}
	if _, err := Generate(context.Background(), Request{
		OutDir: foreign,
		Reset:  true,
		Preset: testdataspec.PresetMinimal,
		Seed:   testSeed,
		Count:  testdataspec.DefaultCount,
	}); err == nil {
		t.Fatal("重置陌生目录未被拒绝")
	}
	if _, err := os.Stat(foreignFile); err != nil {
		t.Fatalf("陌生目录内容被破坏：%v", err)
	}

	managed := filepath.Join(t.TempDir(), "managed")
	runGenerate(t, Request{OutDir: managed, Preset: testdataspec.PresetShowcase, Seed: testSeed, Count: testdataspec.DefaultCount})
	stray := filepath.Join(managed, "stray.txt")
	if err := os.WriteFile(stray, []byte("stray\n"), 0o644); err != nil {
		t.Fatalf("写入遗留文件失败：%v", err)
	}

	newSeed := testSeed + 7
	runGenerate(t, Request{OutDir: managed, Reset: true, Preset: testdataspec.PresetMinimal, Seed: newSeed, Count: testdataspec.DefaultCount})
	if _, err := os.Stat(stray); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("重置没有清掉遗留文件：%v", err)
	}
	if _, err := os.Stat(filepath.Join(managed, testdataspec.TopicMultiLangRepo)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("重置后仍残留旧主题目录：%v", err)
	}
	if _, err := os.Stat(filepath.Join(managed, testdataspec.TopicBasicRepo)); err != nil {
		t.Fatalf("重置后缺少新主题目录：%v", err)
	}
	marker := readJSON[markerDocument](t, filepath.Join(managed, testdataspec.MarkerFileName))
	if marker.Seed != newSeed {
		t.Fatalf("重置后标记种子 = %d，期望 %d", marker.Seed, newSeed)
	}
	profile := readJSON[profileDocument](t, filepath.Join(managed, testdataspec.DataDirName, testdataspec.ProfileFileName))
	assertAPIKey(t, profile.Key, newSeed)
}

func TestGenerateRejectsInvalidRequests(t *testing.T) {
	base := t.TempDir()
	occupied := filepath.Join(base, "occupied")
	runGenerate(t, Request{OutDir: occupied, Preset: testdataspec.PresetMinimal, Seed: testSeed, Count: testdataspec.DefaultCount})

	nonEmpty := filepath.Join(base, "non-empty")
	if err := os.MkdirAll(nonEmpty, 0o755); err != nil {
		t.Fatalf("创建非空目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(nonEmpty, "file.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatalf("写入文件失败：%v", err)
	}

	existingFile := filepath.Join(base, "file")
	if err := os.WriteFile(existingFile, []byte("x\n"), 0o644); err != nil {
		t.Fatalf("写入普通文件失败：%v", err)
	}

	tests := []struct {
		name    string
		request Request
	}{
		{name: "缺少目标目录", request: Request{Seed: testSeed, Count: 1}},
		{name: "数量非正", request: Request{OutDir: filepath.Join(base, "count"), Seed: testSeed, Count: 0}},
		{name: "追加与重置不能同时使用", request: Request{OutDir: occupied, Append: true, Reset: true, Seed: testSeed, Count: 1}},
		{name: "全新铺底拒绝非空无标记目录", request: Request{OutDir: nonEmpty, Seed: testSeed, Count: 1}},
		{name: "全新铺底拒绝已标记目录", request: Request{OutDir: occupied, Seed: testSeed, Count: 1}},
		{name: "追加拒绝无标记目录", request: Request{OutDir: nonEmpty, Append: true, Seed: testSeed, Count: 1}},
		{name: "目标已是普通文件", request: Request{OutDir: existingFile, Seed: testSeed, Count: 1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Generate(context.Background(), test.request); err == nil {
				t.Fatal("Generate() error = nil，期望错误")
			}
		})
	}
}

func TestMultiLangRepositoryContract(t *testing.T) {
	requireGit(t)
	target := filepath.Join(t.TempDir(), "multi")
	runGenerate(t, Request{OutDir: target, Topics: []string{testdataspec.TopicMultiLangRepo}, Seed: testSeed, Count: testdataspec.DefaultCount})
	repositoryDir := filepath.Join(target, testdataspec.TopicMultiLangRepo)

	tree := gitOutput(t, repositoryDir, "-c", "core.quotepath=false", "ls-tree", "-r", "--name-only", "HEAD")
	for _, relative := range []string{
		testdataspec.MultiLangReadmePath,
		testdataspec.MultiLangChinesePath,
		testdataspec.MultiLangSpacesPath,
		"src/main.go",
		"rust/src/lib.rs",
		"web/app.ts",
		"assets/sample.bin",
	} {
		if !strings.Contains(tree, relative) {
			t.Fatalf("仓库树缺少 %s：\n%s", relative, tree)
		}
	}

	readme := readFile(t, filepath.Join(repositoryDir, testdataspec.MultiLangReadmePath))
	for _, fragment := range []string{"multi-lang-repo", testdataspec.MultiLangChineseNeedle, "~~~go"} {
		if !strings.Contains(readme, fragment) {
			t.Fatalf("README 缺少 %q", fragment)
		}
	}
	chinese := readFile(t, filepath.Join(repositoryDir, filepath.FromSlash(testdataspec.MultiLangChinesePath)))
	if !strings.Contains(chinese, testdataspec.MultiLangChineseNeedle) {
		t.Fatal("中文说明缺少中文检索关键字")
	}
	spaces := readFile(t, filepath.Join(repositoryDir, filepath.FromSlash(testdataspec.MultiLangSpacesPath)))
	if !strings.Contains(spaces, testdataspec.MultiLangSymbolNeedle) {
		t.Fatal("含空格路径的说明缺少特殊符号关键字")
	}
	binary := readFileBytes(t, filepath.Join(repositoryDir, "assets", "sample.bin"))
	if !strings.Contains(string(binary), "eucli-testdata binary sample") || !containsZeroByte(binary) {
		t.Fatal("二进制占位内容不正确")
	}
	if got := gitOutput(t, repositoryDir, "rev-list", "--count", "HEAD"); got != "2" {
		t.Fatalf("multi-lang-repo 提交数 = %q，期望 2", got)
	}
}

func TestBulkRandomCountAndDeterminism(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	request := Request{Topics: []string{testdataspec.TopicBulkRandom}, Seed: testSeed, Count: 2}
	request.OutDir = filepath.Join(root, "left")
	runGenerate(t, request)
	request.OutDir = filepath.Join(root, "right")
	runGenerate(t, request)

	leftBatch := filepath.Join(root, "left", testdataspec.TopicBulkRandom)
	entries, err := os.ReadDir(leftBatch)
	if err != nil {
		t.Fatalf("读取随机仓库批次失败：%v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("随机仓库数 = %d，期望 2", len(entries))
	}
	for index := 0; index < 2; index++ {
		repositoryDir := filepath.Join(leftBatch, testdataspec.BulkRepoName(index))
		if got := gitOutput(t, repositoryDir, "rev-parse", "--abbrev-ref", "HEAD"); got != testdataspec.GitBranch {
			t.Fatalf("%s 分支 = %q", testdataspec.BulkRepoName(index), got)
		}
	}

	leftFiles := collectFileHashes(t, filepath.Join(root, "left"))
	rightFiles := collectFileHashes(t, filepath.Join(root, "right"))
	first := collectRelative(leftFiles, testdataspec.TopicBulkRandom+"/")
	second := collectRelative(rightFiles, testdataspec.TopicBulkRandom+"/")
	if diff := compareMaps(first, second); diff != "" {
		t.Fatalf("同种子随机仓库不一致：\n%s", diff)
	}

	runGenerate(t, Request{OutDir: filepath.Join(root, "left"), Topics: []string{testdataspec.TopicBulkRandom}, Seed: testSeed, Count: 2, Append: true})
	secondBatch := filepath.Join(root, "left", testdataspec.TopicBulkRandom+"-2")
	if _, err := os.Stat(secondBatch); err != nil {
		t.Fatalf("追加批次没有落在防重后缀目录：%v", err)
	}
}

func TestCorruptSamplesAreFrozenInvalid(t *testing.T) {
	target := filepath.Join(t.TempDir(), "corrupt")
	runGenerate(t, Request{OutDir: target, Topics: []string{testdataspec.TopicCorruptConfig}, Seed: testSeed, Count: testdataspec.DefaultCount})
	directory := filepath.Join(target, testdataspec.TopicCorruptConfig)

	invalidPort := readFile(t, filepath.Join(directory, testdataspec.CorruptInvalidPortFile))
	if !strings.Contains(invalidPort, "70000") {
		t.Fatal("非法端口样本没有保留越界端口")
	}
	if !json.Valid([]byte(invalidPort)) {
		t.Fatal("非法端口样本应当是合法 JSON，只让端口越界")
	}

	truncated := readFile(t, filepath.Join(directory, testdataspec.CorruptTruncatedFile))
	if json.Valid([]byte(truncated)) {
		t.Fatal("截断样本不应是合法 JSON")
	}

	blankKey := readFile(t, filepath.Join(directory, testdataspec.CorruptBlankKeyFile))
	var blankDocument struct {
		APIKeys []string `json:"apiKeys"`
	}
	if err := json.Unmarshal([]byte(blankKey), &blankDocument); err != nil {
		t.Fatalf("空白钥匙样本不是合法 JSON：%v", err)
	}
	if len(blankDocument.APIKeys) != 1 || strings.TrimSpace(blankDocument.APIKeys[0]) != "" || blankDocument.APIKeys[0] == "" {
		t.Fatalf("空白钥匙样本不正确：%+v", blankDocument.APIKeys)
	}

	profilePath := filepath.Join(directory, testdataspec.CorruptProfileDir, testdataspec.DataDirName, testdataspec.ProfileFileName)
	profile := readJSON[profileDocument](t, profilePath)
	if strings.TrimSpace(profile.Key) != "" || profile.Key == "" {
		t.Fatalf("空白画像钥匙样本不正确：%q", profile.Key)
	}
	if _, err := os.Stat(filepath.Join(directory, "README.md")); err != nil {
		t.Fatalf("异常样本目录缺少说明：%v", err)
	}
}

func TestInvalidMarkerIsRejected(t *testing.T) {
	target := filepath.Join(t.TempDir(), "marked")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatalf("创建目录失败：%v", err)
	}
	marker := []byte(`{"tool":"other-tool","schema":1,"seed":1}` + "\n")
	if err := os.WriteFile(filepath.Join(target, testdataspec.MarkerFileName), marker, 0o644); err != nil {
		t.Fatalf("写入标记失败：%v", err)
	}
	if _, err := Generate(context.Background(), Request{OutDir: target, Seed: testSeed, Count: 1}); err == nil {
		t.Fatal("不受支持的标记未被拒绝")
	}
}

// runGenerate 执行一次生成并断言成功。
func runGenerate(t *testing.T, request Request) Result {
	t.Helper()
	result, err := Generate(context.Background(), request)
	if err != nil {
		t.Fatalf("Generate(%+v) error = %v", request, err)
	}
	return result
}

// requireGit 在 PATH 缺少 git 时跳过需要真实仓库的用例。
func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("PATH 中缺少 git，跳过需要真实仓库的用例")
	}
}

// assertAPIKey 断言钥匙是种子派生出的 64 位小写十六进制串。
func assertAPIKey(t *testing.T, key string, seed int64) {
	t.Helper()
	if key != deriveAPIKey(seed) {
		t.Fatalf("钥匙不是由种子 %d 派生：%q", seed, key)
	}
	if len(key) != testdataspec.APIKeyHexLength {
		t.Fatalf("钥匙长度 = %d，期望 %d", len(key), testdataspec.APIKeyHexLength)
	}
	if strings.ToLower(key) != key {
		t.Fatalf("钥匙不是小写：%q", key)
	}
	if _, err := hex.DecodeString(key); err != nil {
		t.Fatalf("钥匙不是合法十六进制：%v", err)
	}
}

// readJSON 读取并解析一份 JSON 文件。
func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	var document T
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatalf("解析 %s 失败：%v", path, err)
	}
	return document
}

// readFile 读取文本文件。
func readFile(t *testing.T, path string) string {
	t.Helper()
	return string(readFileBytes(t, path))
}

// readFileBytes 读取二进制文件。
func readFileBytes(t *testing.T, path string) []byte {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取 %s 失败：%v", path, err)
	}
	return payload
}

// containsZeroByte 判断内容里是否出现 NUL 字节。
func containsZeroByte(payload []byte) bool {
	for _, value := range payload {
		if value == 0 {
			return true
		}
	}
	return false
}

// gitOutput 执行一条只读 git 命令并返回去空白输出。
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	output, err := command.Output()
	if err != nil {
		t.Fatalf("git %s 失败：%v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(output))
}

// collectFileHashes 汇总目录内全部非 .git 文件的相对路径与内容摘要。
func collectFileHashes(t *testing.T, root string) map[string]string {
	t.Helper()
	hashes := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(payload)
		hashes[filepath.ToSlash(relative)] = hex.EncodeToString(digest[:])
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败：%v", root, err)
	}
	return hashes
}

// collectGitHeads 汇总目录内每个仓库的 HEAD 提交。
func collectGitHeads(t *testing.T, root string) map[string]string {
	t.Helper()
	heads := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			return nil
		}
		if entry.Name() == ".git" {
			return filepath.SkipDir
		}
		gitDir := filepath.Join(path, ".git")
		if info, err := os.Stat(gitDir); err == nil && info.IsDir() {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			heads[filepath.ToSlash(relative)] = gitOutput(t, path, "rev-parse", "HEAD")
			return filepath.SkipDir
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 %s 失败：%v", root, err)
	}
	return heads
}

// collectRelative 从摘要集合里挑出指定前缀的条目，并去掉前缀。
func collectRelative(hashes map[string]string, prefix string) map[string]string {
	selected := make(map[string]string)
	for relative, digest := range hashes {
		if strings.HasPrefix(relative, prefix) {
			selected[strings.TrimPrefix(relative, prefix)] = digest
		}
	}
	return selected
}

// compareMaps 比较两份摘要；一致时返回空串，否则列出差异。
func compareMaps(left map[string]string, right map[string]string) string {
	keys := make([]string, 0, len(left)+len(right))
	seen := make(map[string]struct{}, len(left)+len(right))
	for key := range left {
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	for key := range right {
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	var builder strings.Builder
	for _, key := range keys {
		leftValue, leftOK := left[key]
		rightValue, rightOK := right[key]
		if leftOK && rightOK && leftValue == rightValue {
			continue
		}
		_, _ = builder.WriteString(key)
		_, _ = builder.WriteString("：")
		_, _ = builder.WriteString(leftValue)
		_, _ = builder.WriteString(" / ")
		_, _ = builder.WriteString(rightValue)
		if !leftOK {
			_, _ = builder.WriteString("（仅右侧存在）")
		}
		if !rightOK {
			_, _ = builder.WriteString("（仅左侧存在）")
		}
		_, _ = builder.WriteString("\n")
	}
	return strings.TrimSpace(builder.String())
}
