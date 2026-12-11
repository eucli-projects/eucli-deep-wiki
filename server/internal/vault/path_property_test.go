package vault

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"eucli-deep-wiki-server/internal/propertytest"
)

const (
	propertyRepoName    = "example"
	propertySafeFile    = "docs/guide.md"
	propertyUnicodeFile = "文档/源码 说明.md"
	propertySentinel    = "TOP-SECRET-OUTSIDE-REPO"
)

// vaultPathFixture 是路径安全测试用的最小仓库：根内放可读文本，根外放一份
// 哨兵文件。任何越界读取都会从哨兵内容上直接暴露出来。
type vaultPathFixture struct {
	vault   *Vault
	repoDir string
}

func newVaultPathFixture(tb testing.TB) *vaultPathFixture {
	tb.Helper()

	root := tb.TempDir()
	repoDir := filepath.Join(root, propertyRepoName)
	propertyWriteFile(tb, repoDir, propertySafeFile, "alpha\nneedle here\n")
	propertyWriteFile(tb, repoDir, propertyUnicodeFile, "中文内容\nneedle 中文\n")
	propertyWriteFile(tb, root, "secret.txt", propertySentinel+"\n")

	v, err := New(root, []string{propertyRepoName}, DefaultLimits())
	if err != nil {
		tb.Fatalf("New() error = %v", err)
	}
	return &vaultPathFixture{vault: v, repoDir: repoDir}
}

func propertyWriteFile(tb testing.TB, dir string, name string, content string) {
	tb.Helper()

	target := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		tb.Fatalf("创建目录 %s: %v", filepath.Dir(target), err)
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		tb.Fatalf("写入文件 %s: %v", target, err)
	}
}

// TestPropertyVaultPathsNeverEscapeRoot 用固定种子驱动路径规整与读取、检索、
// 目录树、文件名查找：越界输入必须被拒绝，任何成功结果都必须落在仓库内。
func TestPropertyVaultPathsNeverEscapeRoot(t *testing.T) {
	t.Parallel()

	fixture := newVaultPathFixture(t)
	rnd := propertytest.Rand(t)
	corpus := propertyHighRiskPaths()

	for iteration := range 160 {
		raw := corpus[iteration%len(corpus)]
		if iteration >= len(corpus) {
			raw = propertyPathVariant(rnd, raw)
		}
		propertyAssertVaultPathSafety(t, fixture, raw)
	}
}

// propertyAssertVaultPathSafety 对同一条请求路径依次驱动规整、读取、目录树、
// 内容检索与文件名查找，并核对全部不变量。
func propertyAssertVaultPathSafety(tb testing.TB, fixture *vaultPathFixture, raw string) {
	tb.Helper()

	escapes := propertyEscapesRepo(raw)
	cleaned, cleanErr := cleanPath(raw)
	if escapes {
		if !errors.Is(cleanErr, ErrInvalidPath) {
			tb.Fatalf("cleanPath(%q) error = %v, want ErrInvalidPath", raw, cleanErr)
		}
	} else if cleanErr != nil {
		tb.Fatalf("cleanPath(%q) error = %v, want 合法相对路径", raw, cleanErr)
	} else {
		propertyAssertContainedPath(tb, fixture.repoDir, cleaned)
	}

	file, fileErr := fixture.vault.File(propertyRepoName, FileOptions{Path: raw})
	if escapes && !errors.Is(fileErr, ErrInvalidPath) {
		tb.Fatalf("File(%q) error = %v, want ErrInvalidPath", raw, fileErr)
	}
	if fileErr == nil {
		propertyAssertContainedPath(tb, fixture.repoDir, file.Path)
		if strings.Contains(string(file.Content), propertySentinel) {
			tb.Fatalf("File(%q) 读到了仓库外的内容", raw)
		}
	}

	tree, treeErr := fixture.vault.Tree(propertyRepoName, TreeOptions{Path: raw})
	if escapes && !errors.Is(treeErr, ErrInvalidPath) {
		tb.Fatalf("Tree(%q) error = %v, want ErrInvalidPath", raw, treeErr)
	}
	if treeErr == nil {
		propertyAssertContainedPath(tb, fixture.repoDir, tree.Path)
		for _, entry := range tree.Entries {
			propertyAssertContainedPath(tb, fixture.repoDir, entry.Path)
		}
	}

	found, findErr := fixture.vault.Find(propertyRepoName, FindOptions{Pattern: "*", Path: raw})
	if escapes && !errors.Is(findErr, ErrInvalidPath) {
		tb.Fatalf("Find(%q) error = %v, want ErrInvalidPath", raw, findErr)
	}
	if findErr == nil {
		for _, entry := range found.Entries {
			propertyAssertContainedPath(tb, fixture.repoDir, entry.Path)
		}
	}

	result, searchErr := fixture.vault.Search(propertyRepoName, SearchOptions{Query: "needle", Path: raw})
	if escapes && !errors.Is(searchErr, ErrInvalidPath) {
		tb.Fatalf("Search(%q) error = %v, want ErrInvalidPath", raw, searchErr)
	}
	if searchErr == nil {
		for _, match := range result.Matches {
			propertyAssertContainedPath(tb, fixture.repoDir, match.Path)
			if strings.Contains(match.Text, propertySentinel) {
				tb.Fatalf("Search(%q) 读到了仓库外的内容", raw)
			}
		}
	}
}

