package generator

import (
	"context"
	"fmt"

	"devtools/common/testdataspec"
)

const (
	multiLangReadme = `# multi-lang-repo 多语言样本仓库

由 eucli-testdata 固化的多语言目检样本，覆盖 Markdown、Go、Rust、TypeScript、
中文文件名、带空格路径、多行代码块与二进制占位文件。

## 检索目标

- 中文关键字：` + testdataspec.MultiLangChineseNeedle + `
- 特殊符号关键字：` + testdataspec.MultiLangSymbolNeedle + `

## 多行代码块

~~~go
func Hello() string {
	return "` + testdataspec.MultiLangChineseNeedle + `"
}
~~~
`
	multiLangChinese = `# 中文说明

本文件用于验证中文目录与含空格文件名都能被目录树、读取与检索正确处理。

` + testdataspec.MultiLangChineseNeedle + ` 是固定的中文检索关键字。
`
	multiLangSpaces = `# 含空格路径的说明

这个文件用于验证带空格的路径与特殊符号检索。

~~~
特殊符号检索目标：` + testdataspec.MultiLangSymbolNeedle + `
多行代码块示例：
	key = "value"
	symbols = ["=", "#", "<", ">", "&"]
~~~
`
	multiLangGo = `package main

import "fmt"

// Hello 返回固定的中文样本内容。
func Hello() string { return "` + testdataspec.MultiLangChineseNeedle + `" }

func main() {
	fmt.Println(Hello())
}
`
	multiLangRust = `pub fn hello() -> &'static str {
    "` + testdataspec.MultiLangChineseNeedle + `"
}

#[cfg(test)]
mod tests {
    #[test]
    fn says_hello() {
        assert_eq!(super::hello(), "` + testdataspec.MultiLangChineseNeedle + `");
    }
}
`
	multiLangTypeScript = `export function hello(): string {
  return "` + testdataspec.MultiLangChineseNeedle + `";
}

console.log(hello());
`
)

// createMultiLangRepo 生成高质量固化多语言样本仓库。
func createMultiLangRepo(ctx context.Context, target string, seed int64, count int) (string, error) {
	repositoryDir, _, err := allocateNamespace(target, testdataspec.TopicMultiLangRepo)
	if err != nil {
		return "", err
	}
	if err := initRepository(ctx, repositoryDir); err != nil {
		return "", fmt.Errorf("初始化 %s 失败：%w", testdataspec.TopicMultiLangRepo, err)
	}

	first := []repoFile{
		{path: testdataspec.MultiLangReadmePath, content: []byte(multiLangReadme)},
		{path: "src/main.go", content: []byte(multiLangGo)},
		{path: "rust/src/lib.rs", content: []byte(multiLangRust)},
		{path: "web/app.ts", content: []byte(multiLangTypeScript)},
	}
	if err := commitFiles(ctx, repositoryDir, first, "multi-lang-repo: 铺多语言源码与说明", firstCommitDate); err != nil {
		return "", err
	}

	second := []repoFile{
		{path: testdataspec.MultiLangChinesePath, content: []byte(multiLangChinese)},
		{path: testdataspec.MultiLangSpacesPath, content: []byte(multiLangSpaces)},
		{path: "assets/sample.bin", content: binarySample()},
	}
	if err := commitFiles(ctx, repositoryDir, second, "multi-lang-repo: 补充中文路径、空格路径与二进制占位", secondCommitDate); err != nil {
		return "", err
	}
	return repositoryDir, nil
}

// binarySample 返回固定字节序列的二进制占位内容。
func binarySample() []byte {
	header := []byte("eucli-testdata binary sample\n")
	content := make([]byte, 0, len(header)+512)
	content = append(content, header...)
	for round := 0; round < 2; round++ {
		for value := 0; value < 256; value++ {
			content = append(content, byte(value))
		}
	}
	return content
}
