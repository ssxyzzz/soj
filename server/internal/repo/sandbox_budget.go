package repo

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// Web 自测和独立判题池共用一个沙箱。用单文档原子追加确定顺序，
// 从队首到自己的额度之和不超过预算即可运行。前面的记录只会减少，
// 因而无需再写一次“已获准”，后到的小作业也不会饿死大作业。
type SandboxBudget struct {
	col   *mongo.Collection
	limit int64
	head  chan struct{}
}

func (r *Repo) SandboxBudget(limit int64) *SandboxBudget {
	// 单节点副本集上，临时调度记录只等主节点确认。业务集合仍用原写关注。
	opts := options.Collection().SetWriteConcern(writeconcern.W1())
	return &SandboxBudget{col: r.db.Collection("sandbox_budget", opts), limit: limit, head: make(chan struct{}, 1)}
}

var ErrSandboxCapacity = errors.New("单次运行超过沙箱可调度内存")
var ErrSandboxBusy = errors.New("沙箱内存调度暂不可用，请稍后重试")

const (
	budgetQueueMax = 512 // 只包含已进入 worker 或自测的请求
	budgetWaitMax  = 2 * time.Minute
	budgetDBMax    = 3 * time.Second
	budgetPoll     = 100 * time.Millisecond
)

type budgetTicket struct {
	ID    bson.ObjectID `bson:"id"`
	Bytes int64         `bson:"bytes"`
}

type budgetQueue struct {
	Tickets []budgetTicket `bson:"tickets"`
}

func (q budgetQueue) ready(id bson.ObjectID, remaining int64) (bool, error) {
	for _, t := range q.Tickets {
		if t.Bytes > remaining {
			remaining = -1
		} else {
			remaining -= t.Bytes
		}
		if t.ID == id {
			return remaining >= 0, nil
		}
	}
	return false, ErrSandboxBusy
}

// Reserve 一次预留同一 /run 内的所有进程。排队与执行各有独立时限。
func (b *SandboxBudget) Reserve(ctx context.Context, bytes int64, runMax time.Duration) (func(), error) {
	if bytes <= 0 || bytes > b.limit {
		return nil, fmt.Errorf("%w（需要 %d KiB，可用 %d KiB），请检查题目和沙箱配置", ErrSandboxCapacity, bytes>>10, b.limit>>10)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	wait, cancel := context.WithTimeout(ctx, budgetWaitMax)
	defer cancel()
	// 每个进程只让队首去申请和轮询，避免 worker 数量放大 Mongo 读写。
	// 拿到额度就让下一位申请，不串行执行，也不阻塞在途请求释放。
	select {
	case b.head <- struct{}{}:
		defer func() { <-b.head }()
	case <-wait.Done():
		return nil, fmt.Errorf("%w: %w", ErrSandboxBusy, wait.Err())
	}
	id := bson.NewObjectID()
	release := func() { b.release(id) }
	// 正常路径结束即释放。进程意外退出时，按数据库时钟回收过期记录。
	// 到期时间覆盖排队、执行和清理，不能在 /run 仍在执行时提前放行下一份。
	deadline, _ := wait.Deadline()
	ttl := time.Until(deadline) + runMax + 2*budgetDBMax
	if err := b.acquire(wait, id, bytes, ttl); err != nil {
		// 即使入队响应中断，也可能已写入。只按本次申请的唯一 ID 清理。
		release()
		if wait.Err() != nil {
			return nil, fmt.Errorf("%w: %w", ErrSandboxBusy, wait.Err())
		}
		slog.Warn("沙箱内存预留失败", "component", "judge", "error", err)
		return nil, ErrSandboxBusy
	}
	return release, nil
}

func (b *SandboxBudget) acquire(ctx context.Context, id bson.ObjectID, bytes int64, ttl time.Duration) error {
	ticket := bson.M{"id": id, "bytes": bytes, "until": bson.M{"$add": bson.A{"$$NOW", ttl.Milliseconds()}}}
	live := bson.M{"$filter": bson.M{
		"input": bson.M{"$ifNull": bson.A{"$tickets", bson.A{}}},
		"cond":  bson.M{"$gt": bson.A{"$$this.until", "$$NOW"}},
	}}
	// 队满时只舍弃末尾的新申请，不驱逐任何在途作业。
	appendOne := bson.M{"$slice": bson.A{bson.M{"$concatArrays": bson.A{live, bson.A{ticket}}}, budgetQueueMax}}
	filter := bson.M{"_id": "sandbox"}
	var q budgetQueue
	op, stop := context.WithTimeout(ctx, budgetDBMax)
	err := b.col.FindOneAndUpdate(op, filter, mongo.Pipeline{
		{{Key: "$set", Value: bson.M{"tickets": appendOne}}},
	}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&q)
	stop()
	for delay := 10 * time.Millisecond; ; delay = min(2*delay, budgetPoll) {
		if err != nil {
			return err
		}
		ready, checkErr := q.ready(id, b.limit)
		if checkErr != nil {
			return checkErr
		}
		if ready {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			// 无竞争时不轮询。只读仍有效的有界队列，过期项在下一次入队时清除。
			op, stop := context.WithTimeout(ctx, budgetDBMax)
			err = b.col.FindOne(op, filter, options.FindOne().SetProjection(bson.M{"tickets": live})).Decode(&q)
			stop()
		}
	}
}

func (b *SandboxBudget) release(id bson.ObjectID) {
	ctx, cancel := context.WithTimeout(context.Background(), budgetDBMax)
	defer cancel()
	_, err := b.col.UpdateOne(ctx, bson.M{"_id": "sandbox"}, bson.M{"$pull": bson.M{"tickets": bson.M{"id": id}}})
	if err != nil {
		slog.Warn("释放沙箱内存额度失败，将按到期时间回收", "component", "judge", "error", err)
	}
}
