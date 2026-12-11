package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"devtools/common/testdataspec"
)

// checkLifecycle 校验确定性、防重追加、安全重置与非法目标拦截。
func (v *verifier) checkLifecycle(ctx context.Context) error {
	cases, err := v.ensureWorkspaceDirectory("cases")
	if err != nil {
		return err
	}
	if err := v.checkDeterminism(ctx, cases); err != nil {
		return err
	}
	if err := v.checkAppend(ctx, cases); err != nil {
		return err
	}
	if err := v.checkReset(ctx, cases); err != nil {
		return err
	}
	return v.checkInvalidTargets(ctx, cases)
}

// checkDeterminism 断言同参数同种子生成的两份目录内容等价。
func (v *verifier) checkDeterminism(ctx context.Context, cases string) error {
	left := filepath.Join(cases, "determinism-left")
	right := filepath.Join(cases, "determinism-right")
	if _, err := v.generateShowcase(ctx, left); err != nil {
		return err
	}
	if _, err := v.generateShowcase(ctx, right); err != nil {
		return err
	}

	leftKey, err := inspectShowcase(left)
	if err != nil {
		return err
	}
	rightKey, err := inspectShowcase(right)
	if err != nil {
		return err
	}
	if leftKey != rightKey {
		return fmt.Errorf("同种子两次生成的画像钥匙不一致")
	}

	leftFingerprint, err := takeFingerprint(left)
	if err != nil {
		return err
	}
	rightFingerprint, err := takeFingerprint(right)
	if err != nil {
		return err
	}
	if err := compareFingerprints(leftFingerprint, rightFingerprint); err != nil {
		return err
	}
	fmt.Printf("[验证] 同种子两份生成内容等价：%d 个文件、%d 个仓库\n",
		len(leftFingerprint.Files), len(leftFingerprint.Heads))
	return nil
}

// checkAppend 断言防重追加不改写既有内容且只写入新命名空间。
func (v *verifier) checkAppend(ctx context.Context, cases string) error {
	target := filepath.Join(cases, "append")
	if _, err := v.generateShowcase(ctx, target); err != nil {
		return err
	}
	before, err := takeFingerprint(target)
	if err != nil {
		return err
	}

	result, err := v.runGenerateJSON(ctx, "generate", "-out", target,
		"-topic", testdataspec.TopicMultiLangRepo, "-append", "-seed", seedArgument())
	if err != nil {
		return err
	}
	if result.Mode != "append" {
		return fmt.Errorf("追加模式 = %q，期望 append", result.Mode)
	}
	if len(result.Created) != 1 {
		return fmt.Errorf("追加创建条目数 = %d，期望 1", len(result.Created))
	}
	appendedName := testdataspec.TopicMultiLangRepo + "-2"
	if filepath.Base(result.Created[0]) != appendedName {
		return fmt.Errorf("追加目录名 = %q，期望 %q", filepath.Base(result.Created[0]), appendedName)
	}

	after, err := takeFingerprint(target)
	if err != nil {
		return err
	}
	if err := ensurePreserved(before, after); err != nil {
		return err
	}
	if err := ensureNewEntriesUnder(before, after, []string{appendedName}); err != nil {
		return err
	}
	if err := inspectRepository(filepath.Join(target, appendedName), nil); err != nil {
		return err
	}

	if err := v.checkAppendBatches(ctx, target); err != nil {
		return err
	}
	fmt.Printf("[验证] 防重追加通过：既有内容零改写，新增 %s\n", appendedName)
	return nil
}

// checkAppendBatches 追加两批随机仓库，断言防重后缀与批次内容差异。
func (v *verifier) checkAppendBatches(ctx context.Context, target string) error {
	first, err := v.runGenerateJSON(ctx, "generate", "-out", target,
		"-topic", testdataspec.TopicBulkRandom, "-count", "2", "-append", "-seed", seedArgument())
	if err != nil {
		return err
	}
	if len(first.Created) != 1 || filepath.Base(first.Created[0]) != testdataspec.TopicBulkRandom {
		return fmt.Errorf("首批随机仓库目录名不正确：%v", first.Created)
	}
	second, err := v.runGenerateJSON(ctx, "generate", "-out", target,
		"-topic", testdataspec.TopicBulkRandom, "-count", "2", "-append", "-seed", seedArgument())
	if err != nil {
		return err
	}
	secondName := testdataspec.TopicBulkRandom + "-2"
	if len(second.Created) != 1 || filepath.Base(second.Created[0]) != secondName {
		return fmt.Errorf("第二批随机仓库没有防重后缀：%v", second.Created)
	}

	firstBatch := filepath.Join(target, testdataspec.TopicBulkRandom)
	secondBatch := filepath.Join(target, secondName)
	if err := inspectBulkBatch(firstBatch, 2); err != nil {
		return err
	}
	if err := inspectBulkBatch(secondBatch, 2); err != nil {
		return err
	}

	firstReadme, err := os.ReadFile(filepath.Join(firstBatch, testdataspec.BulkRepoName(0), "README.md"))
	if err != nil {
		return fmt.Errorf("读取首批 README 失败：%w", err)
	}
	secondReadme, err := os.ReadFile(filepath.Join(secondBatch, testdataspec.BulkRepoName(0), "README.md"))
	if err != nil {
		return fmt.Errorf("读取第二批 README 失败：%w", err)
	}
	if string(firstReadme) == string(secondReadme) {
		return fmt.Errorf("不同批次生成了完全相同的随机仓库内容")
	}
	return nil
}

