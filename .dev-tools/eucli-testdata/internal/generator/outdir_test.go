package generator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveOutDirRejectsEmpty(t *testing.T) {
	for _, value := range []string{"", "   ", "\t"} {
		if _, err := resolveOutDir(value); err == nil {
			t.Fatalf("resolveOutDir(%q) error = nil，期望错误", value)
		}
	}
}

func TestResolveOutDirRejectsVolumeRoot(t *testing.T) {
	volume := filepath.VolumeName(t.TempDir())
	root := volume + string(os.PathSeparator)
	if _, err := resolveOutDir(root); err == nil {
		t.Fatalf("resolveOutDir(%q) error = nil，期望磁盘根目录错误", root)
	}
}

func TestRejectProtectedPathSystemDirectories(t *testing.T) {
	base := t.TempDir()
	systemDir := filepath.Join(base, "system")
	if err := os.MkdirAll(systemDir, 0o755); err != nil {
		t.Fatalf("创建系统目录夹具失败：%v", err)
	}

	if err := rejectProtectedPath(systemDir, []string{systemDir}); err == nil {
		t.Fatal("系统目录本身未被拒绝")
	}
	nested := filepath.Join(systemDir, "nested")
	if err := rejectProtectedPath(nested, []string{systemDir}); err == nil {
		t.Fatal("系统目录子路径未被拒绝")
	}
	allowed := filepath.Join(base, "allowed")
	if err := rejectProtectedPath(allowed, []string{systemDir}); err != nil {
		t.Fatalf("合法路径被误拒：%v", err)
	}
}

func TestInsideSourceTree(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, sourceTreeMarker), []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("写入源码树标记失败：%v", err)
	}
	if !insideSourceTree(root) {
		t.Fatal("源码树根目录未被识别")
	}
	if !insideSourceTree(filepath.Join(root, "nested", "target")) {
		t.Fatal("源码树内部路径未被识别")
	}
	sibling := t.TempDir()
	if insideSourceTree(sibling) {
		t.Fatal("无关目录被误判为源码树内部")
	}
}

func TestResolveOutDirAllowsExternal(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "generated")
	resolved, err := resolveOutDir(target)
	if err != nil {
		t.Fatalf("resolveOutDir() error = %v", err)
	}
	expectedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatalf("解析临时目录真实路径失败：%v", err)
	}
	expected, err := filepath.Abs(filepath.Join(expectedBase, "generated"))
	if err != nil {
		t.Fatalf("解析期望路径失败：%v", err)
	}
	if !strings.EqualFold(filepath.Clean(resolved), filepath.Clean(expected)) {
		t.Fatalf("resolveOutDir() = %q，期望 %q", resolved, expected)
	}
}
