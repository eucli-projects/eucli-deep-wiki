package cli

import (
	"errors"
	"flag"
	"io"
	"os"

	"eucli-dw/internal/settings"
)

// runConfig 处理 config 子命令组。
func runConfig(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 || wantsHelp(args[:1]) {
		printConfigUsage(stdout)
		if len(args) == 0 {
			return 2
		}
		return 0
	}

	switch args[0] {
	case "set":
		return runConfigSet(args[1:], stdout, stderr)
	case "show":
		return runConfigShow(args[1:], stdout, stderr)
	case "path":
		return runConfigPath(args[1:], stdout, stderr)
	default:
		printFormat(stderr, "未知 config 子命令: %s\n", args[0])
		printConfigUsage(stderr)
		return 2
	}
}

func printConfigUsage(out io.Writer) {
	printText(out, `用法: eucli-dw config <子命令> [参数]

子命令:
  set server <url>   设置服务地址
  set key <key>      设置 key
  show               查看当前配置（key 打码）
  path               打印配置文件位置
`)
}

func runConfigSet(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("config set", flag.ContinueOnError)
	flags.SetOutput(stderr)
	setupHelp(flags, "eucli-dw "+flags.Name()+" [参数]")
	configPath := flags.String("config", "", "客户端配置文件路径")

	if err := parseArgs(flags, args); err != nil {
		return parseExitCode(err)
	}
	if flags.NArg() < 2 {
		printLine(stderr, "用法: eucli-dw config set <server|key> <值>")
		return 2
	}

	field := flags.Arg(0)
	value := flags.Arg(1)

	path, err := settings.ResolvePath(*configPath)
	if err != nil {
		printFormat(stderr, "解析配置路径失败: %v\n", err)
		return 1
	}

	loaded, err := settings.Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		printFormat(stderr, "读取配置失败: %v\n", err)
		return 1
	}
	if loaded == nil {
		loaded = &settings.Settings{}
	}

	switch field {
	case "server":
		if err := settings.ValidateServer(value); err != nil {
			printFormat(stderr, "地址无效: %v\n", err)
			return 1
		}
		loaded.Server = value
	case "key":
		if err := settings.ValidateAPIKey(value); err != nil {
			printFormat(stderr, "key 无效: %v\n", err)
			return 1
		}
		loaded.APIKey = value
	default:
		printFormat(stderr, "未知字段: %s，只支持 server 或 key\n", field)
		return 2
	}

	if err := loaded.Save(path); err != nil {
		printFormat(stderr, "写入配置失败: %v\n", err)
		return 1
	}

	if field == "key" {
		printFormat(stdout, "已写入 %s（key 以明文保存在本机，仅本人可读）\n", path)
		return 0
	}
	printFormat(stdout, "已写入 %s\n", path)
	return 0
}

func runConfigShow(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("config show", flag.ContinueOnError)
	flags.SetOutput(stderr)
	setupHelp(flags, "eucli-dw "+flags.Name()+" [参数]")
	configPath := flags.String("config", "", "客户端配置文件路径")
	asJSON := flags.Bool("json", false, "输出原始 JSON")

	if err := parseArgs(flags, args); err != nil {
		return parseExitCode(err)
	}

	path, err := settings.ResolvePath(*configPath)
	if err != nil {
		printFormat(stderr, "解析配置路径失败: %v\n", err)
		return 1
	}

	loaded, err := settings.Load(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		printFormat(stderr, "读取配置失败: %v\n", err)
		return 1
	}
	if loaded == nil {
		loaded = &settings.Settings{}
	}

	if *asJSON {
		return writeJSON(stdout, stderr, map[string]string{
			"server": loaded.Server,
			"apiKey": maskKey(loaded.APIKey),
			"path":   path,
		})
	}

	server := loaded.Server
	if server == "" {
		server = "（未设置）"
	}
	printFormat(stdout, "配置文件: %s\n", path)
	printFormat(stdout, "服务地址: %s\n", server)
	printFormat(stdout, "key:      %s\n", maskKey(loaded.APIKey))
	return 0
}

func runConfigPath(args []string, stdout io.Writer, stderr io.Writer) int {
	flags := flag.NewFlagSet("config path", flag.ContinueOnError)
	flags.SetOutput(stderr)
	setupHelp(flags, "eucli-dw "+flags.Name()+" [参数]")
	configPath := flags.String("config", "", "客户端配置文件路径")

	if err := parseArgs(flags, args); err != nil {
		return parseExitCode(err)
	}

	path, err := settings.ResolvePath(*configPath)
	if err != nil {
		printFormat(stderr, "解析配置路径失败: %v\n", err)
		return 1
	}
	printLine(stdout, path)
	return 0
}

// maskKey 只露出首尾各四个字符，避免整串 key 出现在屏幕与日志里。
//
// 按字符而不是字节切分：钥匙允许中文等多字节字符，按字节切会把 UTF-8
// 序列拦腰截断，输出既不可读也不再是合法文本。
func maskKey(key string) string {
	if key == "" {
		return "（未设置）"
	}
	runes := []rune(key)
	if len(runes) <= 8 {
		return "****"
	}
	return string(runes[:4]) + "****" + string(runes[len(runes)-4:])
}
