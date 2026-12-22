// Package localinst 提供零外部依赖的仓内隔离实例启动、端口探测、构建产物管理与零污染校验。
//
// 仅依赖 Go 标准库，支持 Linux 与 Windows 双端直接运行，供本机调试与云端 CI 共用。
package localinst

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Binaries 是两侧真实可执行文件的位置。
type Binaries struct {
	Server string
	Client string
}

type buildSpec struct {
	moduleDir string
	pkg       string
	output    string
}

// BuildBinaries 在 outputDir 内用 GOWORK=off 分别编译服务端与命令行。
//
// 两个模块各自独立构建，同时复证「双侧零共享」：任何一侧引用另一侧或工作区都会直接失败。
func BuildBinaries(ctx context.Context, repoRoot string, outputDir string) (Binaries, error) {
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		return Binaries{}, fmt.Errorf("解析仓库根目录失败：%w", err)
	}
	dir, err := filepath.Abs(outputDir)
	if err != nil {
		return Binaries{}, fmt.Errorf("解析产物目录失败：%w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Binaries{}, fmt.Errorf("创建产物目录 %s 失败：%w", dir, err)
	}

	specs := buildSpecs(root, dir)
	for _, spec := range specs {
		if err := compile(ctx, spec); err != nil {
			return Binaries{}, err
		}
	}
	return Binaries{Server: specs[0].output, Client: specs[1].output}, nil
}

func buildSpecs(repoRoot string, outputDir string) []buildSpec {
	return []buildSpec{
		{
			moduleDir: filepath.Join(repoRoot, "server"),
			pkg:       "./cmd/eucli-deep-wiki-server",
			output:    filepath.Join(outputDir, ExecutableName("eucli-deep-wiki-server")),
		},
		{
			moduleDir: filepath.Join(repoRoot, "cli"),
			pkg:       "./cmd/eucli-dw",
			output:    filepath.Join(outputDir, ExecutableName("eucli-dw")),
		},
	}
}

// ExecutableName 按当前平台补上可执行文件扩展名。
func ExecutableName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func compile(ctx context.Context, spec buildSpec) error {
	info, err := os.Stat(filepath.Join(spec.moduleDir, "go.mod"))
	if err != nil {
		return fmt.Errorf("模块目录 %s 缺少 go.mod：%w", spec.moduleDir, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s 必须是文件", filepath.Join(spec.moduleDir, "go.mod"))
	}

	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", spec.output, spec.pkg)
	command.Dir = spec.moduleDir
	command.Env = goworkOffEnv(os.Environ())
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("在 GOWORK=off 下编译 %s 失败：%w\n%s", spec.moduleDir, err, strings.TrimSpace(string(output)))
	}
	return nil
}

func goworkOffEnv(base []string) []string {
	env := make([]string, 0, len(base)+1)
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, "GOWORK") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "GOWORK=off")
}

// Workspace 是一次验证独占的临时目录，关闭时整体删除。
type Workspace struct {
	dir string
}

// NewWorkspace 在系统临时目录下新建一个独占目录。
func NewWorkspace(pattern string) (*Workspace, error) {
	dir, err := os.MkdirTemp("", pattern)
	if err != nil {
		return nil, fmt.Errorf("建立临时工作目录失败：%w", err)
	}
	return &Workspace{dir: dir}, nil
}

// Dir 返回临时目录的绝对路径。
func (w *Workspace) Dir() string {
	return w.dir
}

// Path 在临时目录下拼出一个路径。
func (w *Workspace) Path(elements ...string) string {
	parts := append([]string{w.dir}, elements...)
	return filepath.Join(parts...)
}

// Close 删除整个临时目录；重复调用幂等。
func (w *Workspace) Close() error {
	if w == nil || w.dir == "" {
		return nil
	}
	err := os.RemoveAll(w.dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("清理临时工作目录 %s 失败：%w", w.dir, err)
	}
	w.dir = ""
	return nil
}
