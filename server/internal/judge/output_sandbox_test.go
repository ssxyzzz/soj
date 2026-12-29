package judge

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"soj/internal/lang"
	"soj/internal/repo"
	"soj/internal/sandbox"
	"soj/internal/testdata"
)

func testOutputJudge(t *testing.T) *Judger {
	t.Helper()
	j := &Judger{Sandbox: sandbox.New(testSandboxAddr()), Provider: testdata.NewLocalFS(t.TempDir())}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if !j.Sandbox.Available(ctx) {
		t.Skip("本地沙箱不可达")
	}
	return j
}

func TestOutputSandbox(t *testing.T) {
	j := testOutputJudge(t)
	p := &repo.Problem{ID: 1, TimeLimitMS: 3000, MemoryLimitKB: 32 << 10}
	tc := repo.CaseMeta{Index: 1, InName: "in", AnsName: "ans"}
	fio := fileIOParams{enabled: true, inName: "test.in", outName: "test.out"}
	if err := j.Provider.WriteFile(p.ID, tc.InName, []byte("xyz\n")); err != nil {
		t.Fatal(err)
	}
	if err := j.Provider.WriteFile(p.ID, tc.AnsName, []byte("xyz\n")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, code, verdict string
		file                bool
	}{
		{"标准输入输出", "print(input())", "AC", false},
		{"文件与标准输出隔离", "print('noise');open('test.out','w').write(open('test.in').read())", "AC", true},
		{"只写标准输出", "print('xyz')", "WA", true},
		{"写错文件名", "open('bad.out','w').write('xyz')", "WA", true},
		{"空文件", "open('test.out','w').close()", "WA", true},
		{"先超限再异常退出", "import sys;sys.stderr.write('x'*(1024*1024+1));sys.exit(1)", "OLE", false},
		{"程序错误", "raise RuntimeError('stop')", "RE", false},
		{"错误输出超限", "import sys;sys.stderr.write('x'*(1024*1024+1))", "OLE", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			mode := fileIOParams{}
			if c.file {
				mode = fio
			}
			r, in, err := j.runOne(t.Context(), lang.Languages["python3"], "", c.code, tc, p, mode)
			if err != nil {
				t.Fatal(err)
			}
			status, final, why, err := j.judgeCase(t.Context(), tc, r, in, p, newOutputComparer(p), nil, mode)
			if err != nil || status != c.verdict || (status == "OLE" && (final != repo.StatusOLE || !strings.Contains(why, "1 MiB"))) {
				t.Fatalf("判定 %q %q %q %v", status, final, why, err)
			}
			for _, id := range r.FileIDs {
				if f, err := j.Sandbox.OpenFile(t.Context(), id, maxStdout+1); err == nil {
					f.Close()
					t.Error("未释放沙箱输出")
				}
			}
		})
	}
	for _, n := range []int{selfTestShowMax, selfTestShowMax + 1, 2 << 20} {
		r, err := j.SelfTestRun(t.Context(), "python3", fmt.Sprintf("import sys;sys.stdout.write('x'*%d)", n), "", 3000, 64<<10)
		if err != nil || r.Status != "Accepted" || r.Truncated != (n > selfTestShowMax) || r.Stdout != strings.Repeat("x", selfTestShowMax) {
			t.Fatalf("自测输出 %d 字节，截断或判定异常 %v", n, err)
		}
	}
}

