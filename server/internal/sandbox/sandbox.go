// Package sandbox 是 go-judge (criyle/go-judge) REST API 的最小客户端。
// 接口契约见官方文档: https://docs.goj.ac
package sandbox

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// File 按下标绑定文件描述符。只有显式传 pipe:true 的收集器才在选手进程外排空输出。
// 省略时 go-judge 默认让选手写 tmpfs，文件页会计入选手内存。
type File struct {
	Pipe    bool    `json:"pipe,omitempty"`
	FileID  string  `json:"fileId,omitempty"`
	Content *string `json:"content,omitempty"`
	Name    string  `json:"name,omitempty"`
	Max     *int64  `json:"max,omitempty"`
}

// Stdin 以给定内容作为程序的标准输入（内容为空也必须显式传 "content": ""，
// 空对象会被沙箱以 400 拒绝）。
func Stdin(content string) File { return File{Content: &content} }

// Pipe 将输出经管道交给 go-judge 收集。max 限制累计字节数。
func Pipe(name string, max int64) File { return File{Name: name, Max: &max, Pipe: true} }

// Null 不指定的 fd（JSON 序列化为 null）：交互题里由 pipeMapping 接管 stdin/stdout 时用。
func Null() File { return File{} }

// MarshalJSON 零值 File 输出 null——go-judge 对映射接管的 fd 要求未指定而非空对象。
func (f File) MarshalJSON() ([]byte, error) {
	if f.Content == nil && f.Name == "" && f.Max == nil && f.FileID == "" {
		return []byte("null"), nil
	}
	type alias File
	return json.Marshal(alias(f))
}

// CopyFile 为 copyIn 提供内容、缓存文件编号或符号链接，三选一。
// Content 与 File.Content 同理用指针：string+omitempty 会把「空内容的合法拷入」
// （如文件 IO 模式下 0 字节的测试点输入）整个丢成 {}，被沙箱以 400 拒绝
// （2026-10-27 比赛文件 IO 判题 System Error 的根因）。经 CopyContent 构造。
type CopyFile struct {
	Symlink string  `json:"symlink,omitempty"`
	Content *string `json:"content,omitempty"`
	FileID  string  `json:"fileId,omitempty"`
}

// CopyContent 以给定内容拷入文件（内容为空也必须显式带 "content": ""）。
func CopyContent(content string) CopyFile { return CopyFile{Content: &content} }

type Cmd struct {
	Args          []string            `json:"args"`
	Env           []string            `json:"env,omitempty"`
	Files         []File              `json:"files"`                 // [0]=stdin [1]=stdout [2]=stderr
	CPULimit      int64               `json:"cpuLimit,omitempty"`    // 纳秒
	ClockLimit    int64               `json:"clockLimit,omitempty"`  // 墙钟时间，防 sleep 绕过 cpuLimit
	MemoryLimit   int64               `json:"memoryLimit,omitempty"` // 字节
	StackLimit    int64               `json:"stackLimit,omitempty"`  // 字节，运行时与 MemoryLimit 相同，编译时留零继承沙箱默认值
	ProcLimit     int64               `json:"procLimit,omitempty"`
	CopyIn        map[string]CopyFile `json:"copyIn,omitempty"`
	CopyOut       []string            `json:"copyOut,omitempty"`
	CopyOutCached []string            `json:"copyOutCached,omitempty"` // 编译产物与大输出以 fileId 形式缓存
}

// FileError 由 go-judge 指明错误所在的输出流。
type FileError struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Result 中 Time 为纳秒、Memory 为字节（go-judge 约定）；
// Status 取值: Accepted / Time Limit Exceeded / Memory Limit Exceeded /
// Output Limit Exceeded / Non Zero Exit Status / Signalled / File Error /
// Dangerous Syscall / Internal Error（其中 Accepted 表示退出码为 0 且未超限）。
type Result struct {
	FileErrors []FileError `json:"fileError"`
	Status     string      `json:"status"`
	ExitStatus int         `json:"exitStatus"`
	// Error go-judge 附加的错误说明：File Error 时给出根因（如文件仓库写满的
	// "no space left on device"）。此前不解析，File Error 只报状态不报原因，
	// 生产排查只能登机看 /dev/shm——2026-11-15 实锤后随缓存泄漏修复一并接上。
	Error   string            `json:"error"`
	Time    int64             `json:"time"`
	Memory  int64             `json:"memory"`
	Files   map[string]string `json:"files"`
	FileIDs map[string]string `json:"fileIds"`
}

