package generator

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"devtools/common/testdataspec"
)

// createBulkRandom 生成一批确定性随机参考仓库。
//
// 仓库数量由 -count 控制；每仓文件数与内容都由「种子 + 批次序号 + 仓库序号」
// 派生，同一颗种子重复生成得到完全相同的仓库结构。
func createBulkRandom(ctx context.Context, target string, seed int64, count int) (string, error) {
	batchDir, ordinal, err := allocateNamespace(target, testdataspec.TopicBulkRandom)
	if err != nil {
		return "", err
	}
	if err := ensureDirectory(batchDir); err != nil {
		return "", err
	}

	for index := 0; index < count; index++ {
		repositoryDir := filepath.Join(batchDir, testdataspec.BulkRepoName(index))
		files := bulkRepoFiles(seed, ordinal, index)
		if err := writeRepoFiles(repositoryDir, files); err != nil {
			return "", err
		}
		if err := initRepository(ctx, repositoryDir); err != nil {
			return "", fmt.Errorf("初始化 %s 失败：%w", testdataspec.BulkRepoName(index), err)
		}
		message := fmt.Sprintf("bulk-random: 批次 %d 仓库 %s", ordinal, testdataspec.BulkRepoName(index))
		if err := commitFiles(ctx, repositoryDir, nil, message, firstCommitDate); err != nil {
			return "", err
		}
	}
	return batchDir, nil
}

// bulkRepoFiles 构造一个随机仓库的全部文件。
func bulkRepoFiles(seed int64, batch int, index int) []repoFile {
	label := []string{"bulk-random", strconv.Itoa(batch), strconv.Itoa(index)}
	digest := deriveDigest(seed, label...)
	keyword := "bulk-needle-" + deriveContent(seed, append(label, "needle")...)[:16]

	readme := fmt.Sprintf(`# %s

- 批次：%d
- 序号：%d
- 关键字：%s
`, testdataspec.BulkRepoName(index), batch, index+1, keyword)

	files := []repoFile{{path: "README.md", content: []byte(readme)}}
	fileCount := 3 + int(digest[0]%3)
	for fileIndex := 0; fileIndex < fileCount; fileIndex++ {
		name := fmt.Sprintf("src/data_%02d.txt", fileIndex+1)
		lines := fmt.Sprintf("# %s 数据文件 %d\n", testdataspec.BulkRepoName(index), fileIndex+1)
		for lineIndex := 0; lineIndex < 3; lineIndex++ {
			lines += deriveContent(seed, append(label, "line", strconv.Itoa(fileIndex), strconv.Itoa(lineIndex))...) + "\n"
		}
		files = append(files, repoFile{path: name, content: []byte(lines)})
	}
	return files
}
