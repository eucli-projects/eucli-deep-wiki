package cli

import (
	"fmt"
	"io"
)

// 面向终端与管道的输出统一走这里：写失败（例如下游提前关闭管道）没法再向
// 同一个通道报告，也不改变命令本身的结果，因此显式忽略返回值。
// 需要把写失败当作命令失败的场景（例如下载落盘）应直接使用对应文件句柄。

func printFormat(writer io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(writer, format, args...)
}

func printLine(writer io.Writer, args ...any) {
	_, _ = fmt.Fprintln(writer, args...)
}

func printText(writer io.Writer, args ...any) {
	_, _ = fmt.Fprint(writer, args...)
}
