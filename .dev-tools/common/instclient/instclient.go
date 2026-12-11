// Package instclient 封装本机 eucli-inst 薄客户端的调用与验证辅助能力。
//
// 只依赖标准库。在线命令一律通过 --json 取得稳定结构；命令失败时把退出码、
// 标准输出与标准错误原样带回，调用方不必去猜一次调用到底成没成。
//
// 包内另外提供两项验证辅助：在指定目录内用 GOWORK=off 分别编译两侧真实程序，
// 以及在验证前后对仓库工作区做只读状态比对。
package instclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// commandRunner 执行一次外部命令并捕获两路输出。
//
// 独立成类型是为了让单元测试替换掉真实进程：解析与参数组装都可以在
// 不接触 eucli-inst、不联网的前提下被完整验证。
type commandRunner func(ctx context.Context, binary string, args []string, env []string) (stdout string, stderr string, runErr error)

// Client 是 eucli-inst 薄客户端的调用入口。
type Client struct {
	binary string
	run    commandRunner
}

// New 以可执行文件路径构建客户端。
func New(binary string) (*Client, error) {
	trimmed := strings.TrimSpace(binary)
	if trimmed == "" {
		return nil, errors.New("eucli-inst 可执行文件不能为空")
	}
	return &Client{binary: trimmed, run: runCommand}, nil
}

// Binary 返回客户端使用的可执行文件。
func (c *Client) Binary() string {
	return c.binary
}

// CommandError 是一次失败调用的完整事实。
type CommandError struct {
	Args     []string
	ExitCode int
	Stdout   string
	Stderr   string
	Err      error
}

// Error 说明哪一条命令以什么退出码失败。
func (e *CommandError) Error() string {
	detail := strings.TrimSpace(e.Stderr)
	if detail == "" {
		detail = strings.TrimSpace(e.Stdout)
	}
	if detail == "" {
		return fmt.Sprintf("eucli-inst %s 失败（退出码 %d）：%v", strings.Join(e.Args, " "), e.ExitCode, e.Err)
	}
	return fmt.Sprintf("eucli-inst %s 失败（退出码 %d）：%s", strings.Join(e.Args, " "), e.ExitCode, detail)
}

// Unwrap 保留原始进程错误。
func (e *CommandError) Unwrap() error {
	return e.Err
}

// ExitCode 返回一次调用失败的退出码；错误不是命令失败时返回 0。
func ExitCode(err error) int {
	var commandErr *CommandError
	if errors.As(err, &commandErr) {
		return commandErr.ExitCode
	}
	return 0
}

// ResponseError 是 eucli-inst 以成功进程退出但返回失败信封时的错误。
type ResponseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// Error 依次给出标识、说明与可执行提示。
func (e *ResponseError) Error() string {
	text := fmt.Sprintf("eucli-inst 返回失败 %s：%s", e.Code, e.Message)
	if e.Hint != "" {
		text += "；提示：" + e.Hint
	}
	return text
}

// envelope 是 eucli-inst 全部 --json 输出共用的稳定信封。
type envelope[T any] struct {
	OK    bool           `json:"ok"`
	Data  T              `json:"data"`
	Error *ResponseError `json:"error"`
}

// runCommand 是默认执行器：捕获两路输出，进程退出失败也照常带回输出。
func runCommand(ctx context.Context, binary string, args []string, env []string) (string, string, error) {
	command := exec.CommandContext(ctx, binary, args...)
	if len(env) > 0 {
		command.Env = env
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return stdout.String(), stderr.String(), err
}

// invoke 执行一条带 --json 的命令，并把成功信封里的 data 解出来。
func invoke[T any](ctx context.Context, client *Client, args []string) (T, error) {
	var zero T

	stdout, stderr, err := client.run(ctx, client.binary, args, nil)
	if err != nil {
		exitCode := 0
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		}
		return zero, &CommandError{
			Args:     args,
			ExitCode: exitCode,
			Stdout:   stdout,
			Stderr:   stderr,
			Err:      err,
		}
	}

	decoded, err := decodeEnvelope[T](stdout)
	if err != nil {
		return zero, fmt.Errorf("解析 eucli-inst %s 的 JSON 输出失败：%w", strings.Join(args, " "), err)
	}
	return decoded, nil
}

// decodeEnvelope 解码稳定信封；ok 为 false 时返回服务端给出的失败事实。
func decodeEnvelope[T any](payload string) (T, error) {
	var zero T

	var decoded envelope[T]
	trimmed := strings.TrimSpace(payload)
	if trimmed == "" {
		return zero, errors.New("输出为空")
	}
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return zero, fmt.Errorf("不是合法 JSON：%w", err)
	}
	if !decoded.OK {
		if decoded.Error == nil {
			return zero, errors.New("ok 为 false 但缺少 error 正文")
		}
		return zero, decoded.Error
	}
	return decoded.Data, nil
}
