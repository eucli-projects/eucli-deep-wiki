package generator

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// sourceTreeMarker 是识别本应用源码树的唯一文件；
// 目标目录无论是否已存在，只要落在带它的目录之下就拒绝。
const sourceTreeMarker = "fw-app.json"

// resolveOutDir 把 -out 规范化成绝对路径，并拒绝一切受保护目标。
//
// 防线覆盖：空路径、磁盘根目录、系统目录及其子目录、本应用源码树内部。
// 任一命中都立即报错，绝不静默回退到任何默认目录。
func resolveOutDir(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", errors.New("必须通过 -out 显式指定生成目标目录")
	}
	absolute, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("解析目标目录 %q 失败：%w", trimmed, err)
	}
	resolved, err := resolveExistingAncestor(absolute)
	if err != nil {
		return "", err
	}
	if err := rejectProtectedPath(resolved, systemDirectories()); err != nil {
		return "", err
	}
	return resolved, nil
}

// resolveExistingAncestor 在目标尚未创建时也对已存在的祖先做一次符号链接解析，
// 避免借软链接把写入引到受保护目录。
func resolveExistingAncestor(path string) (string, error) {
	missing := make([]string, 0)
	current := path
	for {
		_, statErr := os.Lstat(current)
		if statErr == nil {
			resolved, evalErr := filepath.EvalSymlinks(current)
			if evalErr != nil {
				return "", fmt.Errorf("解析目标目录真实路径 %s 失败：%w", current, evalErr)
			}
			for index := len(missing) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, missing[index])
			}
			return resolved, nil
		}
		if !errors.Is(statErr, os.ErrNotExist) {
			return "", fmt.Errorf("检查目标路径 %s 失败：%w", current, statErr)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return path, nil
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}

// rejectProtectedPath 判断目标是否落在磁盘根、系统目录或本应用源码树内。
func rejectProtectedPath(absolute string, systemDirs []string) error {
	volumeRoot := filepath.VolumeName(absolute) + string(os.PathSeparator)
	if samePath(absolute, volumeRoot) {
		return fmt.Errorf("目标目录 %s 是磁盘根目录，拒绝写入", absolute)
	}
	for _, directory := range systemDirs {
		if samePath(absolute, directory) || isWithinDir(directory, absolute) {
			return fmt.Errorf("目标目录 %s 位于系统目录 %s 内，拒绝写入", absolute, directory)
		}
	}
	if insideSourceTree(absolute) {
		return fmt.Errorf("目标目录 %s 位于仓库源码树内部，拒绝写入", absolute)
	}
	return nil
}

// systemDirectories 返回当前平台的受保护系统目录，未设置的项自动忽略。
func systemDirectories() []string {
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = []string{
			os.Getenv("SystemRoot"),
			os.Getenv("ProgramFiles"),
			os.Getenv("ProgramFiles(x86)"),
			os.Getenv("ProgramData"),
		}
	} else {
		// 根目录 "/" 本身由 rejectProtectedPath 的 volumeRoot 规则拒绝；
		// 不能放入 systemDirectories，否则 "/" 下所有合法路径（含 /tmp）都会被误判为落入系统目录。
		candidates = []string{"/etc", "/usr", "/bin", "/sbin", "/boot", "/dev", "/proc", "/sys"}
	}

	seen := make(map[string]struct{}, len(candidates))
	directories := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		trimmed := strings.TrimSpace(candidate)
		if trimmed == "" {
			continue
		}
		cleaned := filepath.Clean(trimmed)
		if !filepath.IsAbs(cleaned) {
			continue
		}
		key := comparablePath(cleaned)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		directories = append(directories, cleaned)
	}
	return directories
}

// insideSourceTree 沿祖先链查找本应用源码树标记。
func insideSourceTree(absolute string) bool {
	current := absolute
	for {
		marker := filepath.Join(current, sourceTreeMarker)
		if info, err := os.Stat(marker); err == nil && !info.IsDir() {
			return true
		}
		parent := filepath.Dir(current)
		if parent == current {
			return false
		}
		current = parent
	}
}

// samePath 以平台语义比较两个路径是否指向同一处。
func samePath(left string, right string) bool {
	return comparablePath(filepath.Clean(left)) == comparablePath(filepath.Clean(right))
}

// comparablePath 在大小写不敏感的平台统一成可比较的形式。
func comparablePath(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// isWithinDir 判断 target 是否位于 base 之下（不含 base 本身）。
func isWithinDir(base string, target string) bool {
	relative, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if relative == "." {
		return false
	}
	return relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