// 使用真实 fileId 经 fd 绑定给 checker。大输入在判题、校验两次执行时均须可重新打开。
func TestCheckerStreamSandbox(t *testing.T) {
	j := testOutputJudge(t)
	tc := repo.CaseMeta{Index: 1, InName: "in", AnsName: "ans"}
	p := &repo.Problem{ID: 1, TimeLimitMS: 4000, MemoryLimitKB: 64 << 10, CheckerFile: "checker.cpp"}
	checker := `#include <cstdio>
int main(int argc, char** argv) {
    for (int i=1; i<=3; ++i) {
        auto f = fopen(argv[i],"rb");
        if (!f || fgetc(f)!='A' || fseek(f,-1,SEEK_END) || ftell(f)!=2097153 || fgetc(f)!='Z') return 1;
        fclose(f);
    }
}`
	id, status, info, err := j.compile(t.Context(), lang.Languages["cpp"], checker)
	if err != nil || status != "" {
		t.Fatal(err, status, info)
	}
	defer j.releaseFile(id)
	p.CheckerFileID = id
	data := []byte("A" + strings.Repeat("x", 2<<20) + "Z")
	for _, name := range []string{tc.InName, tc.AnsName} {
		if err := j.Provider.WriteFile(1, name, data); err != nil {
			t.Fatal(err)
		}
	}
	for _, fio := range []fileIOParams{{}, {enabled: true, inName: "a.in", outName: "a.out"}} {
		src := "import sys;sys.stdout.buffer.write(sys.stdin.buffer.read())"
		if fio.enabled {
			src = "open('a.out','wb').write(open('a.in','rb').read())"
		}
		r, in, err := j.runOne(t.Context(), lang.Languages["python3"], "", src, tc, p, fio)
		if err != nil {
			t.Fatal(err)
		}
		st, _, msg, err := j.judgeCase(t.Context(), tc, r, in, p, newOutputComparer(p), j.checkerRunnerFor(p), fio)
		if err != nil || st != "AC" {
			t.Fatalf("file=%v %s %s %v", fio.enabled, st, msg, err)
		}
	}
}

// 压力用例需写入约 1 GiB 磁盘缓存。在本机用 SOJ_TEST_LARGE_OUTPUT=1 显式启用。
func TestLargeOutputSandbox(t *testing.T) {
	if os.Getenv("SOJ_TEST_LARGE_OUTPUT") != "1" {
		t.Skip("未启用大输出压力用例")
	}
	j := testOutputJudge(t)
	p := &repo.Problem{ID: 1, TimeLimitMS: 8000, MemoryLimitKB: 32 << 10}
	tc := repo.CaseMeta{Index: 1, InName: "in", AnsName: "ans"}
	for _, name := range []string{tc.InName, tc.AnsName} {
		if err := j.Provider.WriteFile(1, name, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, fio := range []fileIOParams{{}, {enabled: true, inName: "a.in", outName: "a.out"}} {
		dest := "sys.stdout.buffer"
		if fio.enabled {
			dest = "open('a.out','wb')"
		}
		for _, extra := range []int{0, 1} {
			// 256 MiB 纯行尾空白应与空答案等价，强制完整读取，超出一个字节须报 OLE。
			src := fmt.Sprintf("import sys\nf=%s\nb=b' '*65536\nfor _ in range(4096):f.write(b)\nf.write(b' '*%d)", dest, extra)
			r, in, err := j.runOne(t.Context(), lang.Languages["python3"], "", src, tc, p, fio)
			if err != nil {
				t.Fatal(err)
			}
			st, final, msg, err := j.judgeCase(t.Context(), tc, r, in, p, newOutputComparer(p), nil, fio)
			t.Logf("file=%v extra=%d %s %q %d KiB %v", fio.enabled, extra, st, msg, r.Memory>>10, err)
			if err != nil || (extra == 0 && st != "AC") || (extra == 1 && (st != "OLE" || final != repo.StatusOLE)) {
				t.Fail()
			}
		}
		src := "a=bytearray(96<<20)"
		r, in, err := j.runOne(t.Context(), lang.Languages["python3"], "", src, tc, p, fio)
		if err != nil {
			t.Fatal(err)
		}
		st, final, _, err := j.judgeCase(t.Context(), tc, r, in, p, newOutputComparer(p), nil, fio)
		if err != nil || st != "MLE" || final != repo.StatusMLE {
			t.Errorf("真实超内存判为 %q %v", st, err)
		}
	}
}
