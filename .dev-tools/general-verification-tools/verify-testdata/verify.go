package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"devtools/common/gitserve"
	"devtools/common/localinst"
	"devtools/common/testdataspec"
)

const (
	// servedRepositoryName 是被托管的生成仓库名，与主题目录同名。
	servedRepositoryName = testdataspec.TopicMultiLangRepo
)

// verifier 持有一次全生命周期验证的全部上下文。
type verifier struct {
	root      string
	workspace *localinst.Workspace

	generatorExe string
	serverExe    string
	clientExe    string

	gitBefore  []string
	dataBefore localinst.DirSnapshot
	reference  *gitserve.Server
	instance   *localinst.Handle
	cliConfig  string
	apiKey     string
	stopped    bool
}

// Run 按顺序推进全部验收阶段；任何一步失败都保留已获得的诊断信息。
func (v *verifier) Run(ctx context.Context) (err error) {
	if err := v.buildBinaries(ctx); err != nil {
		return err
	}
	if err := v.checkCatalog(ctx); err != nil {
		return err
	}
	if err := v.checkLifecycle(ctx); err != nil {
		return err
	}
	if err := v.checkCorruptSamples(ctx); err != nil {
		return err
	}
	if err := v.snapshotWorkspace(ctx); err != nil {
		return err
	}
	if err := v.prepareShowcase(ctx); err != nil {
		return err
	}
	if err := v.prepareReference(ctx); err != nil {
		return err
	}
	defer v.closeReference()

	if err := v.startInstance(ctx); err != nil {
		return err
	}
	defer func() {
		if v.stopped {
			return
		}
		stopErr := v.stopInstance(ctx)
		if stopErr == nil {
			return
		}
		if err == nil {
			err = stopErr
			return
		}
		_, _ = fmt.Fprintf(os.Stderr, "清理隔离实例失败：%v\n", stopErr)
	}()

	if err := v.checkInstance(); err != nil {
		return err
	}
	if err := v.checkBusinessChain(ctx); err != nil {
		return err
	}
	if err := v.stopInstance(ctx); err != nil {
		return err
	}
	if err := v.checkShutdown(ctx); err != nil {
		return err
	}

	fmt.Println("[验证] 测试数据生成器全生命周期与隔离实例业务验收全部通过")
	return nil
}

func (v *verifier) buildBinaries(ctx context.Context) error {
	if err := v.buildGenerator(ctx); err != nil {
		return err
	}
	binaries, err := localinst.BuildBinaries(ctx, v.root, v.workspace.Path("bin"))
	if err != nil {
		return err
	}
	v.serverExe = binaries.Server
	v.clientExe = binaries.Client
	fmt.Printf("[验证] 编译完成：\n  生成器 %s\n  服务端 %s\n  命令行 %s\n", v.generatorExe, v.serverExe, v.clientExe)
	return nil
}

func (v *verifier) buildGenerator(ctx context.Context) error {
	binDir := v.workspace.Path("bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return fmt.Errorf("创建编译产物目录失败：%w", err)
	}
	output := filepath.Join(binDir, localinst.ExecutableName(testdataspec.ToolName))
	command := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", output, "./eucli-testdata")
	command.Dir = filepath.Join(v.root, ".dev-tools")
	buildOutput, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("编译生成器失败：%w\n%s", err, strings.TrimSpace(string(buildOutput)))
	}
	v.generatorExe = output
	return nil
}

func (v *verifier) snapshotWorkspace(ctx context.Context) error {
	status, err := localinst.SnapshotGitStatus(ctx, v.root)
	if err != nil {
		return err
	}
	dataSnap, err := localinst.SnapshotDir(filepath.Join(v.root, "data"))
	if err != nil {
		return err
	}
	v.gitBefore = status
	v.dataBefore = dataSnap
	return nil
}

func (v *verifier) checkShutdown(ctx context.Context) error {
	if err := localinst.EnsureDirEmpty(v.instance.HomeDir); err != nil {
		return err
	}
	dataAfter, err := localinst.SnapshotDir(filepath.Join(v.root, "data"))
	if err != nil {
		return err
	}
	if err := localinst.CompareDir(v.dataBefore, dataAfter); err != nil {
		return err
	}
	status, err := localinst.SnapshotGitStatus(ctx, v.root)
	if err != nil {
		return err
	}
	if err := localinst.CompareGitStatus(v.gitBefore, status); err != nil {
		return err
	}
	fmt.Println("[验证] 零越界（哨兵主目录为空）、默认数据目录未变且源码树 git status 一致")
	return nil
}

func (v *verifier) ensureWorkspaceDirectory(elements ...string) (string, error) {
	path := v.workspace.Path(elements...)
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", fmt.Errorf("创建临时目录 %s 失败：%w", path, err)
	}
	return path, nil
}

func runGit(ctx context.Context, dir string, environment map[string]string, args ...string) error {
	command := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		command.Dir = dir
	}
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	for key, value := range environment {
		env = append(env, key+"="+value)
	}
	command.Env = env
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}
