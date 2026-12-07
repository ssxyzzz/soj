package repo

// 题解每人每题一篇（2026-10-26）单测：应用层检查、历史重复清理、唯一索引兜底并发。
// 依赖本地 MongoDB（docker compose up -d mongo），不可达时整文件跳过。

import (
	"context"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func TestSolutionOnePerProblem(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	pid, uid, otherUID := int64(9001), int64(42), int64(43)
	now := time.Now()
	insert := func(uid int64, content string, at time.Time) {
		t.Helper()
		if err := r.InsertSolution(ctx, &Solution{PID: pid, UID: uid, Content: content, CreatedAt: at, UpdatedAt: at}); err != nil {
			t.Fatalf("插入题解: %v", err)
		}
	}

	// ① 应用层检查：未发布 = nil
	mine, err := r.GetUserSolution(ctx, pid, uid)
	if err != nil {
		t.Fatalf("GetUserSolution: %v", err)
	}
	if mine != nil {
		t.Fatalf("初始不应有题解: %+v", mine)
	}

	// ② 造历史重复（无索引阶段同题同人两篇）+ 他人一篇不受影响
	insert(uid, "旧版第一篇", now)
	insert(uid, "旧版第二篇", now.Add(time.Minute))
	insert(otherUID, "他人题解", now)
	mine, err = r.GetUserSolution(ctx, pid, uid)
	if err != nil || mine == nil || mine.Content != "旧版第一篇" {
		t.Fatalf("应取到最早一篇: %v %+v", err, mine)
	}
	other, err := r.GetUserSolution(ctx, pid, otherUID)
	if err != nil || other == nil {
		t.Fatalf("他人题解应存在: %v", err)
	}

	// ③ 历史重复清理：保留最早一篇，删 1 篇；他人不受影响
	removed, err := r.EnsureSolutionUnique(ctx)
	if err != nil {
		t.Fatalf("EnsureSolutionUnique: %v", err)
	}
	if removed != 1 {
		t.Fatalf("应清理 1 篇重复，实际 %d", removed)
	}
	total, err := r.solutions.CountDocuments(ctx, bson.M{"pid": pid})
	if err != nil || total != 2 {
		t.Fatalf("清理后应剩 2 篇（自己 1 + 他人 1）: %v %d", err, total)
	}
	mine, _ = r.GetUserSolution(ctx, pid, uid)
	if mine == nil || mine.Content != "旧版第一篇" {
		t.Fatalf("应保留最早一篇: %+v", mine)
	}

	// ④ 唯一索引兜底：绕过应用层直接插重复 → 拒绝
	err = r.InsertSolution(ctx, &Solution{PID: pid, UID: uid, Content: "并发插入", CreatedAt: now, UpdatedAt: now})
	if err == nil || !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("重复插入应被唯一索引拒绝: %v", err)
	}
}

