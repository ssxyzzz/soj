package judge

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"time"

	"soj/internal/sandbox"
	"soj/internal/testdata"
)

// 小输入随命令发送，大输入和 SPJ 的大答案通过文件仓库流式传输。
// 普通比对不上传标准答案。临时文件由使用它的测试点释放。
func (j *Judger) stageData(ctx context.Context, pid int64, name string, size int64) (sandbox.CopyFile, error) {
	f, err := j.Provider.Open(pid, name)
	if err != nil {
		return sandbox.CopyFile{}, err
	}
	defer f.Close()
	if st, ok := f.(interface{ Stat() (fs.FileInfo, error) }); ok {
		info, err := st.Stat()
		if err != nil {
			return sandbox.CopyFile{}, err
		}
		size = info.Size()
	}
	const inline = 1 << 20
	if size > testdata.MaxFileBytes {
		return sandbox.CopyFile{}, testdata.ErrFileTooLarge
	}
	if size > inline {
		uploadCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		id, err := j.Sandbox.UploadFile(uploadCtx, f, size)
		if err != nil {
			return sandbox.CopyFile{}, fmt.Errorf("上传测试数据失败: %w", err)
		}
		return sandbox.CopyFile{FileID: id}, nil
	}
	data, err := io.ReadAll(io.LimitReader(f, inline+1))
	if err != nil {
		return sandbox.CopyFile{}, err
	}
	if len(data) > inline {
		return sandbox.CopyFile{}, fmt.Errorf("测试数据实际大小与清单不符")
	}
	return sandbox.CopyContent(string(data)), nil
}

// 文件仓库中的只读数据直接绑定到本次命令的 fd。绕开 /w 的 tmpfs 容量，
// 校验器仍能按 testlib 的文件名打开、定位和读取输入、考生输出、标准答案。
func bindData(cmd *sandbox.Cmd, name string, src sandbox.CopyFile) {
	if src.FileID == "" {
		cmd.CopyIn[name] = src
		return
	}
	cmd.CopyIn[name] = descriptorLink(len(cmd.Files))
	cmd.Files = append(cmd.Files, sandbox.File{FileID: src.FileID})
}

func descriptorLink(fd int) sandbox.CopyFile {
	return sandbox.CopyFile{Symlink: "/proc/self/fd/" + strconv.Itoa(fd)}
}

func (j *Judger) releaseData(src sandbox.CopyFile) {
	if src.FileID != "" {
		j.releaseFile(src.FileID)
	}
}