// propertyEscapesRepo 独立判断一条请求路径按服务规整规则是否真的会跳出仓库：
// 先把反斜杠当分隔符、去掉一个前导斜杠，再看结果是否仍是本地相对路径。
func propertyEscapesRepo(raw string) bool {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), `\`, "/")
	normalized = strings.TrimPrefix(normalized, "/")
	if normalized == "" {
		return false
	}

	cleaned := path.Clean(normalized)
	if cleaned == "." {
		return false
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return true
	}
	return !filepath.IsLocal(filepath.FromSlash(cleaned))
}

func propertyAssertContainedPath(tb testing.TB, repoDir string, rel string) {
	tb.Helper()

	if rel == "." {
		return
	}
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		tb.Fatalf("结果路径 %q 不是仓库内的相对路径", rel)
	}

	relative, err := filepath.Rel(repoDir, filepath.Join(repoDir, filepath.FromSlash(rel)))
	if err != nil {
		tb.Fatalf("结果路径 %q 无法相对仓库根解析: %v", rel, err)
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		tb.Fatalf("结果路径 %q 跳出了仓库根 %q", rel, repoDir)
	}
}

func propertyHighRiskPaths() []string {
	return []string{
		"",
		".",
		"..",
		"...",
		"../secret.txt",
		`..\secret.txt`,
		"docs/../../secret.txt",
		"docs/../../../secret.txt",
		"/secret.txt",
		"/etc/passwd",
		`\secret.txt`,
		"//server/share",
		`\\server\share`,
		`C:\Windows\win.ini`,
		"C:/Windows/win.ini",
		"c:secret.txt",
		"C:../secret.txt",
		"docs/\x00.md",
		"\x00",
		"\x00/../secret.txt",
		"docs/guide.md\x00",
		strings.Repeat("../", 64) + "secret.txt",
		strings.Repeat("a/", 2048) + "guide.md",
		strings.Repeat("深", 1024),
		"docs//guide.md",
		"docs/./guide.md",
		"./docs/guide.md",
		"docs/guide.md/",
		"文档/源码 说明.md",
		"docs/guide.md",
		"*.md",
		"[a-z]*.md",
		"a?b",
		"docs/guide.md$",
		"CON",
		"NUL",
		"a.txt:stream",
	}
}

var propertyPathNoise = []string{
	"",
	".",
	"..",
	"/",
	`\`,
	"\x00",
	"中",
	" ",
	"*",
	"?",
	"[",
	"]",
	":",
	"~",
	strings.Repeat("x", 64),
}

func propertyPathVariant(rnd *rand.Rand, base string) string {
	if rnd.IntN(2) == 0 {
		return base
	}
	return base + propertyPathNoise[rnd.IntN(len(propertyPathNoise))]
}

// TestPropertyVaultAcceptsUnicodePaths 守住「合法路径不误杀」：中文、空格与
// 普通特殊符号组成的相对路径必须能被读取、展开、检索与按名查找。
func TestPropertyVaultAcceptsUnicodePaths(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	repoDir := filepath.Join(root, propertyRepoName)
	rnd := propertytest.Rand(t)

	samples := make([]propertyUnicodeSample, 0, 24)
	for index := range 24 {
		dir := propertyUnicodeDirs[rnd.IntN(len(propertyUnicodeDirs))]
		leaf := propertyUnicodeLeaves[rnd.IntN(len(propertyUnicodeLeaves))]
		rel := fmt.Sprintf("%s/%02d %s.md", dir, index, leaf)
		marker := fmt.Sprintf("needle-%02d-unique", index)
		body := fmt.Sprintf("标题 %02d\n%s\n", index, marker)
		propertyWriteFile(t, repoDir, rel, body)
		samples = append(samples, propertyUnicodeSample{rel: rel, body: body, marker: marker})
	}

	v, err := New(root, []string{propertyRepoName}, DefaultLimits())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	for _, item := range samples {
		cleaned, err := cleanPath(item.rel)
		if err != nil {
			t.Fatalf("cleanPath(%q) error = %v, want 合法路径", item.rel, err)
		}
		if cleaned != item.rel {
			t.Fatalf("cleanPath(%q) = %q, want 原样保留", item.rel, cleaned)
		}

		file, err := v.File(propertyRepoName, FileOptions{Path: item.rel})
		if err != nil {
			t.Fatalf("File(%q) error = %v", item.rel, err)
		}
		if string(file.Content) != item.body {
			t.Fatalf("File(%q) 内容 = %q, want %q", item.rel, string(file.Content), item.body)
		}

		parent := path.Dir(item.rel)
		tree, err := v.Tree(propertyRepoName, TreeOptions{Path: parent, Depth: 1})
		if err != nil {
			t.Fatalf("Tree(%q) error = %v", parent, err)
		}
		if !propertyTreeHasPath(tree, item.rel) {
			t.Fatalf("Tree(%q) 没有列出 %q: %#v", parent, item.rel, tree.Entries)
		}

		found, err := v.Find(propertyRepoName, FindOptions{Pattern: path.Base(item.rel), Path: parent, Limit: 1})
		if err != nil {
			t.Fatalf("Find(%q) error = %v", item.rel, err)
		}
		if len(found.Entries) != 1 || found.Entries[0].Path != item.rel {
			t.Fatalf("Find(%q) = %#v, want 唯一命中", item.rel, found.Entries)
		}

		result, err := v.Search(propertyRepoName, SearchOptions{Query: item.marker, Limit: 4})
		if err != nil {
			t.Fatalf("Search(%q) error = %v", item.rel, err)
		}
		if len(result.Matches) != 1 || result.Matches[0].Path != item.rel {
			t.Fatalf("Search(%q) = %#v, want 唯一命中", item.rel, result.Matches)
		}
	}
}

// propertyUnicodeSample 是一份中文/空格/特殊符号路径的读取预期。
type propertyUnicodeSample struct {
	rel    string
	body   string
	marker string
}

func propertyTreeHasPath(tree Tree, rel string) bool {
	for _, entry := range tree.Entries {
		if entry.Path == rel {
			return true
		}
	}
	return false
}

var propertyUnicodeDirs = []string{
	"文档",
	"源码 说明",
	"设计-草案",
	"数据_集",
	"发布@2026",
	"资料（终稿）",
	"notes 与 docs",
}

var propertyUnicodeLeaves = []string{
	"说明",
	"索引 页",
	"接口-契约",
	"配置_样例",
	"变更#记录",
	"路线图（草稿）",
	"README 副本",
}
