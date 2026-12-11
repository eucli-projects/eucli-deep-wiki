package vault

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"
)

// ArchiveLimits 控制单次导出的体积与条目数。
type ArchiveLimits struct {
	MaxBytes   int64
	MaxEntries int
}

// DefaultArchiveLimits 是导出功能的默认上限。
func DefaultArchiveLimits() ArchiveLimits {
	return ArchiveLimits{MaxBytes: 512 << 20, MaxEntries: 20000}
}

// 支持的打包格式。
const (
	FormatZip   = "zip"
	FormatTarGz = "tar.gz"
)

// ArchiveTarget 指定要导出的仓库与路径，Path 为空表示整个仓库。
type ArchiveTarget struct {
	Repo string
	Path string
}

// ErrArchiveTooLarge 表示导出内容超过上限。
var ErrArchiveTooLarge = fmt.Errorf("archive exceeds size limit")

// ValidateTargets 在写响应头之前确认目标都存在，避免错误被提前提交成 200。
func (v *Vault) ValidateTargets(targets []ArchiveTarget) error {
	for _, target := range targets {
		rel, err := cleanPath(target.Path)
		if err != nil {
			return err
		}
		root, err := v.open(target.Repo)
		if err != nil {
			return err
		}
		_, statErr := root.Stat(rel)
		_ = root.Close()
		if statErr != nil {
			return describe(statErr)
		}
	}
	return nil
}

// WriteArchive 把若干目标边读边写成压缩包。
func (v *Vault) WriteArchive(targets []ArchiveTarget, format string, w io.Writer) error {
	if len(targets) == 0 {
		return ErrInvalidPath
	}

	switch format {
	case FormatTarGz:
		return v.writeTarGz(targets, w)
	default:
		return v.writeZip(targets, w)
	}
}

type archiveEntry struct {
	name    string
	modTime time.Time
	content []byte
}

// collect 遍历目标，按统一规则产出条目；超出上限即停止。
func (v *Vault) collect(targets []ArchiveTarget, handle func(archiveEntry) error) error {
	collector := &archiveCollector{
		vault:  v,
		limits: v.archiveLimits,
		seen:   make(map[string]struct{}),
		emit:   handle,
	}
	for _, target := range targets {
		if err := collector.collectTarget(target); err != nil {
			return err
		}
	}
	return nil
}

// archiveCollector 在多个目标之间共享去重集合与体积、条目配额。
type archiveCollector struct {
	vault   *Vault
	limits  ArchiveLimits
	seen    map[string]struct{}
	bytes   int64
	entries int
	emit    func(archiveEntry) error
}

// collectTarget 打开一个目标：单文件直接读取，目录交给 WalkDir 逐项产出。
func (collector *archiveCollector) collectTarget(target ArchiveTarget) error {
	rel, err := cleanPath(target.Path)
	if err != nil {
		return err
	}
	root, err := collector.vault.open(target.Repo)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	info, err := root.Stat(rel)
	if err != nil {
		return describe(err)
	}
	if !info.IsDir() {
		content, err := collector.vault.readWithinRoot(root, rel)
		if err != nil {
			return err
		}
		return collector.emitContent(archiveName(target.Repo, rel), info.ModTime(), content)
	}
	return collector.walkTarget(root, target.Repo, rel)
}

// walkTarget 遍历目录；.git 目录与文件一律排除。
func (collector *archiveCollector) walkTarget(root *os.Root, repo string, rel string) error {
	return fs.WalkDir(root.FS(), rel, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Name() == ".git" {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if collector.entries >= collector.limits.MaxEntries || collector.bytes >= collector.limits.MaxBytes {
			return ErrArchiveTooLarge
		}
		content, err := collector.vault.readWithinRoot(root, current)
		if err != nil {
			return err
		}
		modTime := time.Time{}
		if info, infoErr := entry.Info(); infoErr == nil {
			modTime = info.ModTime()
		}
		return collector.emitContent(archiveName(repo, current), modTime, content)
	})
}

// emitContent 先记体积、再去重、最后交给上层写入；重名条目只保留第一次。
func (collector *archiveCollector) emitContent(name string, modTime time.Time, content []byte) error {
	collector.bytes += int64(len(content))
	if collector.bytes > collector.limits.MaxBytes {
		return ErrArchiveTooLarge
	}
	if _, exists := collector.seen[name]; exists {
		return nil
	}
	collector.seen[name] = struct{}{}
	collector.entries++
	return collector.emit(archiveEntry{name: name, modTime: modTime, content: content})
}

func archiveName(repo string, rel string) string {
	cleaned := strings.TrimPrefix(path.Clean(rel), "./")
	if cleaned == "." || cleaned == "" {
		return repo + "/"
	}
	return repo + "/" + cleaned
}

func (v *Vault) writeZip(targets []ArchiveTarget, w io.Writer) error {
	writer := zip.NewWriter(w)
	err := v.collect(targets, func(entry archiveEntry) error {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		if !entry.modTime.IsZero() {
			header.Modified = entry.modTime
		}
		file, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = file.Write(entry.content)
		return err
	})
	if err != nil {
		return err
	}
	return writer.Close()
}

func (v *Vault) writeTarGz(targets []ArchiveTarget, w io.Writer) error {
	compressed := gzip.NewWriter(w)
	writer := tar.NewWriter(compressed)

	err := v.collect(targets, func(entry archiveEntry) error {
		header := &tar.Header{
			Name: entry.name,
			Mode: 0o644,
			Size: int64(len(entry.content)),
		}
		if !entry.modTime.IsZero() {
			header.ModTime = entry.modTime
		}
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		_, err := writer.Write(entry.content)
		return err
	})
	if err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return compressed.Close()
}

// readWithinRoot 在受控根目录内读取整个文件。
func (v *Vault) readWithinRoot(root *os.Root, rel string) ([]byte, error) {
	handle, err := root.Open(rel)
	if err != nil {
		return nil, describe(err)
	}
	defer func() { _ = handle.Close() }()

	info, err := handle.Stat()
	if err != nil {
		return nil, describe(err)
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	return io.ReadAll(io.LimitReader(handle, v.limits.MaxFileBytes))
}
