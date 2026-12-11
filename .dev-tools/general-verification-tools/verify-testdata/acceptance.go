package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"devtools/common/testdataspec"
)

// checkBusinessChain 用真实命令行走完注册、同步、浏览、检索与读取。
func (v *verifier) checkBusinessChain(ctx context.Context) error {
	if err := v.checkRepoAdd(ctx); err != nil {
		return err
	}
	if err := v.checkSync(ctx); err != nil {
		return err
	}
	if err := v.checkRepos(ctx); err != nil {
		return err
	}
	if err := v.checkTree(ctx); err != nil {
		return err
	}
	if err := v.checkSearch(ctx, testdataspec.MultiLangChineseNeedle, testdataspec.MultiLangChinesePath, "中文关键字"); err != nil {
		return err
	}
	if err := v.checkSearch(ctx, testdataspec.MultiLangSymbolNeedle, testdataspec.MultiLangSpacesPath, "特殊符号关键字"); err != nil {
		return err
	}
	return v.checkRead(ctx)
}

// checkRepoAdd 通过命令行把生成仓库注册进服务端名单。
func (v *verifier) checkRepoAdd(ctx context.Context) error {
	result, err := v.runCLI(ctx, "repo", "add", v.reference.URL(servedRepositoryName),
		"--branch", testdataspec.GitBranch, "--history", "shallow")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "repo add"); err != nil {
		return err
	}
	for _, fragment := range []string{"已加入 " + servedRepositoryName, "名单共 1 个仓库"} {
		if err := expectContains(result.Stdout, fragment, "repo add"); err != nil {
			return err
		}
	}
	fmt.Println("[验证] 注册生成仓库成功")
	return nil
}

// checkSync 触发一次真实同步，断言仓库被克隆且分支正确。
func (v *verifier) checkSync(ctx context.Context) error {
	result, err := v.runCLI(ctx, "sync", "--json", servedRepositoryName)
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "sync"); err != nil {
		return err
	}
	payload, err := decodeJSON[syncPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 sync 输出失败：%w", err)
	}
	if payload.Action != "cloned" {
		return fmt.Errorf("同步动作 = %q，期望 cloned", payload.Action)
	}
	if payload.Error != "" {
		return fmt.Errorf("同步失败：%s", payload.Error)
	}
	if payload.Branch != testdataspec.GitBranch {
		return fmt.Errorf("同步分支 = %q，期望 %s", payload.Branch, testdataspec.GitBranch)
	}
	fmt.Printf("[验证] 生成仓库同步完成：%s %s\n", payload.Action, payload.Branch)
	return nil
}

// checkRepos 列出仓库，断言已落盘且历史档位生效。
func (v *verifier) checkRepos(ctx context.Context) error {
	result, err := v.runCLI(ctx, "repos", "--json")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "repos"); err != nil {
		return err
	}
	payload, err := decodeJSON[reposPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 repos 输出失败：%w", err)
	}
	repository, ok := payload.find(servedRepositoryName)
	if !ok {
		return fmt.Errorf("repos 输出缺少 %s", servedRepositoryName)
	}
	if !repository.OnDisk {
		return fmt.Errorf("仓库 %s 未落盘", servedRepositoryName)
	}
	if !repository.Shallow {
		return fmt.Errorf("仓库 %s 不是浅克隆", servedRepositoryName)
	}
	if repository.EffectiveHistory != "shallow" {
		return fmt.Errorf("仓库 %s 生效档位 = %q，期望 shallow", servedRepositoryName, repository.EffectiveHistory)
	}
	fmt.Printf("[验证] 仓库清单可见：%s onDisk=%t history=%s\n",
		repository.Name, repository.OnDisk, repository.EffectiveHistory)
	return nil
}

// checkTree 展开多层目录树，断言中文与含空格路径同时可见。
func (v *verifier) checkTree(ctx context.Context) error {
	result, err := v.runCLI(ctx, "tree", "--json", servedRepositoryName, "--depth", "3")
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "tree"); err != nil {
		return err
	}
	payload, err := decodeJSON[treePayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 tree 输出失败：%w", err)
	}
	wantEntries := []struct {
		name      string
		path      string
		entryType string
	}{
		{name: "README.md", path: testdataspec.MultiLangReadmePath, entryType: "file"},
		{name: "文档", path: "文档", entryType: "dir"},
		{name: "中文 说明.md", path: testdataspec.MultiLangChinesePath, entryType: "file"},
		{name: "docs", path: "docs", entryType: "dir"},
		{name: "notes with spaces.md", path: testdataspec.MultiLangSpacesPath, entryType: "file"},
	}
	for _, want := range wantEntries {
		if !payload.hasEntry(want.name, want.path, want.entryType) {
			return fmt.Errorf("目录树缺少 %s（%s）：%+v", want.path, want.entryType, payload.Entries)
		}
	}
	fmt.Printf("[验证] 目录树展开 %d 项，中文与含空格路径均可见\n", len(payload.Entries))
	return nil
}

