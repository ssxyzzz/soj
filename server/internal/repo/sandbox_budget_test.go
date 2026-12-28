package repo

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSandboxBudgetQueue(t *testing.T) {
	r := openTestRepo(t)
	// 独立客户端模拟判题池与 Web，即使进程不共享任何 Go 状态也要互斥。
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	other, err := Connect(ctx, testMongoURI(), r.db.Name())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close(ctx)
	judge, web := r.SandboxBudget(7), other.SandboxBudget(7)
	hold := func(b *SandboxBudget, n int64) func() {
		t.Helper()
		release, err := b.Reserve(ctx, n, time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return release
	}
	count := func(want int) {
		t.Helper()
		for range 100 {
			var q budgetQueue
			if err := judge.col.FindOne(ctx, bson.M{"_id": "sandbox"}).Decode(&q); err != nil {
				t.Fatal(err)
			}
			if len(q.Tickets) == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("预算队列长度未变为 %d", want)
	}
	first := hold(judge, 4)
	second := hold(web, 3) // 恰好用满，不能提前串行化
	count(2)
	if _, err := web.Reserve(ctx, 8, time.Second); err == nil {
		t.Fatal("单次超预算应立即失败")
	}
	wait, stop := context.WithCancel(ctx)
	defer stop()
	blocked := make(chan error, 1)
	go func() {
		_, err := web.Reserve(wait, 6, time.Second)
		blocked <- err
	}()
	count(3)
	second()
	// 余量 3 虽能容纳小作业，但不能绕开前面等待的 6。
	short, end := context.WithTimeout(ctx, 250*time.Millisecond)
	defer end()
	if _, err := judge.Reserve(short, 1, time.Second); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("小作业插队或超时处理异常：%v", err)
	}
	count(2)
	stop()
	if err := <-blocked; !errors.Is(err, context.Canceled) {
		t.Fatalf("取消后应结束等待，得到 %v", err)
	}
	count(1)
	first()
	all := hold(web, 7)
	first() // 旧请求重复清理不能影响新请求
	count(1)
	all()
	count(0)
}

func TestSandboxBudgetExpiredAndFull(t *testing.T) {
	b := openTestRepo(t).SandboxBudget(100)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	tickets := make(bson.A, budgetQueueMax)
	for i := range tickets {
		tickets[i] = bson.M{"id": bson.NewObjectID(), "bytes": 1, "until": time.Now().Add(time.Hour)}
	}
	if _, err := b.col.InsertOne(ctx, bson.M{"_id": "sandbox", "tickets": tickets}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Reserve(ctx, 1, time.Second); err == nil || ctx.Err() != nil {
		t.Fatalf("满队列应拒绝新请求，得到 %v", err)
	}
	var q budgetQueue
	if err := b.col.FindOne(ctx, bson.M{"_id": "sandbox"}).Decode(&q); err != nil || len(q.Tickets) != budgetQueueMax {
		t.Fatalf("满队列不得驱逐在途作业：%v，剩余 %d", err, len(q.Tickets))
	}
	if _, err := b.col.UpdateOne(ctx, bson.M{"_id": "sandbox"}, bson.M{"$set": bson.M{"tickets.$[].until": time.Unix(1, 0)}}); err != nil {
		t.Fatal(err)
	}
	release, err := b.Reserve(ctx, 100, time.Second)
	if err != nil {
		t.Fatalf("失联记录过期后应恢复全部预算：%v", err)
	}
	release()
}

func TestSandboxBudgetConcurrent(t *testing.T) {
	r := openTestRepo(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var active atomic.Int64
	var wg sync.WaitGroup
	clients := []*SandboxBudget{r.SandboxBudget(7), r.SandboxBudget(7)}
	for i := range 20 {
		wg.Go(func() {
			n := int64(i%4 + 1)
			release, err := clients[i%2].Reserve(ctx, n, time.Second)
			if err != nil {
				t.Error(err)
				return
			}
			defer release()
			if used := active.Add(n); used > 7 {
				t.Errorf("超额放行 %d > 7", used)
			}
			time.Sleep(20 * time.Millisecond)
			active.Add(-n)
		})
	}
	wg.Wait()
}
