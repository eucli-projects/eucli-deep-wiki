package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"eucli-dw/internal/propertytest"
)

// TestPropertyParseArgsNeverPanics 用随机参数数组驱动参数重排与解析：
// 绝不 panic；解析失败必须是稳定的用法错误退出码（主动求助除外）。
func TestPropertyParseArgsNeverPanics(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	tokens := []string{
		"", "-", "--", "---", "-h", "--help", "help",
		"--json", "--json=true", "--json=false",
		"--config", "--server", "--key", "--timeout", "--depth", "--lines", "--max-bytes",
		"=x", "--=x", "-x=y", "中文参数", "with space", "with\ttab", "with\nnewline",
		"0", "-1", "65536", "1-2", "9-3", "abc", "*?[]", strings.Repeat("x", 4096),
	}

	for range 400 {
		args := make([]string, 0, 8)
		for range rnd.IntN(9) {
			switch rnd.IntN(3) {
			case 0:
				args = append(args, tokens[rnd.IntN(len(tokens))])
			case 1:
				args = append(args, propertyRandomToken(rnd))
			default:
				args = append(args, "")
			}
		}

		flags := newPropertyFlagSet(io.Discard)
		err := parseArgs(flags, args)
		if err == nil {
			continue
		}
		if errors.Is(err, errHelpRequested) {
			if parseExitCode(err) != exitOK {
				t.Fatalf("parseArgs(%q) 求助退出码 = %d, want %d", args, parseExitCode(err), exitOK)
			}
			continue
		}
		if code := parseExitCode(err); code != exitUsage {
			t.Fatalf("parseArgs(%q) error = %v, 退出码 = %d, want %d", args, err, code, exitUsage)
		}
	}
}

// TestPropertyParseArgsKeepsPositionalOrder 守住「参数与位置参数任意穿插」：
// 无论标志写在哪里，位置参数都必须按命令行原顺序交回。
func TestPropertyParseArgsKeepsPositionalOrder(t *testing.T) {
	t.Parallel()

	rnd := propertytest.Rand(t)
	for iteration := range 80 {
		positionals := make([]string, 0, 5)
		for index := range rnd.IntN(6) {
			if rnd.IntN(4) == 0 {
				positionals = append(positionals, "")
				continue
			}
			positionals = append(positionals, fmt.Sprintf("pos-%d-%d", iteration, index))
		}

		units := make([][]string, 0, len(positionals)+4)
		for _, positional := range positionals {
			units = append(units, []string{positional})
		}
		for range rnd.IntN(5) {
			switch rnd.IntN(6) {
			case 0:
				units = slices.Insert(units, rnd.IntN(len(units)+1), []string{"--json"})
			case 1:
				units = slices.Insert(units, rnd.IntN(len(units)+1), []string{fmt.Sprintf("--depth=%d", 1+rnd.IntN(8))})
			case 2:
				units = slices.Insert(units, rnd.IntN(len(units)+1), []string{"--server", propertyServerURL(rnd)})
			case 3:
				units = slices.Insert(units, rnd.IntN(len(units)+1), []string{fmt.Sprintf("--timeout=%d", rnd.IntN(30))})
			case 4:
				units = slices.Insert(units, rnd.IntN(len(units)+1), []string{"--lines", "1-5"})
			default:
				units = slices.Insert(units, rnd.IntN(len(units)+1), []string{"--max-bytes", "4096"})
			}
		}

		args := make([]string, 0, len(positionals)+8)
		for _, unit := range units {
			args = append(args, unit...)
		}

		flags := newPropertyFlagSet(io.Discard)
		if err := parseArgs(flags, args); err != nil {
			t.Fatalf("parseArgs(%q) error = %v", args, err)
		}
		got := flags.Args()
		if !slices.Equal(got, positionals) {
			t.Fatalf("parseArgs(%q) 位置参数 = %q, want %q", args, got, positionals)
		}
	}
}

// TestPropertyParseArgsHonorsEndOfFlags 守住 `--` 终止符：其后以 - 开头的
// 内容必须原样作为位置参数，不能再交给标志解析器。
func TestPropertyParseArgsHonorsEndOfFlags(t *testing.T) {
	t.Parallel()

	cases := []struct {
		args []string
		want []string
	}{
		{args: []string{"--", "-weird", "--json"}, want: []string{"-weird", "--json"}},
		{args: []string{"--json", "--", "-h"}, want: []string{"-h"}},
		{args: []string{"repo", "--", "-file", "--server"}, want: []string{"repo", "-file", "--server"}},
	}

	for _, testCase := range cases {
		flags := newPropertyFlagSet(io.Discard)
		if err := parseArgs(flags, testCase.args); err != nil {
			t.Fatalf("parseArgs(%q) error = %v", testCase.args, err)
		}
		if got := flags.Args(); !slices.Equal(got, testCase.want) {
			t.Fatalf("parseArgs(%q) 位置参数 = %q, want %q", testCase.args, got, testCase.want)
		}
	}
}

func newPropertyFlagSet(output io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet("property", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.String("config", "", "客户端配置文件路径")
	flags.String("server", "", "服务地址")
	flags.String("key", "", "访问 key")
	flags.Bool("json", false, "输出原始 JSON")
	flags.Int64("timeout", 0, "等待上限（秒）")
	flags.Int("depth", 1, "展开层数")
	flags.String("lines", "", "行区间")
	flags.Int64("max-bytes", 0, "字节上限")
	return flags
}

func propertyRandomToken(rnd *rand.Rand) string {
	const alphabet = "abcXYZ0123-_= \t\n中文路径/\\*?[]\x00"
	if rnd.IntN(24) == 0 {
		return strings.Repeat("x", 4096)
	}
	length := rnd.IntN(48)
	runes := make([]rune, length)
	for index := range runes {
		runes[index] = rune(alphabet[rnd.IntN(len(alphabet))])
	}
	return string(runes)
}

func propertyServerURL(rnd *rand.Rand) string {
	return fmt.Sprintf("http://127.0.0.1:%d", 1+rnd.IntN(65535))
}
