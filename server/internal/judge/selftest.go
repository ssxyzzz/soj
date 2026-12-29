package judge

// 自测直跑（v0.23）：在线编程 / 挑战页的「自测」——编译 + 单次运行用户自定义输入。
// 与真实判题的分界：不走 Mongo 判题队列、不留提交记录、不占判题 worker；
// 编译与判题共用 compileGate 串行闸与沙箱客户端，运行并发由 server 层信号量约束。

import (
	"context"
	"io"
	"time"

	"soj/internal/lang"
	"soj/internal/repo"
	"soj/internal/sandbox"
)

// 自测沿用正式判题的输出上限，页面仅拉取和展示开头 64 KiB。
const (
	selfTestShowMax    = 64 << 10
	selfTestClockFloor = 3 * time.Second
)

// SelfTestResult 自测单次运行结果。
type SelfTestResult struct {
	Status    string // 沙箱状态：Accepted / Time Limit Exceeded / ...
	Stdout    string
	Stderr    string
	TimeMS    int
	MemKB     int
	Truncated bool // stdout 超出展示上限被截断
}

// SelfTestRun 编译并按用户输入运行一次。tlMS/memKB 取题目限制；编译失败时
// Status = Compile Error 并带诊断信息（与判题同口径）。
func (j *Judger) SelfTestRun(ctx context.Context, langName, code, input string, tlMS, memKB int) (*SelfTestResult, error) {
	l := lang.Languages[langName]
	fileID := ""
	if l.NeedCompile {
		var status, info string
		var err error
		fileID, status, info, err = j.compile(ctx, l, code)
		if err != nil {
			return nil, err
		}
		if status != "" {
			return &SelfTestResult{Status: repo.StatusCompileError, Stderr: info}, nil
		}
		defer j.releaseFile(fileID)
	}
	cmd := newRunCmd(l.RunArgs, tlMS, memKB)
	cmd.ClockLimit = max(cmd.ClockLimit, int64(selfTestClockFloor))
	r, err := j.runProgram(ctx, cmd, l, fileID, code, sandbox.CopyContent(input), fileIOParams{})
	if err != nil {
		return nil, err
	}
	defer j.releaseResultFiles(r)
	var out string
	if id, ok := r.FileID("stdout"); ok {
		readCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		// 超限时沙箱会多存 1 字节作为 OLE 依据。
		body, err := j.Sandbox.OpenFile(readCtx, id, maxStdout+1)
		if err != nil {
			return nil, err
		}
		defer body.Close()
		data, err := io.ReadAll(io.LimitReader(body, selfTestShowMax+1))
		if err != nil {
			return nil, err
		}
		out = string(data)
	} else {
		out = r.Stdout()
	}
	res := &SelfTestResult{
		Status: r.Status,
		Stdout: out[:min(len(out), selfTestShowMax)],
		Stderr: truncate(r.Stderr(), selfTestShowMax/4),
		TimeMS: int(r.Time / int64(time.Millisecond)),
		MemKB:  int(r.Memory / 1024),
	}
	res.Truncated = len(out) > selfTestShowMax
	return res, nil
}
