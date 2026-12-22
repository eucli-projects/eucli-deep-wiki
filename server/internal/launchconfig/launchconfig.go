// Package launchconfig 负责读取程序本体旁边可选的 launch.local.json，
// 以及推算便携实例根目录、配置文件路径与数据根目录。
package launchconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"eucli-deep-wiki-server/internal/config"
)

// FileName 是启动配置文件名，固定位于程序本体所在目录。
const FileName = "launch.local.json"

const packageDirName = "package"

// Config 是通过校验的启动配置。
type Config struct {
	Instance string
	DataDir  string
	Port     *int
}

type document struct {
	Instance *string `json:"instance"`
	DataDir  *string `json:"dataDir"`
	Port     *int    `json:"port"`
}

// LoadFromDir 从指定目录读取 launch.local.json；文件不存在时返回空配置。
func LoadFromDir(dir string) (Config, error) {
	if strings.TrimSpace(dir) == "" {
		return Config{}, nil
	}
	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, fmt.Errorf("读取启动配置 %s 失败: %w", path, err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return Config{}, fmt.Errorf("启动配置 %s 不合法: %w", path, err)
	}
	return cfg, nil
}

// Parse 解析并校验启动配置 JSON 内容。
func Parse(data []byte) (Config, error) {
	clean := bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.DisallowUnknownFields()

	var doc document
	if err := dec.Decode(&doc); err != nil {
		return Config{}, err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Config{}, errors.New("JSON 内容后存在多余数据")
	}

	var out Config
	if doc.Instance != nil {
		val, err := ValidateInstance(*doc.Instance)
		if err != nil {
			return Config{}, err
		}
		out.Instance = val
	}
	if doc.DataDir != nil {
		val, err := ValidateDataDir(*doc.DataDir)
		if err != nil {
			return Config{}, err
		}
		out.DataDir = val
	}
	if doc.Port != nil {
		if err := config.ValidatePort(*doc.Port); err != nil {
			return Config{}, fmt.Errorf("port 无效: %w", err)
		}
		p := *doc.Port
		out.Port = &p
	}
	return out, nil
}

// ValidateInstance 校验实例标识并返回去除首尾空白后的规范值。
func ValidateInstance(raw string) (string, error) {
	val := strings.TrimSpace(raw)
	if !isValidInstance(val) {
		return "", fmt.Errorf("instance %q 不合法：只能以字母或数字开头，且只含字母、数字、点、下划线、连字符", raw)
	}
	return val, nil
}

// ValidateDataDir 校验隔离数据目录并返回清理后的绝对路径。
func ValidateDataDir(raw string) (string, error) {
	val := strings.TrimSpace(raw)
	if val == "" || !filepath.IsAbs(val) {
		return "", fmt.Errorf("dataDir %q 必须是绝对路径", raw)
	}
	return filepath.Clean(val), nil
}

// InstanceRootFromExeDir 根据程序本体所在目录推算实例根目录：
// 打包形态（package/）取上一级，其余取本体所在目录。
func InstanceRootFromExeDir(exeDir string) string {
	clean := filepath.Clean(exeDir)
	if strings.EqualFold(filepath.Base(clean), packageDirName) {
		parent := filepath.Dir(clean)
		if parent != "" && parent != clean {
			return parent
		}
	}
	return clean
}

// ResolveConfigPath 解析配置文件路径：
//   - 绝对路径原样保留（如 Docker 的 /app/config.json、Windows 部署脚本）；
//   - 相对路径优先相对于程序本体目录查找；未显式传参时也会检查本体旁边的 config.json；
//   - 都不存在时回退原路径（兼容源码目录内开发运行）。
func ResolveConfigPath(raw string, explicit bool, exeDir string) string {
	if raw == "" || filepath.IsAbs(raw) || strings.TrimSpace(exeDir) == "" {
		return raw
	}
	candidate := filepath.Join(exeDir, raw)
	if isFile(candidate) {
		return candidate
	}
	if !explicit {
		sibling := filepath.Join(exeDir, "config.json")
		if isFile(sibling) {
			return sibling
		}
	}
	return raw
}

// ResolveDataRoot 解析配置中的数据根目录：
//   - 已是绝对路径则直接返回；
//   - 相对路径：若配置文件位于实例根目录下（便携/打包/Windows 部署目录），锚定到实例根目录；
//     若配置文件是实例根目录之外的绝对路径（如 Docker 镜像内 /app/config.json，而程序在 /usr/local/bin），
//     锚定到配置文件所在目录；其余情况保持原样。
func ResolveDataRoot(rawDataRoot string, resolvedConfigPath string, exeDir string) string {
	if rawDataRoot == "" || filepath.IsAbs(rawDataRoot) || strings.TrimSpace(exeDir) == "" {
		return rawDataRoot
	}
	instanceRoot := InstanceRootFromExeDir(exeDir)
	if filepath.IsAbs(resolvedConfigPath) {
		if isWithinDir(instanceRoot, resolvedConfigPath) {
			return filepath.Join(instanceRoot, rawDataRoot)
		}
		return filepath.Join(filepath.Dir(resolvedConfigPath), rawDataRoot)
	}
	return rawDataRoot
}

func isWithinDir(baseDir string, targetPath string) bool {
	absBase, err1 := filepath.Abs(baseDir)
	absTarget, err2 := filepath.Abs(targetPath)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isValidInstance(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		ch := value[i]
		isAlphaNum := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')
		if i == 0 {
			if !isAlphaNum {
				return false
			}
			continue
		}
		if !isAlphaNum && ch != '.' && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}