// StaleFileID 判断沙箱错误是否指向某缓存产物丢失：copyIn 引用已删除/过期的 fileId
// 时，go-judge 以 HTTP 错误（而非结果态 File Error）返回
// `file does not exist with id "xxx": file not found`。判题侧据此触发失效重编
// （checker/interactor 的题目级缓存产物），与结果态 File Error 兜底同口径。
func StaleFileID(err error, fileID string) bool {
	if err == nil || fileID == "" {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, fileID) &&
		(strings.Contains(msg, "file does not exist") || strings.Contains(msg, "file not found"))
}

// Stdout / Stderr 取出管道收集的输出内容。
func (r *Result) Stdout() string { return DecodeContent(r.Files["stdout"]) }

func (r *Result) Stderr() string { return DecodeContent(r.Files["stderr"]) }

// File 取出 CopyOut 收集的具名文件内容（文件 IO 模式的考生输出）。
func (r *Result) File(name string) string { return DecodeContent(r.Files[name]) }

// HasFile 该具名文件是否被实际收集到（文件 IO 模式判断考生是否生成了输出文件）。
func (r *Result) HasFile(name string) bool {
	_, ok := r.Files[name]
	return ok
}

// FileID 取 copyOutCached 缓存文件的 fileId（大输出走沙箱文件形态时使用）。
func (r *Result) FileID(name string) (string, bool) {
	id, ok := r.FileIDs[name]
	return id, ok
}

// MemoryBudget 为一次 /run 预留所有并行命令的内存，成功时返回释放函数。
type MemoryBudget interface {
	Reserve(ctx context.Context, bytes int64, runMax time.Duration) (func(), error)
}

type Client struct {
	baseURL string
	http    *http.Client
	Budget  MemoryBudget
}

func New(addr string) *Client {
	return &Client{
		baseURL: strings.TrimRight(addr, "/"),
		http:    &http.Client{Timeout: 120 * time.Second},
	}
}

// Available 探测沙箱是否可达（任何 HTTP 响应都视为可用）。
func (c *Client) Available(ctx context.Context) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/version", nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}

// PipeIndex 指向某条 cmd 的某个 fd（0=stdin 1=stdout 2=stderr）。
type PipeIndex struct {
	Index int `json:"index"`
	Fd    int `json:"fd"`
}

// PipeMap 进程间直连管道：In 为写入端（生产），Out 为读取端（消费）。
// 交互题用它把选手 stdout 接交互器 stdin、交互器 stdout 接选手 stdin；
// 此时对应 Files 槽位传 nil（由映射接管）。
type PipeMap struct {
	In  PipeIndex `json:"in"`
	Out PipeIndex `json:"out"`
}

// Run 单/多 cmd 执行（无进程间管道）。
func (c *Client) Run(ctx context.Context, cmds []Cmd) ([]Result, error) {
	return c.RunPiped(ctx, cmds, nil)
}

