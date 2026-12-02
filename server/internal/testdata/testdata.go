// Package testdata 实现评测数据的存储层。
//
// 设计约定：数据库只存元数据（文件清单/大小/sha256），测试数据本体放文件存储，
// 判题时逐测试点按需读取。读取层抽象为 Provider 接口，
// v0.2 实现 LocalFS；日后换 S3/MinIO 只需新增实现，评测流程不动。
// 卷内布局（v0.15 起）：data/<原始文件名>（数据对 + config.yaml + 附属文件）。
package testdata

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// Provider 评测数据存储接口。relPath 使用正斜杠相对路径，如 "cases/1/in"。
type Provider interface {
	Open(problemID int64, relPath string) (io.ReadCloser, error)
	WriteFile(problemID int64, relPath string, data []byte) error
	Delete(problemID int64, relPath string) error
	RemoveDir(problemID int64, relPath string) error
	// Walk 遍历题目数据卷内全部文件（数据包下载打包用），fn 收到正斜杠相对路径。
	Walk(problemID int64, fn func(relPath string) error) error
}

// LocalFS 本地文件系统实现，目录布局: <Root>/<problemID>/<relPath>。
type LocalFS struct {
	Root string
}

func NewLocalFS(root string) *LocalFS { return &LocalFS{Root: root} }

func (p *LocalFS) path(problemID int64, relPath string) (string, error) {
	if path.Clean(relPath) != relPath || strings.HasPrefix(relPath, "/") || containsDotDot(relPath) {
		return "", os.ErrInvalid
	}
	return filepath.Join(p.Root, strconv.FormatInt(problemID, 10), filepath.FromSlash(relPath)), nil
}

func containsDotDot(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func (p *LocalFS) Open(problemID int64, relPath string) (io.ReadCloser, error) {
	full, err := p.path(problemID, relPath)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

// Delete 删除卷内单个文件（校验器移除等场景）；文件不存在视为成功。
func (p *LocalFS) Delete(problemID int64, relPath string) error {
	full, err := p.path(problemID, relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// RemoveDir 删除卷内目录及其全部内容（替换测试数据时清理旧测试点目录）；
// 目录不存在视为成功。
func (p *LocalFS) RemoveDir(problemID int64, relPath string) error {
	full, err := p.path(problemID, relPath)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(full); err != nil {
		return err
	}
	return nil
}

// Walk 遍历题目数据卷内全部文件并回调相对路径（LocalFS：目录树先序遍历，路径正斜杠）。
// 目录不存在（题目暂无数据）时不回调、不报错。
func (p *LocalFS) Walk(problemID int64, fn func(relPath string) error) error {
	root := filepath.Join(p.Root, strconv.FormatInt(problemID, 10))
	return filepath.WalkDir(root, func(full string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		return fn(filepath.ToSlash(rel))
	})
}

func (p *LocalFS) WriteFile(problemID int64, relPath string, data []byte) error {
	full, err := p.path(problemID, relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

// MaxFileBytes 数据卷内单个文件的大小上限（v0.103 安全加固批）：判题、AI 助教、模板读取都把
// 整个文件读进内存，此前 ReadAll 无界——导入整包上限放到 10GB 后，一个超大测试点就能把
// 1g 内存上限的判题 / web 容器撑爆。取 256MB：现存最大测试点 143MB，留近一倍余量。
// 导入 / 上传侧（repo.collectDataDir）超限即拒；本包读取侧超限报 ErrFileTooLarge、不读进内存。
const MaxFileBytes = 256 << 20

// ErrFileTooLarge 文件超过 MaxFileBytes。
var ErrFileTooLarge = errors.New("文件超过单文件上限 256MB")

// ReadAll 读取一个小文件的全部内容（测试点输入/答案通常在 MB 级以内）。
// 有界读取：先看文件大小（os.File 可直接取），再以 MaxFileBytes+1 的读取上限兜底（防读取
// 期间文件被替换变大）；超限返回 ErrFileTooLarge。
func ReadAll(p Provider, problemID int64, relPath string) ([]byte, error) {
	f, err := p.Open(problemID, relPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if st, ok := f.(interface{ Stat() (fs.FileInfo, error) }); ok {
		if info, err := st.Stat(); err == nil && info.Size() > MaxFileBytes {
			return nil, ErrFileTooLarge
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxFileBytes {
		return nil, ErrFileTooLarge
	}
	return data, nil
}