// checkSearch 检索指定关键字，断言命中固定路径。
func (v *verifier) checkSearch(ctx context.Context, query string, wantPath string, label string) error {
	result, err := v.runCLI(ctx, "search", "--json", servedRepositoryName, query)
	if err != nil {
		return err
	}
	if err := expectExit(result, 0, "search"); err != nil {
		return err
	}
	payload, err := decodeJSON[searchPayload](result.Stdout)
	if err != nil {
		return fmt.Errorf("解析 search 输出失败：%w", err)
	}
	if len(payload.Matches) == 0 {
		return fmt.Errorf("检索 %q 没有命中", query)
	}
	for _, match := range payload.Matches {
		if match.Path == wantPath && strings.Contains(match.Text, query) {
			fmt.Printf("[验证] %s检索命中：%s:%d\n", label, match.Path, match.Line)
			return nil
		}
	}
	return fmt.Errorf("检索 %q 未命中 %s：%+v", query, wantPath, payload.Matches)
}

// checkRead 读取中文与含空格路径，断言返回正文与检索目标一致。
func (v *verifier) checkRead(ctx context.Context) error {
	chinese, err := v.runCLI(ctx, "get", servedRepositoryName, testdataspec.MultiLangChinesePath)
	if err != nil {
		return err
	}
	if err := expectExit(chinese, 0, "get 中文路径"); err != nil {
		return err
	}
	for _, fragment := range []string{"# 中文说明", testdataspec.MultiLangChineseNeedle} {
		if err := expectContains(chinese.Stdout, fragment, "get 中文路径"); err != nil {
			return err
		}
	}

	spaces, err := v.runCLI(ctx, "get", servedRepositoryName, testdataspec.MultiLangSpacesPath)
	if err != nil {
		return err
	}
	if err := expectExit(spaces, 0, "get 含空格路径"); err != nil {
		return err
	}
	if err := expectContains(spaces.Stdout, testdataspec.MultiLangSymbolNeedle, "get 含空格路径"); err != nil {
		return err
	}
	fmt.Println("[验证] 中文与含空格路径正文读取正确")
	return nil
}

// runCLI 用真实命令行执行一次调用，连接配置始终来自显式 --config。
func (v *verifier) runCLI(ctx context.Context, args ...string) (commandResult, error) {
	full := make([]string, 0, len(args)+2)
	full = append(full, args...)
	full = append(full, "--config", v.cliConfig)
	return runProcess(ctx, v.clientExe, full)
}

// syncPayload 是 sync --json 的稳定结构。
type syncPayload struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	Branch string `json:"branch"`
	Error  string `json:"error"`
}

// reposPayload 是 repos --json 的稳定结构。
type reposPayload struct {
	Repositories []reposEntry `json:"repositories"`
}

type reposEntry struct {
	Name             string `json:"name"`
	OnDisk           bool   `json:"onDisk"`
	Shallow          bool   `json:"shallow"`
	EffectiveHistory string `json:"effectiveHistory"`
}

// find 按名字取一条仓库事实。
func (payload reposPayload) find(name string) (reposEntry, bool) {
	for _, entry := range payload.Repositories {
		if entry.Name == name {
			return entry, true
		}
	}
	return reposEntry{}, false
}

// treePayload 是 tree --json 单段输出的稳定结构。
type treePayload struct {
	Entries []treeEntry `json:"entries"`
}

type treeEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
}

// hasEntry 判断目录树里是否出现指定名字、路径与类型的条目。
func (payload treePayload) hasEntry(name string, path string, entryType string) bool {
	for _, entry := range payload.Entries {
		if entry.Name == name && entry.Path == path && entry.Type == entryType {
			return true
		}
	}
	return false
}

// searchPayload 是 search --json 的稳定结构。
type searchPayload struct {
	Matches []searchMatch `json:"matches"`
}

type searchMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// decodeJSON 把一段 JSON 输出解成目标结构。
func decodeJSON[T any](payload string) (T, error) {
	var decoded T
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		return decoded, err
	}
	return decoded, nil
}
