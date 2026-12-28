package sandbox

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

type reserveFunc func(context.Context, int64, time.Duration) (func(), error)

func (f reserveFunc) Reserve(ctx context.Context, bytes int64, runMax time.Duration) (func(), error) {
	return f(ctx, bytes, runMax)
}

func TestRunPipedBudget(t *testing.T) {
	const limit = 128 << 20
	cmd := Cmd{MemoryLimit: limit, StackLimit: limit, ClockLimit: int64(3 * time.Second)}
	for _, status := range []int{http.StatusOK, http.StatusBadGateway} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var active atomic.Int64
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := active.Load(); got != 2*limit {
					t.Errorf("两条并行命令应合计预留 %d，实际 %d", 2*limit, got)
				}
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`[{"status":"Accepted"},{"status":"Accepted"}]`))
			}))
			defer srv.Close()
			c := New(srv.URL)
			var reserved, released int
			c.Budget = reserveFunc(func(ctx context.Context, size int64, runMax time.Duration) (func(), error) {
				if runMax != 18*time.Second {
					t.Errorf("执行时限 %v，期望 18s", runMax)
				}
				reserved++
				active.Add(size)
				return func() { released++; active.Add(-size) }, nil
			})
			_, err := c.RunPiped(t.Context(), []Cmd{cmd, cmd}, []PipeMap{{}})
			if (err == nil) != (status == http.StatusOK) || reserved != 1 || released != 1 || active.Load() != 0 {
				t.Errorf("预留 %d 次，释放 %d 次，余额占用 %d，错误 %v", reserved, released, active.Load(), err)
			}
		})
	}
}

func TestRunBudgetDenied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("未取得额度就发送了沙箱请求")
	}))
	defer srv.Close()
	c := New(srv.URL)
	calls := 0
	c.Budget = reserveFunc(func(context.Context, int64, time.Duration) (func(), error) {
		calls++
		return nil, context.Canceled
	})
	if _, err := c.Run(t.Context(), []Cmd{{MemoryLimit: 1 << 30}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("未透传取消：%v", err)
	}
	for _, cmds := range [][]Cmd{{{}}, {{MemoryLimit: -1}}, {{MemoryLimit: math.MaxInt64}, {MemoryLimit: 1}}} {
		if _, err := c.Run(t.Context(), cmds); err == nil {
			t.Errorf("应拒绝无效额度：%v", cmds)
		}
	}
	if calls != 1 {
		t.Errorf("无效额度不应入队，预留调用次数 %d", calls)
	}
}