// 题解列表「置顶优先，其余按发布时间倒序」在取消置顶后仍成立（v0.104.4）：取消置顶此前
// 落下 pinned:false，BSON 排序里 false 高于字段缺失，被取消置顶的那篇永久排在未置顶组最前。
// 真 Mongo，不可达自动 skip。
func TestSolutionPinnedOrder(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	pid := int64(9002)
	base := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	mk := func(uid int64, minutes int) int64 {
		t.Helper()
		at := base.Add(time.Duration(minutes) * time.Minute)
		s := &Solution{PID: pid, UID: uid, Content: "x", CreatedAt: at, UpdatedAt: at}
		if err := r.InsertSolution(ctx, s); err != nil {
			t.Fatalf("插入题解: %v", err)
		}
		return s.ID
	}
	ids := func() []int64 {
		t.Helper()
		list, _, err := r.ListSolutions(ctx, pid, 1, 10)
		if err != nil {
			t.Fatalf("ListSolutions: %v", err)
		}
		got := make([]int64, 0, len(list))
		for _, s := range list {
			got = append(got, s.ID)
		}
		return got
	}
	check := func(step string, want []int64) {
		t.Helper()
		if got := ids(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s：顺序 %v，期望 %v", step, got, want)
		}
	}
	pin := func(sid int64, pinned bool) {
		t.Helper()
		if err := r.SetSolutionPinned(ctx, sid, pinned); err != nil {
			t.Fatalf("SetSolutionPinned(%d, %v): %v", sid, pinned, err)
		}
	}

	oldest, mid, newest := mk(1, 0), mk(2, 1), mk(3, 2)
	byTime := []int64{newest, mid, oldest}
	check("未置顶按发布时间倒序", byTime)

	pin(oldest, true)
	check("置顶最旧的一篇排最前", []int64{oldest, newest, mid})
	pin(oldest, false)
	check("取消置顶回到时间倒序", byTime)

	// 存量归一：绕过应用层落下 pinned:false（v0.104.4 前取消置顶的写法）——它压过更新的题解
	if _, err := r.solutions.UpdateOne(ctx, bson.M{"_id": mid}, bson.M{"$set": bson.M{"pinned": false}}); err != nil {
		t.Fatalf("造存量 pinned:false: %v", err)
	}
	check("存量 pinned:false 会排到未置顶组最前", []int64{mid, newest, oldest})
	if err := r.NormalizeSolutionPinned(ctx); err != nil {
		t.Fatalf("NormalizeSolutionPinned: %v", err)
	}
	check("归一后恢复时间倒序", byTime)
	// 幂等：再跑一次不报错、顺序不变
	if err := r.NormalizeSolutionPinned(ctx); err != nil {
		t.Fatalf("NormalizeSolutionPinned 二次执行: %v", err)
	}
	check("归一幂等", byTime)
}