// RunPiped 带 pipeMapping 的执行（多 cmd 互相通信，交互题判题用）。
func (c *Client) RunPiped(ctx context.Context, cmds []Cmd, pipes []PipeMap) ([]Result, error) {
	// 交互器和选手必须同时取得额度，逐个申请会出现双方各占一半、互相等待。
	// 栈已计入各自的内存限制。编译和校验器分次调用，分别预留、释放。
	var bytesNeeded, clock int64
	for _, cmd := range cmds {
		if cmd.MemoryLimit <= 0 || cmd.MemoryLimit > math.MaxInt64-bytesNeeded {
			return nil, fmt.Errorf("沙箱命令内存上限无效")
		}
		bytesNeeded += cmd.MemoryLimit
		// 大输出经管道写入磁盘文件仓库。按最坏写入量为在途页缓存留额，
		// 不把额度加进选手的 memoryLimit。编译产物及小诊断走容器预留。
		for _, f := range cmd.Files {
			if !f.Pipe || f.Max == nil || !slices.Contains(cmd.CopyOutCached, f.Name) {
				continue
			}
			if *f.Max <= 0 || *f.Max > math.MaxInt64-bytesNeeded {
				return nil, fmt.Errorf("沙箱输出预算无效")
			}
			bytesNeeded += *f.Max
		}
		clock = max(clock, cmd.ClockLimit)
	}
	// 墙钟加调度和 IO 余量，排队时间不占执行时限，调用方的取消仍优先。
	runMax := c.http.Timeout
	if clock > 0 && time.Duration(clock) < runMax-15*time.Second {
		runMax = time.Duration(clock) + 15*time.Second
	}
	if c.Budget != nil {
		release, err := c.Budget.Reserve(ctx, bytesNeeded, runMax)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	ctx, cancel := context.WithTimeout(ctx, runMax)
	defer cancel()
	payload := map[string]any{"cmd": cmds}
	if len(pipes) > 0 {
		payload["pipeMapping"] = pipes
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if os.Getenv("SOJ_DEBUG") != "" {
		slog.Info("沙箱请求（SOJ_DEBUG）", "component", "sandbox", "body", truncate(string(body), 4096))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/run", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// 两个进程各可有 1 MiB 诊断，JSON 转义最坏每字节 6 字节。答案始终走文件。
	const maxReply = 13 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if len(data) > maxReply {
		return nil, fmt.Errorf("沙箱响应超过上限")
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("沙箱返回 %d: %s", resp.StatusCode, truncate(string(data), 512))
	}

	// 正常返回结果数组；兼容 {"results": []} 包装格式
	var arr []Result
	if err := json.Unmarshal(data, &arr); err == nil {
		return arr, nil
	}
	var obj struct {
		Results []Result `json:"results"`
	}
	if err := json.Unmarshal(data, &obj); err == nil && len(obj.Results) > 0 {
		return obj.Results, nil
	}
	return nil, fmt.Errorf("无法解析沙箱响应: %s", truncate(string(data), 512))
}

// OpenFile 打开缓存文件的原始响应流。调用方负责关闭并在外层释放 fileId。
func (c *Client) OpenFile(ctx context.Context, fileID string, max int64) (io.ReadCloser, error) {
	if max < 0 || max == math.MaxInt64 {
		return nil, errors.New("沙箱读取上限无效")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/file/"+url.PathEscape(fileID), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("拉取沙箱文件返回 %d", resp.StatusCode)
	}
	if resp.ContentLength > max {
		resp.Body.Close()
		return nil, ErrOutputTooLarge
	}
	return &outputStream{ReadCloser: resp.Body, remaining: max}, nil
}

var ErrOutputTooLarge = errors.New("沙箱输出超过上限")

// 也校验无 Content-Length 的响应。恰好读满时仍允许 EOF。
type outputStream struct {
	io.ReadCloser
	remaining int64
}

func (s *outputStream) Read(buf []byte) (int, error) {
	n, err := s.ReadCloser.Read(buf[:min(int64(len(buf)), s.remaining+1)])
	if int64(n) > s.remaining {
		return 0, ErrOutputTooLarge
	}
	s.remaining -= int64(n)
	return n, err
}

// UploadFile 以一段固定的 multipart 头尾包住有界数据流，避免把大文件复制进 JSON。
// 调用方持有返回的临时 fileId，使用完毕后删除。
func (c *Client) UploadFile(ctx context.Context, src io.Reader, size int64) (string, error) {
	var envelope bytes.Buffer
	mw := multipart.NewWriter(&envelope)
	if _, err := mw.CreateFormFile("file", "data"); err != nil {
		return "", err
	}
	split := envelope.Len()
	if err := mw.Close(); err != nil {
		return "", err
	}
	header, tail := envelope.Bytes()[:split], envelope.Bytes()[split:]
	body := io.MultiReader(bytes.NewReader(header), io.LimitReader(src, size), bytes.NewReader(tail))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/file", body)
	if err != nil {
		return "", err
	}
	req.ContentLength = size + int64(envelope.Len())
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("上传沙箱文件返回 %d", resp.StatusCode)
	}
	var id string
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&id); err != nil || id == "" {
		return "", fmt.Errorf("沙箱未返回文件编号")
	}
	return id, nil
}

// DeleteFile 释放临时数据、编译产物或输出缓存。
func (c *Client) DeleteFile(ctx context.Context, fileID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+"/file/"+url.PathEscape(fileID), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("删除沙箱文件返回 %d", resp.StatusCode)
	}
	return nil
}

// DecodeContent 解码 go-judge files map 中的内容（base64 编码）。
// 做一次回编校验，避免把恰好长得像 base64 的明文错误解码。
func DecodeContent(s string) string {
	if s == "" {
		return s
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && base64.StdEncoding.EncodeToString(b) == s {
		return string(b)
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
