package judge

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"soj/internal/lang"
	"soj/internal/repo"
	"soj/internal/sandbox"
	"soj/internal/testdata"
)

// 在 /run 边界核对每条命令，避免只测构造器而漏掉实际调用路径。
func TestStackLimitWire(t *testing.T) {
	cpp := lang.Languages["cpp"]
	const ms = 500
	judger := func(t *testing.T, count, kb int, clock time.Duration, compile bool) *Judger {
		t.Helper()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Cmd []struct {
					Memory int64           `json:"memoryLimit"`
					Stack  json.RawMessage `json:"stackLimit"`
					Clock  int64           `json:"clockLimit"`
				} `json:"cmd"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Cmd) != count {
				t.Errorf("期望 %d 条命令，收到 %d 条，解码错误 %v", count, len(req.Cmd), err)
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			results := make([]sandbox.Result, count)
			for i, cmd := range req.Cmd {
				if cmd.Memory != int64(kb)<<10 || cmd.Clock != int64(clock) {
					t.Errorf("cmd[%d] 内存 %d，墙钟 %d，期望 %d KiB、%v", i, cmd.Memory, cmd.Clock, kb, clock)
				}
				results[i].Status = "Accepted"
				if compile {
					if cmd.Stack != nil {
						t.Errorf("编译命令应省略 stackLimit，得到 %s", cmd.Stack)
					}
					results[i].FileIDs = map[string]string{"main": "binary"}
					continue
				}
				var stack int64
				if err := json.Unmarshal(cmd.Stack, &stack); err != nil || stack != cmd.Memory {
					t.Errorf("cmd[%d] stackLimit=%s，期望与 memoryLimit=%d 相同", i, cmd.Stack, cmd.Memory)
				}
			}
			_ = json.NewEncoder(w).Encode(results)
		}))
		t.Cleanup(srv.Close)
		return &Judger{Sandbox: sandbox.New(srv.URL)}
	}
	t.Run("普通评测", func(t *testing.T) {
		p := &repo.Problem{ID: 1, TimeLimitMS: ms, MemoryLimitKB: repo.MaxMemoryLimitKB}
		j := judger(t, 1, p.MemoryLimitKB, 1500*time.Millisecond, false)
		j.Provider = testdata.NewLocalFS(t.TempDir())
		tc := repo.CaseMeta{InName: "data/1.in"}
		if err := j.Provider.WriteFile(p.ID, tc.InName, []byte("1")); err != nil {
			t.Fatal(err)
		}
		if res, _, err := j.runOne(t.Context(), cpp, "user", "", tc, p, fileIOParams{}); err != nil || res == nil {
			t.Fatalf("运行失败：%v", err)
		}
	})
	t.Run("自测", func(t *testing.T) {
		j := judger(t, 1, repo.MinMemoryLimitKB, selfTestClockFloor, false)
		if res, err := j.SelfTestRun(t.Context(), "python3", "print(1)", "", ms, repo.MinMemoryLimitKB); err != nil || res == nil {
			t.Fatalf("自测失败：%v", err)
		}
	})
	t.Run("交互器和选手", func(t *testing.T) {
		p := &repo.Problem{TimeLimitMS: ms, MemoryLimitKB: 128 << 10, InteractorFile: "interactor.cpp"}
		j := judger(t, 2, p.MemoryLimitKB, 1500*time.Millisecond, false)
		ir := j.interactorRunnerFor(p)
		if res, err := ir.runPair(t.Context(), cpp, "user", "", "interactor", "1"); err != nil || len(res) != 2 {
			t.Fatalf("交互运行失败：%v", err)
		}
	})
	t.Run("编译", func(t *testing.T) {
		j := judger(t, 1, compileMemoryLimit>>10, time.Duration(3*compileCPULimit), true)
		if id, _, _, err := j.compile(t.Context(), cpp, "int main(){}"); err != nil || id != "binary" {
			t.Fatalf("编译失败：%q %v", id, err)
		}
	})
}
