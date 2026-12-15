package repo

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"soj/internal/testdata"
)

// 今日挑战「只推荐没做过的题」（v0.104.10）repo 测试：题池剔除「今天之前做过」的题；
// 当天做过的不出池（选题全天不变，×2 仍是一天一次）；同档做完外扩到邻档、全做完返回 nil。
// 依赖本地 MongoDB，不可达时整文件跳过。

// dailySubRow 一条直插提交的控制参数（状态 / 公开位 / 提交时间）。
type dailySubRow struct {
	UID       int64
	PID       int64
	Status    string
	Published bool
	At        time.Time
}

// dailySubs 直插一批提交（_id 取提交序号，与真实路径同型）。
func dailySubs(t *testing.T, r *Repo, rows []dailySubRow) {
	t.Helper()
	end, err := r.nextSeqBatch(context.Background(), "submission", int64(len(rows)))
	if err != nil {
		t.Fatalf("nextSeqBatch submission: %v", err)
	}
	docs := make([]any, 0, len(rows))
	for i, row := range rows {
		docs = append(docs, bson.M{
			"_id": end - int64(len(rows)) + int64(i) + 1, "uid": row.UID, "uname": "t",
			"pid": row.PID, "ptitle": "p",
			"lang": "cpp", "code": "", "score": 0, "timeMs": 0, "memKb": 0,
			"status": row.Status, "published": row.Published,
			"priority": PriorityHigh, "createdAt": row.At,
		})
	}
	if _, err := r.submissions.InsertMany(context.Background(), docs); err != nil {
		t.Fatalf("insert submissions: %v", err)
	}
}

// TestDailyPickSkipsDone 做过的题不推荐：昨天交过（通过 / 未通过）与零点前一纳秒交过的
// 出池；取消成绩、赛内未公开、今天才交的与没交过的一样留在池里（多个账号共用同一份
// 做题记录——种子含 uid，换账号 = 换种子，覆盖池内每个位置）。
func TestDailyPickSkipsDone(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	if err := r.Bootstrap(ctx, testdata.NewLocalFS(t.TempDir())); err != nil { // 建索引，与真实库同型
		t.Fatal(err)
	}
	today := beijingDayStart(time.Now())
	yesterday := today.Add(-time.Hour)

	pool := make([]int64, 8)
	for i := range pool {
		pool[i] = jadeTestProblem(t, r, false, 1)
	}
	done := []int64{pool[0], pool[1], pool[5]}
	fresh := map[int64]bool{pool[2]: true, pool[3]: true, pool[4]: true, pool[6]: true, pool[7]: true}

	const users = 60
	rows := make([]dailySubRow, 0, users*7)
	for u := int64(1); u <= users; u++ {
		uid := 700 + u
		rows = append(rows,
			dailySubRow{uid, pool[0], StatusWrongAnswer, true, yesterday},                // 昨天未通过
			dailySubRow{uid, pool[1], StatusAccepted, true, yesterday},                   // 昨天通过
			dailySubRow{uid, pool[2], StatusAccepted, true, today.Add(time.Minute)},      // 今天才交
			dailySubRow{uid, pool[3], StatusCancelled, true, yesterday},                  // 昨天取消成绩
			dailySubRow{uid, pool[4], StatusAccepted, false, yesterday},                  // 昨天赛内未公开
			dailySubRow{uid, pool[5], StatusAccepted, true, today.Add(-time.Nanosecond)}, // 零点前一纳秒
			dailySubRow{uid, pool[6], StatusPending, true, today},                        // 零点整
		)
	}
	dailySubs(t, r, rows)

	// 剔除集只认本人的：有记录的账号恰好是那三道，没记录的账号一道都没有
	got, err := r.dailyDonePIDs(ctx, 701, today)
	if err != nil {
		t.Fatalf("dailyDonePIDs: %v", err)
	}
	slices.Sort(got)
	if !slices.Equal(got, done) {
		t.Fatalf("uid701 做过的题 = %v，期望 %v", got, done)
	}
	if none, err := r.dailyDonePIDs(ctx, 899, today); err != nil || len(none) != 0 {
		t.Fatalf("没交过的账号剔除集应为空，got %v (err %v)", none, err)
	}

	hit := map[int64]int{}
	for u := int64(1); u <= users; u++ {
		p, err := r.PickDailyProblem(ctx, 700+u)
		if err != nil || p == nil {
			t.Fatalf("uid %d 选题失败：%v (err %v)", 700+u, p, err)
		}
		if slices.Contains(done, p.ID) {
			t.Fatalf("uid %d 推荐了做过的题 %d", 700+u, p.ID)
		}
		if !fresh[p.ID] {
			t.Fatalf("uid %d 推荐了池外的题 %d", 700+u, p.ID)
		}
		hit[p.ID]++
	}
	if len(hit) != len(fresh) {
		t.Fatalf("没做过的 %d 题应都能被抽到，实际只抽到 %d 题：%v", len(fresh), len(hit), hit)
	}

	// 执行计划：做过题集一趟与带剔除的题池计数都必须走索引，不得全表扫
	for _, c := range []struct {
		name string
		cmd  bson.D
	}{
		{"做过题集", bson.D{{Key: "distinct", Value: r.submissions.Name()}, {Key: "key", Value: "pid"},
			{Key: "query", Value: bson.M{"uid": int64(701), "published": true,
				"status": bson.M{"$ne": StatusCancelled}, "createdAt": bson.M{"$lt": today}}}}},
		{"题池计数", bson.D{{Key: "count", Value: r.problems.Name()},
			{Key: "query", Value: dailyProblemFilter(1, done)}}},
	} {
		var res bson.M
		if err := r.db.RunCommand(ctx, bson.D{{Key: "explain", Value: c.cmd}}).Decode(&res); err != nil {
			t.Fatalf("explain %s: %v", c.name, err)
		}
		raw, _ := bson.MarshalExtJSON(res["queryPlanner"], false, false)
		plan := string(raw)
		if !strings.Contains(plan, "IXSCAN") || strings.Contains(plan, "COLLSCAN") {
			t.Errorf("%s应走索引，实际计划 %s", c.name, plan)
		}
	}
}

