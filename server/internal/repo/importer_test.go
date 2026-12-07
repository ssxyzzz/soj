package repo

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// 种子清除的级联（v0.104.4 补题解点赞）：种子题目的题解点赞明细随题解一并清掉；讨论
// 主题 → 回复 → 点赞 / 举报的既有级联不受影响；非种子题的题、题解与明细不动。
// 真 Mongo，不可达自动 skip。
func TestSeedClearCascade(t *testing.T) {
	im := newAssetImporter(t, false)
	r := im.Repo
	ctx := context.Background()
	now := time.Now()
	// 直接落两道题（题号 = 种子目录的数字前缀），只把 9005 放进种子目录
	for _, pid := range []int64{9005, 9006} {
		if _, err := r.problems.InsertOne(ctx, &Problem{ID: pid, Title: "x"}); err != nil {
			t.Fatalf("落题目 %d: %v", pid, err)
		}
	}
	sid := func(pid int64) int64 {
		t.Helper()
		s := &Solution{PID: pid, UID: 1, Content: "x", CreatedAt: now, UpdatedAt: now}
		if err := r.InsertSolution(ctx, s); err != nil {
			t.Fatalf("插入题解: %v", err)
		}
		return s.ID
	}
	seedSid, keepSid := sid(9005), sid(9006)
	for _, id := range []int64{seedSid, keepSid} {
		for _, uid := range []int64{11, 12} {
			if _, _, err := r.ToggleDiscussLike(ctx, LikeTargetSolution, id, uid); err != nil {
				t.Fatalf("题解点赞: %v", err)
			}
		}
	}
	// 种子题的讨论全链：主题 → 回复 → 两类点赞 / 举报
	const tid, rid = int64(77), int64(78)
	insert := func(col *mongo.Collection, doc bson.M) {
		t.Helper()
		if _, err := col.InsertOne(ctx, doc); err != nil {
			t.Fatalf("落 %s: %v", col.Name(), err)
		}
	}
	insert(r.discussions, bson.M{"_id": tid, "scope": DiscussScopeProblem, "scopeId": 9005, "uid": 1})
	insert(r.discussReplies, bson.M{"_id": rid, "tid": tid, "uid": 1})
	insert(r.discussLikes, bson.M{"t": "topic", "id": tid, "uid": 5})
	insert(r.discussLikes, bson.M{"t": "reply", "id": rid, "uid": 5})
	insert(r.discussReports, bson.M{"tType": "topic", "tId": tid})
	insert(r.discussReports, bson.M{"tType": "reply", "tId": rid})

	seedDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(seedDir, "9005_seed"), 0o755); err != nil {
		t.Fatalf("建种子目录: %v", err)
	}
	stats, err := im.SeedClear(ctx, seedDir)
	if err != nil {
		t.Fatalf("SeedClear: %v", err)
	}
	if stats.Solutions != 1 || stats.Problems != 1 || stats.Discussions != 1 || stats.Replies != 1 {
		t.Fatalf("清除统计应 题 1 / 题解 1 / 讨论 1 / 回复 1，实际 %+v", *stats)
	}

	count := func(col *mongo.Collection, filter bson.M) int64 {
		t.Helper()
		n, err := col.CountDocuments(ctx, filter)
		if err != nil {
			t.Fatalf("统计 %s: %v", col.Name(), err)
		}
		return n
	}
	// 清掉的：题、题解、题解的点赞明细、讨论全链
	gone := []struct {
		name string
		col  *mongo.Collection
		f    bson.M
	}{
		{"种子题", r.problems, bson.M{"_id": 9005}},
		{"种子题的题解", r.solutions, bson.M{"pid": 9005}},
		{"题解的点赞明细", r.discussLikes, bson.M{"t": LikeTargetSolution, "id": seedSid}},
		{"讨论主题", r.discussions, bson.M{"_id": tid}},
		{"讨论回复", r.discussReplies, bson.M{"_id": rid}},
		{"主题点赞", r.discussLikes, bson.M{"t": "topic", "id": tid}},
		{"回复点赞", r.discussLikes, bson.M{"t": "reply", "id": rid}},
		{"主题举报", r.discussReports, bson.M{"tType": "topic", "tId": tid}},
		{"回复举报", r.discussReports, bson.M{"tType": "reply", "tId": rid}},
	}
	for _, g := range gone {
		if n := count(g.col, g.f); n != 0 {
			t.Errorf("%s 应已清除，实际剩 %d 条", g.name, n)
		}
	}
	// 不动的：非种子题、它的题解与两条点赞明细
	if _, err := r.GetProblem(ctx, 9006); err != nil {
		t.Errorf("非种子题不应被删: %v", err)
	}
	if _, err := r.GetSolution(ctx, keepSid); err != nil {
		t.Errorf("非种子题的题解不应被删: %v", err)
	}
	if n := count(r.discussLikes, bson.M{"t": LikeTargetSolution, "id": keepSid}); n != 2 {
		t.Errorf("非种子题题解的点赞明细应原样保留 2 条，实际 %d 条", n)
	}
}

