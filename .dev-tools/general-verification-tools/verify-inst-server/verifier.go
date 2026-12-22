package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"devtools/common/localinst"
)

// verifier 持有一次端到端验证的全部上下文。
type verifier struct {
	root      string
	workspace *localinst.Workspace

	serverExe string
	clientExe string
	reference *referenceRepository
	cliConfig string
	profile   serviceProfile

	gitBefore  []string
	dataBefore localinst.DirSnapshot
	instance   *localinst.Handle
	stopped    bool
}

// Run 按顺序推进全部验收阶段；任何一步失败都保留已获得的诊断信息。
func (v *verifier) Run(ctx context.Context) (err error) {
	if err := v.buildBinaries(ctx); err != nil {
		return err
	}
	if err := v.prepareReference(ctx); err != nil {
		return err
	}
	defer v.closeReference()

	if err := v.snapshotWorkspace(ctx); err != nil {
		return err
	}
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

	if err := v.checkServerStartup(); err != nil {
		return err
	}
	if err := v.checkNetworkSurface(ctx); err != nil {
		return err
	}
	if err := v.checkAuthGate(ctx); err != nil {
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

	fmt.Println("[验证] 隔离实例端到端验收全部通过")
	return nil
}

func (v *verifier) buildBinaries(ctx context.Context) error {
	binaries, err := localinst.BuildBinaries(ctx, v.root, v.workspace.Path("bin"))
	if err != nil {
		return err
	}
	v.serverExe = binaries.Server
	v.clientExe = binaries.Client
	fmt.Printf("[验证] GOWORK=off 双侧独立编译完成：\n  服务端 %s\n  命令行 %s\n", v.serverExe, v.clientExe)
	return nil
}

func (v *verifier) prepareReference(ctx context.Context) error {
	repository, err := startReferenceRepository(ctx, v.workspace)
	if err != nil {
		return err
	}
	v.reference = repository
	fmt.Printf("[验证] 本地参考 Git 仓库就绪：%s\n", repository.URL)
	return nil
}

func (v *verifier) closeReference() {
	if v.reference == nil {
		return
	}
	if err := v.reference.Close(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "关闭参考仓库服务失败：%v\n", err)
	}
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

func (v *verifier) startInstance(ctx context.Context) error {
	port, err := localinst.ReservePort()
	if err != nil {
		return err
	}
	instDir := v.workspace.Path("instance")
	configPath := filepath.Join(instDir, "config.json")
	if err := localinst.WriteDefaultConfig(configPath, port); err != nil {
		return err
	}
	dataDir := filepath.Join(instDir, "data")
	handle, err := localinst.StartServer(ctx, localinst.StartOptions{
		ServerExe:    v.serverExe,
		InstanceDir:  instDir,
		ConfigPath:   configPath,
		DataDir:      dataDir,
		InstanceName: "verify-inst-server",
		HTTPAddress:  fmt.Sprintf("127.0.0.1:%d", port),
		GitCA:        v.reference.CAPath,
		IsolateHome:  true,
	})
	if err != nil {
		return fmt.Errorf("拉起隔离实例失败：%w", err)
	}
	v.instance = handle
	fmt.Printf("[验证] 隔离实例已就绪：instance=verify-inst-server api=%d data=%s\n", handle.Port, handle.DataDir)
	return nil
}

func (v *verifier) stopInstance(ctx context.Context) error {
	if err := v.instance.Stop(ctx); err != nil {
		return fmt.Errorf("停止隔离实例失败：%w", err)
	}
	v.stopped = true
	fmt.Printf("[验证] 实例已停机且端口 %d 已关闭\n", v.instance.Port)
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

func readServiceProfile(dataDir string) (serviceProfile, error) {
	path := filepath.Join(dataDir, "service-profile.json")
	payload, err := os.ReadFile(path)
	if err != nil {
		return serviceProfile{}, fmt.Errorf("读取服务画像失败：%w", err)
	}
	var profile serviceProfile
	if err := json.Unmarshal(payload, &profile); err != nil {
		return serviceProfile{}, fmt.Errorf("解析服务画像失败：%w", err)
	}
	return profile, nil
}
