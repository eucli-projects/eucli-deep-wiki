// Command eucli-testdata 生成 eucli-deep-wiki 的外部测试数据目录。
//
// 生成器只认显式 -out：必备基底、主题原子与场景预设三层同构，生命周期动作
// 支持全新铺底、防重增量追加与标记目录重置；绝不向源码树或当前工作目录写盘。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"devtools/common/testdataspec"
	"devtools/eucli-testdata/internal/generator"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run 分发子命令；-help 一类请求视为成功。
func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		printUsage(os.Stderr)
		return errors.New("缺少子命令：可用 list 与 generate")
	}
	switch args[0] {
	case "list":
		return runList(args[1:], os.Stdout, os.Stderr)
	case "generate":
		return runGenerate(ctx, args[1:], os.Stdout, os.Stderr)
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return nil
	default:
		printUsage(os.Stderr)
		return fmt.Errorf("未知子命令 %q：可用 list 与 generate", args[0])
	}
}

// runList 列出预设、主题原子与默认参数。
func runList(args []string, stdout io.Writer, stderr io.Writer) error {
	flags := flag.NewFlagSet("list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "输出稳定 JSON")
	if err := flags.Parse(args); err != nil {
		return ignoreHelp(err)
	}

	catalog := generator.CatalogSnapshot()
	if *jsonOutput {
		return writeJSON(stdout, catalog)
	}
	writeCatalogText(stdout, catalog)
	return nil
}

// writeCatalogText 渲染便于人工阅读的能力清单。
func writeCatalogText(stdout io.Writer, catalog generator.Catalog) {
	_, _ = fmt.Fprintln(stdout, "eucli-testdata 可用能力")
	_, _ = fmt.Fprintln(stdout)
	_, _ = fmt.Fprintln(stdout, "场景预设：")
	for _, preset := range catalog.Presets {
		_, _ = fmt.Fprintf(stdout, "  %-10s %s（%s）\n", preset.Name, preset.Description, strings.Join(preset.Topics, "、"))
	}
	_, _ = fmt.Fprintln(stdout)
	_, _ = fmt.Fprintln(stdout, "主题原子：")
	for _, topic := range catalog.Topics {
		_, _ = fmt.Fprintf(stdout, "  %-16s %s\n", topic.Name, topic.Description)
	}
	_, _ = fmt.Fprintln(stdout)
	_, _ = fmt.Fprintf(stdout, "默认参数：preset=%s seed=%d count=%d；-out 必须显式指定\n",
		catalog.Defaults.Preset, catalog.Defaults.Seed, catalog.Defaults.Count)
	_, _ = fmt.Fprintln(stdout)
	_, _ = fmt.Fprintln(stdout, "用法：")
	_, _ = fmt.Fprintln(stdout, "  eucli-testdata list [-json]")
	_, _ = fmt.Fprintln(stdout, "  eucli-testdata generate -out <DIR> [-preset <NAME>] [-topic <NAME> ...] [-seed <INT64>] [-count <N>] [-append] [-reset] [-json]")
}

// runGenerate 解析参数并执行一次生成。
func runGenerate(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) error {
	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	outValue := flags.String("out", "", "生成目标目录（必须显式指定）")
	presetValue := flags.String("preset", "", "场景预设；留空且未给 -topic 时使用默认预设")
	var topicValues topicFlags
	flags.Var(&topicValues, "topic", "主题原子；可重复或逗号分隔")
	seedValue := flags.Int64("seed", testdataspec.DefaultSeed, "确定性随机种子")
	countValue := flags.Int("count", testdataspec.DefaultCount, "bulk-random 生成的仓库数量")
	appendValue := flags.Bool("append", false, "在已有生成器目录上防重追加")
	resetValue := flags.Bool("reset", false, "重置带生成器标记的目录后重建")
	jsonOutput := flags.Bool("json", false, "输出稳定 JSON")
	if err := flags.Parse(args); err != nil {
		return ignoreHelp(err)
	}

	result, err := generator.Generate(ctx, generator.Request{
		OutDir: *outValue,
		Preset: *presetValue,
		Topics: topicValues,
		Seed:   *seedValue,
		Count:  *countValue,
		Append: *appendValue,
		Reset:  *resetValue,
	})
	if err != nil {
		return err
	}

	if *jsonOutput {
		return writeJSON(stdout, result)
	}
	_, _ = fmt.Fprintf(stdout, "[生成] 模式=%s preset=%s seed=%d count=%d\n",
		result.Mode, displayValue(result.Preset, "（仅主题）"), result.Seed, result.Count)
	_, _ = fmt.Fprintf(stdout, "目标：%s\n", result.OutDir)
	_, _ = fmt.Fprintf(stdout, "主题：%s\n", strings.Join(result.Topics, "、"))
	for _, created := range result.Created {
		_, _ = fmt.Fprintf(stdout, "新增：%s\n", created)
	}
	return nil
}

// topicFlags 收集可重复、可逗号分隔的 -topic 取值。
type topicFlags []string

// String 返回便于日志阅读的取值。
func (flags *topicFlags) String() string {
	return strings.Join(*flags, ",")
}

// Set 追加一次取值，逗号分隔的多个主题一并展开。
func (flags *topicFlags) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			return errors.New("主题名不能为空")
		}
		*flags = append(*flags, trimmed)
	}
	return nil
}

// writeJSON 以固定缩进输出 JSON。
func writeJSON(stdout io.Writer, document any) error {
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return fmt.Errorf("输出 JSON 失败：%w", err)
	}
	return nil
}

// ignoreHelp 把帮助请求当作成功，其余解析错误原样返回。
func ignoreHelp(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

// displayValue 在取值为空时给出占位说明。
func displayValue(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// printUsage 打印顶层用法。
func printUsage(output io.Writer) {
	_, _ = fmt.Fprintln(output, "用法：")
	_, _ = fmt.Fprintln(output, "  eucli-testdata list [-json]")
	_, _ = fmt.Fprintln(output, "  eucli-testdata generate -out <DIR> [-preset <NAME>] [-topic <NAME> ...] [-seed <INT64>] [-count <N>] [-append] [-reset] [-json]")
}