// 建题表单的隐藏 / 标重复直传位（Importer.Hidden / Duplicate）：传统题与客观题两条落库
// 路径都要带上——隐藏题落库即隐藏，不存在先公开再隐藏的窗口；整包替换数据不动这两个标记
// （编辑页先存状态再替换数据，替换若丢标记，刚存的状态会被冲掉）。真 Mongo，不可达自动 skip。
func TestImporterFormFlagsPersisted(t *testing.T) {
	ctx := context.Background()
	objQuestions := []ObjectiveQuestion{{Kind: ObjJudge, Stem: "对吗", Answer: []int{0}}}
	// 导入后回库核对两个标记
	check := func(t *testing.T, im *Importer, dir string, hidden, duplicate bool) *Problem {
		t.Helper()
		p, err := im.ImportDir(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := im.Repo.GetProblem(ctx, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Hidden != hidden || got.Duplicate != duplicate {
			t.Fatalf("落库标记 hidden=%v duplicate=%v，期望 %v / %v", got.Hidden, got.Duplicate, hidden, duplicate)
		}
		return got
	}

	cases := []struct {
		name              string
		hidden, duplicate bool
	}{
		{"两项都勾选", true, true},
		{"只勾隐藏", true, false},
		{"只勾标重复", false, true},
		{"都不勾即公开", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			im := newAssetImporter(t, false)
			im.Hidden, im.Duplicate = tc.hidden, tc.duplicate

			dir := t.TempDir()
			writeReplaceDataDir(t, dir, TypeDefault, "time: 1s\nmemory: 256m\n", nil)
			p := check(t, im, dir, tc.hidden, tc.duplicate)

			im.ObjectiveQuestions = objQuestions
			objDir := mkDir(t, map[string]string{
				"problem.md":   "整卷说明",
				"problem.yaml": "title: 客观题\ntype: objective\n",
			})
			check(t, im, objDir, tc.hidden, tc.duplicate)

			// 整包替换数据：两个标记原样保留
			rdir := t.TempDir()
			writeReplaceDataDir(t, rdir, TypeDefault, "time: 2s\nmemory: 512m\n", map[string]string{"test2.in": "3\n", "test2.ans": "4\n"})
			if _, err := im.ReplaceData(ctx, p.ID, rdir); err != nil {
				t.Fatal(err)
			}
			got, err := im.Repo.GetProblem(ctx, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Hidden != tc.hidden || got.Duplicate != tc.duplicate {
				t.Fatalf("替换数据后标记被改：hidden=%v duplicate=%v，期望 %v / %v", got.Hidden, got.Duplicate, tc.hidden, tc.duplicate)
			}
		})
	}
}

func TestSeedPID(t *testing.T) {
	cases := []struct {
		name string
		want int64
	}{
		{"1_hello_soj", 1},
		{"5_hidden", 5},
		{"1000 卖皮鞋", 1000},
		{"42_", 42},
		{"12_only_prefix_12", 12},
		{"no_prefix", 0},
		{"abc_def", 0},
		{"0_zero_is_invalid", 0},
		{"-3_negative", 0},
		{"1000abc", 0},
		{"3.5 排序", 0},
		{"2020-肥西真题", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := seedPID(c.name); got != c.want {
			t.Errorf("seedPID(%q) = %d, want %d", c.name, got, c.want)
		}
	}
}