// TestDailyPickStableAfterSolving 通过今日挑战后选题不变：判题先写入当天的 AC 提交，首过
// 发玉时重算仍是这一题（×2 成立）；之后当天再首过别的题不算今日挑战（没有 ×2）——
// 剔除集若连当天的一起算，通过一题它就出池、下一题顶上来，当天每道首过都会吃到 ×2。
func TestDailyPickStableAfterSolving(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	pool := make([]int64, 6)
	for i := range pool {
		pool[i] = jadeTestProblem(t, r, false, 2)
	}

	q, err := r.PickDailyProblem(ctx, 31)
	if err != nil || q == nil {
		t.Fatalf("选题失败：%v (err %v)", q, err)
	}
	if !r.isMyDaily(ctx, 31, q.ID) {
		t.Fatalf("通过前 %d 应是 uid31 的今日挑战题", q.ID)
	}

	// 通过今日挑战：AC 提交已落库，发玉路径判定
	dailySubs(t, r, []dailySubRow{{31, q.ID, StatusAccepted, true, time.Now()}})
	if !r.isMyDaily(ctx, 31, q.ID) {
		t.Fatalf("通过后重算应仍是 %d，否则 ×2 丢失", q.ID)
	}
	if _, _, err := r.MaybeAwardJade(ctx, 31, q.ID, 0, 0); err != nil {
		t.Fatalf("今日挑战发玉: %v", err)
	}
	a, _ := r.GetJadeAward(ctx, 31, q.ID)
	if a == nil || !a.Daily || a.MultPct != 200 || a.Total != (a.Base+a.Drop)*2 {
		t.Fatalf("今日挑战首过应记每日 ×2，got %+v", a)
	}
	if p, _ := r.PickDailyProblem(ctx, 31); p == nil || p.ID != q.ID {
		t.Fatalf("通过后选题应留在 %d（首页「再做一遍」），got %+v", q.ID, p)
	}

	// 当天再首过另一题：不是今日挑战
	var other int64
	for _, pid := range pool {
		if pid != q.ID {
			other = pid
			break
		}
	}
	dailySubs(t, r, []dailySubRow{{31, other, StatusAccepted, true, time.Now()}})
	if r.isMyDaily(ctx, 31, other) {
		t.Fatalf("当天第二道首过 %d 不应算今日挑战", other)
	}
	if _, _, err := r.MaybeAwardJade(ctx, 31, other, 0, 0); err != nil {
		t.Fatalf("第二题发玉: %v", err)
	}
	b, _ := r.GetJadeAward(ctx, 31, other)
	if b == nil || b.Daily || b.MultPct != 100 {
		t.Fatalf("当天第二道首过不应带每日倍率，got %+v", b)
	}
	if p, _ := r.PickDailyProblem(ctx, 31); p == nil || p.ID != q.ID {
		t.Fatalf("当天其余首过不应改变选题，期望 %d，got %+v", q.ID, p)
	}
}