// inspectBulkBatch 校验一批随机仓库的数量、分支与提交历史。
func inspectBulkBatch(batchDir string, want int) error {
	entries, err := os.ReadDir(batchDir)
	if err != nil {
		return fmt.Errorf("读取随机仓库批次失败：%w", err)
	}
	if len(entries) != want {
		return fmt.Errorf("随机仓库批次 %s 数量 = %d，期望 %d", batchDir, len(entries), want)
	}
	for index := 0; index < want; index++ {
		repositoryDir := filepath.Join(batchDir, testdataspec.BulkRepoName(index))
		branch, err := gitFact(repositoryDir, "rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return err
		}
		if branch != testdataspec.GitBranch {
			return fmt.Errorf("%s 分支 = %q，期望 %s", testdataspec.BulkRepoName(index), branch, testdataspec.GitBranch)
		}
		commits, err := gitFact(repositoryDir, "rev-list", "--count", "HEAD")
		if err != nil {
			return err
		}
		if commits != "1" {
			return fmt.Errorf("%s 提交数 = %q，期望 1", testdataspec.BulkRepoName(index), commits)
		}
	}
	return nil
}

// checkReset 断言重置只作用于带标记的目录，并完成安全重建。
func (v *verifier) checkReset(ctx context.Context, cases string) error {
	foreign := filepath.Join(cases, "reset-foreign")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		return fmt.Errorf("创建陌生目录失败：%w", err)
	}
	keepFile := filepath.Join(foreign, "keep.txt")
	if err := os.WriteFile(keepFile, []byte("keep\n"), 0o644); err != nil {
		return fmt.Errorf("写入陌生目录文件失败：%w", err)
	}
	if _, err := v.expectGeneratorFailure(ctx, "标记",
		"generate", "-out", foreign, "-reset", "-preset", testdataspec.PresetMinimal, "-seed", seedArgument()); err != nil {
		return err
	}
	if _, err := os.Stat(keepFile); err != nil {
		return fmt.Errorf("重置陌生目录破坏了既有内容：%w", err)
	}

	managed := filepath.Join(cases, "reset-managed")
	if _, err := v.generateShowcase(ctx, managed); err != nil {
		return err
	}
	oldKey, err := inspectShowcase(managed)
	if err != nil {
		return err
	}
	stray := filepath.Join(managed, "stray.txt")
	if err := os.WriteFile(stray, []byte("stray\n"), 0o644); err != nil {
		return fmt.Errorf("写入遗留文件失败：%w", err)
	}

	newSeed := testdataspec.DefaultSeed + 7
	result, err := v.runGenerateJSON(ctx, "generate", "-out", managed,
		"-reset", "-preset", testdataspec.PresetMinimal, "-seed", strconv.FormatInt(newSeed, 10))
	if err != nil {
		return err
	}
	if result.Mode != "reset" {
		return fmt.Errorf("动作模式 = %q，期望 reset", result.Mode)
	}
	if err := expectNames("重置后的主题", result.Topics, []string{testdataspec.TopicBasicRepo}); err != nil {
		return err
	}
	if err := ensureAbsent(stray, "重置没有清掉遗留文件"); err != nil {
		return err
	}
	if err := ensureAbsent(filepath.Join(managed, testdataspec.TopicMultiLangRepo), "重置后仍残留旧主题目录"); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(managed, testdataspec.TopicBasicRepo)); err != nil {
		return fmt.Errorf("重置后缺少目标主题目录：%w", err)
	}

	marker, err := readJSONDocument[markerDocument](filepath.Join(managed, testdataspec.MarkerFileName))
	if err != nil {
		return err
	}
	if marker.Seed != newSeed {
		return fmt.Errorf("重置后标记种子 = %d，期望 %d", marker.Seed, newSeed)
	}
	profile, err := readJSONDocument[generatedProfile](filepath.Join(managed, testdataspec.DataDirName, testdataspec.ProfileFileName))
	if err != nil {
		return err
	}
	if err := validateGeneratedKey(profile.Key); err != nil {
		return err
	}
	if profile.Key == oldKey {
		return fmt.Errorf("重置更换种子后画像钥匙没有变化")
	}
	fmt.Println("[验证] 安全重置通过：陌生目录拒绝清空，标记目录完整重建")
	return nil
}

