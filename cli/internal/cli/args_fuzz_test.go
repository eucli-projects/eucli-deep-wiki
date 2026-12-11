package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// FuzzParseArgs 用任意参数序列驱动参数解析：绝不 panic；任何非主动求助的
// 解析失败都必须收敛为稳定的用法错误退出码。
func FuzzParseArgs(f *testing.F) {
	for _, seed := range []string{
		"",
		"-",
		"--",
		"---",
		"repo\x00file",
		"repo\x00--json\x00file",
		"--server\x00http://127.0.0.1:9997\x00repo\x00file",
		"repo\x00--lines\x001-2",
		"--lines\x00",
		"--json\x00--\x00-h",
		"--\x00-weird\x00--json",
		"--unknown\x00value",
		"-h",
		"--help",
		"中文\x00--depth\x00abc",
		"--depth=\x00--timeout=-1",
		"-x=y\x00z",
		"with space\x00with\ttab\x00with\nnewline",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		args := strings.Split(raw, "\x00")
		flags := newPropertyFlagSet(io.Discard)

		err := parseArgs(flags, args)
		if err == nil {
			return
		}
		if errors.Is(err, errHelpRequested) {
			if parseExitCode(err) != exitOK {
				t.Fatalf("parseArgs(%q) 求助退出码 = %d, want %d", args, parseExitCode(err), exitOK)
			}
			return
		}
		if code := parseExitCode(err); code != exitUsage {
			t.Fatalf("parseArgs(%q) error = %v, 退出码 = %d, want %d", args, err, code, exitUsage)
		}
	})
}
