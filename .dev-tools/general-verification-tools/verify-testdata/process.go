package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// commandResult 是一次外部命令的完整结果；非零退出不算执行失败。
type commandResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// runProcess 执行一条外部命令；非零退出以结果形式返回。
func runProcess(ctx context.Context, binary string, args []string) (commandResult, error) {
	command := exec.CommandContext(ctx, binary, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr

	err := command.Run()
	result := commandResult{Stdout: stdout.String(), Stderr: stderr.String()}
	if err == nil {
		return result, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		result.ExitCode = exitErr.ExitCode()
		return result, nil
	}
	return commandResult{}, fmt.Errorf("启动命令 %s 失败：%w", strings.Join(append([]string{binary}, args...), " "), err)
}

// expectExit 断言命令以指定退出码结束。
func expectExit(result commandResult, want int, label string) error {
	if result.ExitCode == want {
		return nil
	}
	return fmt.Errorf("%s：退出码 = %d，期望 %d\n标准输出：\n%s\n标准错误：\n%s",
		label, result.ExitCode, want, result.Stdout, result.Stderr)
}

// expectContains 断言文本包含片段。
func expectContains(text string, fragment string, label string) error {
	if strings.Contains(text, fragment) {
		return nil
	}
	return fmt.Errorf("%s：输出缺少 %q\n实际输出：\n%s", label, fragment, text)
}

// combinedOutput 返回两路输出的合并文本，便于同时匹配成功与失败信息。
func combinedOutput(result commandResult) string {
	return result.Stdout + result.Stderr
}