// protectedCase 是一条非法目标拦截用例。
type protectedCase struct {
	label    string
	fragment string
	args     []string
}

// checkInvalidTargets 断言非法目标路径全部被立即拒绝且不产生任何写入。
func (v *verifier) checkInvalidTargets(ctx context.Context, cases string) error {
	nonEmpty, err := prepareNonEmptyDirectory(filepath.Join(cases, "non-empty"))
	if err != nil {
		return err
	}
	plainFile := filepath.Join(cases, "plain-file")
	if err := os.WriteFile(plainFile, []byte("x\n"), 0o644); err != nil {
		return fmt.Errorf("写入普通文件失败：%w", err)
	}

	absoluteRoot, err := filepath.Abs(v.root)
	if err != nil {
		return fmt.Errorf("解析仓库根目录失败：%w", err)
	}
	volumeRoot := filepath.VolumeName(absoluteRoot) + string(os.PathSeparator)
	sourceTreeTarget := filepath.Join(v.root, "docs", "eucli-testdata-should-not-exist")

	baseArgs := func(out string) []string {
		return []string{"generate", "-out", out, "-preset", testdataspec.PresetMinimal, "-seed", seedArgument()}
	}
	protected := []protectedCase{
		{label: "空路径", fragment: "显式指定", args: baseArgs("")},
		{label: "源码树内部", fragment: "源码树", args: baseArgs(sourceTreeTarget)},
		{label: "磁盘根目录", fragment: "磁盘根目录", args: baseArgs(volumeRoot)},
		{label: "非空无标记目录", fragment: "标记", args: baseArgs(nonEmpty)},
		{label: "无标记追加", fragment: "标记", args: append(baseArgs(nonEmpty), "-append")},
		{label: "目标为普通文件", fragment: "不是目录", args: baseArgs(plainFile)},
	}
	mustNotExist := []string{sourceTreeTarget}
	if systemDir, ok := systemDirectoryForTest(); ok {
		systemTarget := filepath.Join(systemDir, "eucli-testdata-should-not-exist")
		mustNotExist = append(mustNotExist, systemTarget)
		protected = append(protected, protectedCase{label: "系统目录", fragment: "系统目录", args: baseArgs(systemTarget)})
	}

	for _, testCase := range protected {
		if _, err := v.expectGeneratorFailure(ctx, testCase.fragment, testCase.args...); err != nil {
			return fmt.Errorf("%s 拦截失败：%w", testCase.label, err)
		}
	}
	for _, path := range mustNotExist {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("受保护目标被意外创建：%s", path)
		}
	}
	fmt.Printf("[验证] 非法目标拦截通过：%d 类受保护路径全部立即失败\n", len(protected))
	return nil
}

// ensureAbsent 断言路径已经不存在。
func ensureAbsent(path string, label string) error {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s：%w", label, err)
	}
	return fmt.Errorf("%s：路径仍然存在", label)
}

// prepareNonEmptyDirectory 造一个带文件的非空目录。
func prepareNonEmptyDirectory(path string) (string, error) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", fmt.Errorf("创建非空目录失败：%w", err)
	}
	if err := os.WriteFile(filepath.Join(path, "file.txt"), []byte("x\n"), 0o644); err != nil {
		return "", fmt.Errorf("写入非空目录文件失败：%w", err)
	}
	return path, nil
}

// systemDirectoryForTest 返回一个可用的系统目录，用于负向拦截演练。
func systemDirectoryForTest() (string, bool) {
	if root := strings.TrimSpace(os.Getenv("SystemRoot")); root != "" {
		return root, true
	}
	if runtime.GOOS != "windows" {
		for _, candidate := range []string{"/etc", "/usr"} {
			if info, err := os.Stat(candidate); err == nil && info.IsDir() {
				return candidate, true
			}
		}
	}
	return "", false
}

// generateShowcase 以默认种子生成一份 showcase 场景包。
func (v *verifier) generateShowcase(ctx context.Context, out string) (generateResult, error) {
	return v.runGenerateJSON(ctx, "generate", "-out", out,
		"-preset", testdataspec.PresetShowcase,
		"-seed", seedArgument(),
		"-count", countArgument())
}

// seedArgument 返回默认种子的字符串形式。
func seedArgument() string {
	return strconv.FormatInt(testdataspec.DefaultSeed, 10)
}

// countArgument 返回默认数量的字符串形式。
func countArgument() string {
	return strconv.Itoa(testdataspec.DefaultCount)
}
