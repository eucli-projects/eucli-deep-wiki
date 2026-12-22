package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"devtools/common/testdataspec"
)

// generatedProfile 是服务画像里验证需要的两个事实。
type generatedProfile struct {
	Port int    `json:"port"`
	Key  string `json:"key"`
}

// generatedConfig 是生成配置里验证需要的三个事实。
type generatedConfig struct {
	DataRoot    string   `json:"dataRoot"`
	HTTPAddress string   `json:"httpAddress"`
	APIKeys     []string `json:"apiKeys"`
}

// generatedClientConfig 是命令行参考配置的连接事实。
type generatedClientConfig struct {
	Server string `json:"server"`
	APIKey string `json:"apiKey"`
}

// markerDocument 是生成器目录标记里验证需要的结构。
type markerDocument struct {
	Tool   string `json:"tool"`
	Schema int    `json:"schema"`
	Seed   int64  `json:"seed"`
}

// inspectShowcase 校验一份 showcase 生成目录的关键结构，并返回画像钥匙。
func inspectShowcase(root string) (string, error) {
	required := []string{
		testdataspec.MarkerFileName,
		testdataspec.ConfigFileName,
		testdataspec.ClientConfigFileName,
		filepath.Join(testdataspec.DataDirName, testdataspec.ProfileFileName),
		filepath.Join(testdataspec.DataDirName, testdataspec.RepositoryIndexFileName),
		filepath.Join(testdataspec.DataDirName, testdataspec.RepositoryDirName),
		testdataspec.TopicBasicRepo,
		testdataspec.TopicMultiLangRepo,
		testdataspec.TopicCorruptConfig,
		filepath.Join(testdataspec.TopicCorruptConfig, testdataspec.CorruptInvalidPortFile),
		filepath.Join(testdataspec.TopicCorruptConfig, testdataspec.CorruptTruncatedFile),
		filepath.Join(testdataspec.TopicCorruptConfig, testdataspec.CorruptBlankKeyFile),
		filepath.Join(testdataspec.TopicCorruptConfig, testdataspec.CorruptProfileDir),
	}
	for _, relative := range required {
		if _, err := os.Stat(filepath.Join(root, relative)); err != nil {
			return "", fmt.Errorf("生成目录缺少 %s：%w", relative, err)
		}
	}

	marker, err := readJSONDocument[markerDocument](filepath.Join(root, testdataspec.MarkerFileName))
	if err != nil {
		return "", err
	}
	if marker.Tool != testdataspec.ToolName || marker.Schema != testdataspec.MarkerSchema {
		return "", fmt.Errorf("标记结构不正确：%+v", marker)
	}

	profile, err := readJSONDocument[generatedProfile](filepath.Join(root, testdataspec.DataDirName, testdataspec.ProfileFileName))
	if err != nil {
		return "", err
	}
	if profile.Port != testdataspec.BaselinePort {
		return "", fmt.Errorf("画像端口 = %d，期望 %d", profile.Port, testdataspec.BaselinePort)
	}
	if err := validateGeneratedKey(profile.Key); err != nil {
		return "", err
	}

	config, err := readJSONDocument[generatedConfig](filepath.Join(root, testdataspec.ConfigFileName))
	if err != nil {
		return "", err
	}
	wantAddress := fmt.Sprintf("127.0.0.1:%d", testdataspec.BaselinePort)
	if config.DataRoot != testdataspec.DataDirName || config.HTTPAddress != wantAddress {
		return "", fmt.Errorf("配置取值不正确：dataRoot=%q httpAddress=%q", config.DataRoot, config.HTTPAddress)
	}
	if len(config.APIKeys) != 1 || config.APIKeys[0] != profile.Key {
		return "", fmt.Errorf("配置钥匙与画像不一致：%v / %q", config.APIKeys, profile.Key)
	}

	client, err := readJSONDocument[generatedClientConfig](filepath.Join(root, testdataspec.ClientConfigFileName))
	if err != nil {
		return "", err
	}
	if client.Server != "http://"+wantAddress || client.APIKey != profile.Key {
		return "", fmt.Errorf("命令行参考配置不正确：%+v", client)
	}

	if err := inspectRepository(filepath.Join(root, testdataspec.TopicBasicRepo), []string{"README.md", "src/main.go", "docs/notes.md"}); err != nil {
		return "", err
	}
	if err := inspectRepository(filepath.Join(root, testdataspec.TopicMultiLangRepo), []string{
		testdataspec.MultiLangReadmePath,
		testdataspec.MultiLangChinesePath,
		testdataspec.MultiLangSpacesPath,
		"assets/sample.bin",
	}); err != nil {
		return "", err
	}
	return profile.Key, nil
}

// inspectRepository 校验仓库分支、提交历史与稳定文件清单。
func inspectRepository(dir string, wantPaths []string) error {
	branch, err := gitFact(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch != testdataspec.GitBranch {
		return fmt.Errorf("仓库 %s 分支 = %q，期望 %s", dir, branch, testdataspec.GitBranch)
	}
	commits, err := gitFact(dir, "rev-list", "--count", "HEAD")
	if err != nil {
		return err
	}
	if commits != "2" {
		return fmt.Errorf("仓库 %s 提交数 = %q，期望 2", dir, commits)
	}
	tree, err := gitFact(dir, "-c", "core.quotepath=false", "ls-tree", "-r", "--name-only", "HEAD")
	if err != nil {
		return err
	}
	for _, want := range wantPaths {
		if !strings.Contains(tree, want) {
			return fmt.Errorf("仓库 %s 缺少 %s", dir, want)
		}
	}
	return nil
}

// gitFact 执行一条只读 git 命令。
func gitFact(dir string, args ...string) (string, error) {
	command := exec.Command("git", args...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s 失败：%w\n%s", strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

// validateGeneratedKey 断言钥匙是 64 位小写十六进制串。
func validateGeneratedKey(key string) error {
	if len(key) != testdataspec.APIKeyHexLength {
		return fmt.Errorf("钥匙长度 = %d，期望 %d", len(key), testdataspec.APIKeyHexLength)
	}
	if strings.ToLower(key) != key {
		return fmt.Errorf("钥匙不是小写：%q", key)
	}
	if _, err := hex.DecodeString(key); err != nil {
		return fmt.Errorf("钥匙不是合法十六进制：%w", err)
	}
	return nil
}

// readJSONDocument 读取并解析一份 JSON 文件。
func readJSONDocument[T any](path string) (T, error) {
	var document T
	payload, err := os.ReadFile(path)
	if err != nil {
		return document, fmt.Errorf("读取 %s 失败：%w", path, err)
	}
	if err := json.Unmarshal(payload, &document); err != nil {
		return document, fmt.Errorf("解析 %s 失败：%w", path, err)
	}
	return document, nil
}

