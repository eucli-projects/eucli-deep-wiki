package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"devtools/common/testdataspec"
)

// corruptCase 是一份异常样本与它在服务端日志里应留下的拒绝证据。
type corruptCase struct {
	label      string
	configPath string
	fragment   string
}

// checkCorruptSamples 用真实服务端二进制逐份运行异常样本，断言启动被明确拒绝。
//
// 异常样本在配置解析阶段就失败，远早于监听端口与写盘，因此不占用任何端口；
// 运行前后对样本目录做逐字节比对，证明负向演练同样没有污染生成数据。
func (v *verifier) checkCorruptSamples(ctx context.Context) error {
	corruptRoot := v.workspace.Path("cases", "corrupt")
	if _, err := v.runGenerateJSON(ctx, "generate", "-out", corruptRoot,
		"-topic", testdataspec.TopicCorruptConfig, "-seed", seedArgument(), "-count", countArgument()); err != nil {
		return err
	}
	samplesDir := filepath.Join(corruptRoot, testdataspec.TopicCorruptConfig)
	before, err := takeFingerprint(samplesDir)
	if err != nil {
		return err
	}

	negativeDir, err := v.ensureWorkspaceDirectory("negative")
	if err != nil {
		return err
	}
	cases := []corruptCase{
		{
			label:      "非法端口",
			configPath: filepath.Join(samplesDir, testdataspec.CorruptInvalidPortFile),
			fragment:   "httpAddress",
		},
		{
			label:      "截断 JSON",
			configPath: filepath.Join(samplesDir, testdataspec.CorruptTruncatedFile),
			fragment:   "load runtime state",
		},
		{
			label:      "空白钥匙",
			configPath: filepath.Join(samplesDir, testdataspec.CorruptBlankKeyFile),
			fragment:   "apiKeys",
		},
		{
			label:      "空白画像钥匙",
			configPath: filepath.Join(samplesDir, testdataspec.CorruptProfileDir, testdataspec.ConfigFileName),
			fragment:   "服务画像",
		},
	}
	for _, testCase := range cases {
		output, err := runNegativeServer(ctx, negativeDir, v.serverExe, testCase.configPath)
		if err != nil {
			return fmt.Errorf("%s 样本未被明确拒绝：%w\n%s", testCase.label, err, output)
		}
		if err := expectContains(output, testCase.fragment, testCase.label+" 样本"); err != nil {
			return err
		}
	}

	after, err := takeFingerprint(samplesDir)
	if err != nil {
		return err
	}
	if err := compareFingerprints(before, after); err != nil {
		return fmt.Errorf("异常样本目录在负向演练中被污染：%w", err)
	}
	fmt.Printf("[验证] 异常样本拒绝通过：%d 份样本均以非零退出且目录零改动\n", len(cases))
	return nil
}

// runNegativeServer 启动一次真实服务端并要求它非零退出；成功启动本身就是失败。
func runNegativeServer(ctx context.Context, dir string, binary string, configPath string) (string, error) {
	command := exec.CommandContext(ctx, binary, "-config", configPath)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err == nil {
		return string(output), errors.New("服务端接受了异常样本并正常退出")
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return string(output), fmt.Errorf("启动服务端失败：%w", err)
	}
	if exitErr.ExitCode() == 0 {
		return string(output), errors.New("服务端退出码为 0")
	}
	if strings.TrimSpace(string(output)) == "" {
		return string(output), errors.New("服务端拒绝启动但没有输出原因")
	}
	return string(output), nil
}