// TestDailyPickDoneTierExhausted 同档做完外扩到邻档、全做完返回 nil：外扩与兜底
// （未设难度的题只在兜底池里）同样只从没做过的里选（12 个账号 = 12 个种子）。
func TestDailyPickDoneTierExhausted(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	yesterday := beijingDayStart(time.Now()).Add(-time.Hour)

	var d1, d2 [3]int64
	for i := range d1 {
		d1[i] = jadeTestProblem(t, r, false, 1)
		d2[i] = jadeTestProblem(t, r, false, 2)
	}
	unset := jadeTestProblem(t, r, false, 0) // 未设难度：只进兜底池

	const users = 12
	ac := func(base int64, pids ...int64) []dailySubRow {
		rows := make([]dailySubRow, 0, users*len(pids))
		for u := int64(1); u <= users; u++ {
			for _, pid := range pids {
				rows = append(rows, dailySubRow{base + u, pid, StatusAccepted, true, yesterday})
			}
		}
		return rows
	}
	// D1 全做完、D2 做了两道 → 只剩 D2 的第三道
	dailySubs(t, r, ac(410, d1[0], d1[1], d1[2], d2[0], d2[1]))
	for u := int64(1); u <= users; u++ {
		if p, err := r.PickDailyProblem(ctx, 410+u); err != nil || p == nil || p.ID != d2[2] {
			t.Fatalf("D1 做完后应外扩到 D2 没做过的 %d，got %+v (err %v)", d2[2], p, err)
		}
	}
	// D1 / D2 全做完 → 兜底池里未设难度的题
	dailySubs(t, r, ac(420, d1[0], d1[1], d1[2], d2[0], d2[1], d2[2]))
	for u := int64(1); u <= users; u++ {
		if p, err := r.PickDailyProblem(ctx, 420+u); err != nil || p == nil || p.ID != unset {
			t.Fatalf("各档做完应兜底到未设难度的 %d，got %+v (err %v)", unset, p, err)
		}
	}
	// 连兜底池里的也做过 → 没有可推荐的题
	dailySubs(t, r, ac(430, d1[0], d1[1], d1[2], d2[0], d2[1], d2[2], unset))
	for u := int64(1); u <= users; u++ {
		if p, err := r.PickDailyProblem(ctx, 430+u); err != nil || p != nil {
			t.Fatalf("全做过应返回 nil（前端整卡隐藏），got %+v (err %v)", p, err)
		}
		if r.isMyDaily(ctx, 430+u, unset) {
			t.Fatal("没有今日挑战题时任何题都不应判成今日挑战")
		}
	}
}
