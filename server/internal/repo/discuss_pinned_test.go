package repo

// 讨论话题列表「置顶优先，其余按最后活跃倒序」在取消置顶后仍成立（v0.104.16）：取消置顶
// 此前落下 pinned:false，BSON 排序里 false 高于字段缺失，被取消置顶的那篇永久排在未置顶组
// 最前（与题解 v0.104.4 修掉的是同一个病）。真 Mongo，不可达自动 skip。

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestDiscussPinnedOrder(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	base := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	scope := DiscussScopeGlobal
	// 发帖并把最后活跃时间拨到指定分钟（InsertDiscussTopic 一律写 now，排序要错开）
	mk := func(minutes int) int64 {
		t.Helper()
		topic := &DiscussTopic{Scope: scope, Kind: DiscussKindFeedback, UID: 1, Title: "t", Content: "x"}
		if err := r.InsertDiscussTopic(ctx, topic); err != nil {
			t.Fatalf("插入话题: %v", err)
		}
		at := base.Add(time.Duration(minutes) * time.Minute)
		if _, err := r.discussions.UpdateOne(ctx, bson.M{"_id": topic.ID},
			bson.M{"$set": bson.M{"createdAt": at, "lastActiveAt": at}}); err != nil {
			t.Fatalf("拨最后活跃时间: %v", err)
		}
		return topic.ID
	}
	ids := func() []int64 {
		t.Helper()
		list, _, err := r.ListGlobalTopics(ctx, "", "", 1, 10)
		if err != nil {
			t.Fatalf("ListGlobalTopics: %v", err)
		}
		got := make([]int64, 0, len(list))
		for _, tp := range list {
			got = append(got, tp.ID)
		}
		return got
	}
	check := func(step string, want []int64) {
		t.Helper()
		if got := ids(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s：顺序 %v，期望 %v", step, got, want)
		}
	}
	flags := func(tid int64, pinned, featured, locked *bool) {
		t.Helper()
		if err := r.SetDiscussTopicFlags(ctx, tid, pinned, featured, locked, nil); err != nil {
			t.Fatalf("SetDiscussTopicFlags(%d): %v", tid, err)
		}
	}
	pinnedFieldCount := func(tid int64) int64 {
		t.Helper()
		n, err := r.discussions.CountDocuments(ctx, bson.M{"_id": tid, "pinned": bson.M{"$exists": true}})
		if err != nil {
			t.Fatalf("查 pinned 字段: %v", err)
		}
		return n
	}
	yes, no := true, false

	oldest, mid, newest := mk(0), mk(1), mk(2)
	byActive := []int64{newest, mid, oldest}
	check("未置顶按最后活跃倒序", byActive)

	flags(oldest, &yes, nil, nil)
	check("置顶最旧的一篇排最前", []int64{oldest, newest, mid})
	if pinnedFieldCount(oldest) != 1 {
		t.Fatalf("置顶后文档应带 pinned 字段")
	}

	// 只修改其它标记时必须保留置顶。
	flags(oldest, nil, &yes, nil)
	check("单独加精不改变置顶", []int64{oldest, newest, mid})

	// 取消置顶：字段抹掉，回到活跃倒序——落 false 的话它会压过更新的两篇
	flags(oldest, &no, nil, nil)
	check("取消置顶回到活跃倒序", byActive)
	if pinnedFieldCount(oldest) != 0 {
		t.Fatalf("取消置顶后文档不应再带 pinned 字段")
	}

	// 与其它管理动作同一次提交：取消置顶的 $unset 和加精 / 锁定的 $set 互不覆盖
	flags(mid, &yes, nil, nil)
	flags(mid, &no, &yes, &yes)
	got, err := r.GetDiscussTopic(ctx, mid)
	if err != nil {
		t.Fatalf("GetDiscussTopic: %v", err)
	}
	if got.Pinned || !got.Featured || !got.Locked || pinnedFieldCount(mid) != 0 {
		t.Fatalf("同次提交应「未置顶 + 加精 + 锁定」，实际 pinned=%v featured=%v locked=%v", got.Pinned, got.Featured, got.Locked)
	}
	check("同次提交后顺序不变", byActive)

	// 存量归一：绕过应用层落下 pinned:false（v0.104.16 前取消置顶的写法）——它压过更新的话题
	if _, err := r.discussions.UpdateOne(ctx, bson.M{"_id": mid}, bson.M{"$set": bson.M{"pinned": false}}); err != nil {
		t.Fatalf("造存量 pinned:false: %v", err)
	}
	check("存量 pinned:false 会排到未置顶组最前", []int64{mid, newest, oldest})
	if err := r.NormalizePinned(ctx); err != nil {
		t.Fatalf("NormalizePinned: %v", err)
	}
	check("归一后恢复活跃倒序", byActive)
	// 幂等：再跑一次不报错、顺序不变
	if err := r.NormalizePinned(ctx); err != nil {
		t.Fatalf("NormalizePinned 二次执行: %v", err)
	}
	check("归一幂等", byActive)

	// 真置顶的不受归一影响
	flags(oldest, &yes, nil, nil)
	if err := r.NormalizePinned(ctx); err != nil {
		t.Fatalf("NormalizePinned: %v", err)
	}
	check("归一不动真置顶", []int64{oldest, newest, mid})
}

// 取消的请求应返回驱动错误，不能把写入失败当作未命中或读取空结果。
func TestPinnedWriteErrors(t *testing.T) {
	r := openTestRepo(t)
	unpin := false
	for name, set := range map[string]func(context.Context) error{
		"topic":    func(ctx context.Context) error { return r.SetDiscussTopicFlags(ctx, 1, &unpin, nil, nil, nil) },
		"solution": func(ctx context.Context) error { return r.SetSolutionPinned(ctx, 1, false) },
	} {
		t.Run(name, func(t *testing.T) {
			if err := set(t.Context()); !IsNotFound(err) {
				t.Fatalf("missing record: %v", err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if err := set(ctx); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled update: %v", err)
			}
		})
	}
}
