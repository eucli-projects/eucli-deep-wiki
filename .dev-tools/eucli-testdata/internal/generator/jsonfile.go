package generator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ensureDirectory 创建目录（含全部父目录）。
func ensureDirectory(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", path, err)
	}
	return nil
}

// writeJSONFile 以固定的两空格缩进写出 JSON 文件并补一个结尾换行。
//
// 全部 JSON 落盘都走这一处，字段顺序由结构体决定，同参数输出逐字节稳定。
func writeJSONFile(path string, document any, permissions os.FileMode) error {
	payload, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return fmt.Errorf("生成 %s 的 JSON 内容失败：%w", filepath.Base(path), err)
	}
	payload = append(payload, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建目录 %s 失败：%w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, payload, permissions); err != nil {
		return fmt.Errorf("写入 %s 失败：%w", path, err)
	}
	return nil
}