// 题解点赞（v0.104.4）复用讨论点赞模型：目标类型 solution 的计数落在题解文档上（不串到
// 同号的讨论文档）、每人至多一条明细、点赞态批量可查、列表带计数、删题解连带清明细。
// 真 Mongo，不可达自动 skip。
func TestSolutionLike(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	// 明细唯一索引随 Bootstrap 建（Connect 不跑）；与 TestSolutionOnePerProblem 同法先建再测
	if err := r.EnsureDiscussIndexes(ctx); err != nil {
		t.Fatalf("EnsureDiscussIndexes: %v", err)
	}
	now := time.Now()
	s := &Solution{PID: 9003, UID: 7, Content: "x", CreatedAt: now, UpdatedAt: now}
	if err := r.InsertSolution(ctx, s); err != nil {
		t.Fatalf("插入题解: %v", err)
	}
	// 同号的讨论主题：计数若串到讨论集合，会落在它身上
	if _, err := r.discussions.InsertOne(ctx, bson.M{"_id": s.ID, "scope": DiscussScopeProblem, "scopeId": 9003, "uid": 7}); err != nil {
		t.Fatalf("造同号讨论主题: %v", err)
	}

	toggle := func(uid int64) (bool, int64) {
		t.Helper()
		liked, n, err := r.ToggleDiscussLike(ctx, LikeTargetSolution, s.ID, uid)
		if err != nil {
			t.Fatalf("ToggleDiscussLike(uid=%d): %v", uid, err)
		}
		return liked, n
	}
	likeCount := func() int64 {
		t.Helper()
		got, err := r.GetSolution(ctx, s.ID)
		if err != nil {
			t.Fatalf("GetSolution: %v", err)
		}
		return got.LikeCount
	}
	likedBy := func(uid int64, ids ...int64) map[int64]bool {
		t.Helper()
		m, err := r.LikedDiscussTargets(ctx, uid, LikeTargetSolution, ids)
		if err != nil {
			t.Fatalf("LikedDiscussTargets(uid=%d): %v", uid, err)
		}
		return m
	}

	// ① 赞：计数 0 → 1，落在题解文档上
	if liked, n := toggle(1); !liked || n != 1 {
		t.Fatalf("首赞应 liked=true 计数 1，实际 %v %d", liked, n)
	}
	if got := likeCount(); got != 1 {
		t.Fatalf("计数应落在题解文档上 = 1，实际 %d", got)
	}
	// ② 第二人叠加
	if liked, n := toggle(2); !liked || n != 2 {
		t.Fatalf("第二人赞应计数 2，实际 %v %d", liked, n)
	}
	if m := likedBy(1, s.ID, 999999); len(m) != 1 || !m[s.ID] {
		t.Fatalf("uid=1 的点赞态应只含本题解，实际 %v", m)
	}
	if m := likedBy(3, s.ID); len(m) != 0 {
		t.Fatalf("未点赞用户应无记录，实际 %v", m)
	}
	// ③ 明细唯一：绕过 toggle 直插同一 (t, id, uid) 被唯一索引拒绝
	if _, err := r.discussLikes.InsertOne(ctx, bson.M{"t": LikeTargetSolution, "id": s.ID, "uid": 2, "at": now}); err == nil || !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("重复明细应被唯一索引拒绝: %v", err)
	}
	// ④ 取消 = 再 toggle：本人那条明细删掉，计数回落
	if liked, n := toggle(1); liked || n != 1 {
		t.Fatalf("取消赞应 liked=false 计数 1，实际 %v %d", liked, n)
	}
	if m := likedBy(1, s.ID); len(m) != 0 {
		t.Fatalf("取消后点赞态应清空，实际 %v", m)
	}
	// ⑤ 列表（投影排除正文）带计数；同号讨论文档始终不被改写
	list, _, err := r.ListSolutions(ctx, 9003, 1, 10)
	if err != nil || len(list) != 1 || list[0].LikeCount != 1 {
		t.Fatalf("列表应 1 行且 likeCount=1: %v %+v", err, list)
	}
	var dup struct {
		LikeCount int64 `bson:"likeCount"`
	}
	if err := r.discussions.FindOne(ctx, bson.M{"_id": s.ID}).Decode(&dup); err != nil || dup.LikeCount != 0 {
		t.Fatalf("同号讨论主题不应被计入点赞: %v %+v", err, dup)
	}

	// ⑥ 删题解连带清它的点赞明细；别的题解的明细不动；重复删除报不存在
	other := &Solution{PID: 9003, UID: 8, Content: "y", CreatedAt: now, UpdatedAt: now}
	if err := r.InsertSolution(ctx, other); err != nil {
		t.Fatalf("插入另一篇题解: %v", err)
	}
	if _, _, err := r.ToggleDiscussLike(ctx, LikeTargetSolution, other.ID, 1); err != nil {
		t.Fatalf("给另一篇点赞: %v", err)
	}
	likeDocs := func(sid int64) int64 {
		t.Helper()
		n, err := r.discussLikes.CountDocuments(ctx, bson.M{"t": LikeTargetSolution, "id": sid})
		if err != nil {
			t.Fatalf("统计点赞明细: %v", err)
		}
		return n
	}
	if err := r.DeleteSolution(ctx, s.ID); err != nil {
		t.Fatalf("DeleteSolution: %v", err)
	}
	if got := likeDocs(s.ID); got != 0 {
		t.Fatalf("删题解后它的点赞明细应清空，实际剩 %d 条", got)
	}
	if _, err := r.GetSolution(ctx, s.ID); err == nil {
		t.Fatalf("题解应已删除")
	}
	if got := likeDocs(other.ID); got != 1 {
		t.Fatalf("别的题解的点赞明细不应受影响，实际 %d 条", got)
	}
	if err := r.DeleteSolution(ctx, s.ID); err != mongo.ErrNoDocuments {
		t.Fatalf("重复删除应报不存在，实际 %v", err)
	}
}
