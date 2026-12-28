package repo

import (
	"context"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"soj/internal/testdata"
)

// 代码查重的三条取数：范围口径、取消成绩与未公开的进出、分批、上限、执行计划走索引。
func TestCodeSimQueries(t *testing.T) {
	r := openTestRepo(t)
	ctx := context.Background()
	if err := r.Bootstrap(ctx, testdata.NewLocalFS(t.TempDir())); err != nil { // 建索引，与真实库同型
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	ins := func(sid, uid, pid int64, extra bson.M) {
		doc := bson.M{"_id": sid, "uid": uid, "pid": pid, "createdAt": t0.Add(time.Duration(sid) * time.Minute),
			"published": true, "status": StatusAccepted, "code": "int main(){return 0;}"}
		for k, v := range extra {
			doc[k] = v
		}
		insert(t, r, doc)
	}
	ids := func(list []*Submission) []int64 {
		out := make([]int64, 0, len(list))
		for _, s := range list {
			out = append(out, s.ID)
		}
		return out
	}
	equal := func(name string, got []int64, want ...int64) {
		if len(got) != len(want) {
			t.Fatalf("%s：got %v want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s：got %v want %v", name, got, want)
			}
		}
	}

	ins(1, 1, 10, nil)
	ins(2, 1, 11, bson.M{"published": false})        // 赛内未公开：作业范围不算
	ins(3, 2, 10, bson.M{"status": StatusPending})   // 排队中
	ins(4, 2, 10, bson.M{"scoreCancelled": true})    // 取消成绩
	ins(5, 3, 10, bson.M{"lang": "java"})            // 不支持的语言
	ins(6, 3, 10, bson.M{"status": StatusCancelled}) // 取消评测
	ins(7, 2, 11, nil)
	ins(8, 9, 10, nil) // 范围外的学生

	// 作业范围：成员 × 题目 × 已公开
	stubs, err := r.CodeSimStubs(ctx, CodeSimFilter{UIDs: []int64{1, 2}, PIDs: []int64{10, 11}, PublishedOnly: true})
	if err != nil {
		t.Fatalf("CodeSimStubs: %v", err)
	}
	equal("作业范围", ids(stubs), 1, 7)
	for _, empty := range []CodeSimFilter{
		{PublishedOnly: true, UIDs: []int64{1}},
		{PublishedOnly: true, PIDs: []int64{10}},
	} {
		got, err := r.CodeSimStubs(ctx, empty)
		if err != nil || len(got) > 0 {
			t.Errorf("空作业或空班级应没有提交：%v %v", ids(got), err)
		}
	}
	if stubs[0].Code != "" || stubs[0].UID != 1 || stubs[0].Language != "cpp" || stubs[0].Status != StatusAccepted || stubs[0].CreatedAt.IsZero() {
		t.Errorf("瘦字段应带 uid / lang / status / 时间且不带代码：%+v", stubs[0])
	}

	// 场次范围：含本场未公开提交（9），别场的（10、11）与不属于任何场次的未公开提交（2）都不算
	ins(9, 5, 10, bson.M{"published": false, "contestId": int64(77)})
	ins(10, 5, 10, bson.M{"contestId": int64(78)})
	ins(11, 5, 10, bson.M{"examId": int64(77)})
	stubs, err = r.CodeSimStubs(ctx, CodeSimFilter{RoundKind: KindContest, RoundID: 77})
	if err != nil {
		t.Fatalf("CodeSimStubs: %v", err)
	}
	equal("场次范围", ids(stubs), 9)

	// 批量取码：按号升序、缺号跳过、跨批拼接
	defer func(b int) { codeSimBatch = b }(codeSimBatch)
	codeSimBatch = 2
	codes, err := r.CodeSimCodes(ctx, []int64{7, 1, 999, 11, 10})
	if err != nil {
		t.Fatalf("CodeSimCodes: %v", err)
	}
	equal("批量取码", ids(codes), 1, 7, 10, 11)
	if codes[0].Code != "int main(){return 0;}" {
		t.Errorf("取码应带代码：%+v", codes[0])
	}

	// 历史基线：before 之前、已公开、限定语言、最新在前、条数封顶
	for sid := int64(20); sid < 28; sid++ {
		ins(sid, 1, 30, nil)
	}
	ins(29, 1, 30, bson.M{"lang": "python3", "createdAt": t0.Add(40 * time.Minute)})
	ins(30, 1, 30, bson.M{"published": false, "createdAt": t0.Add(41 * time.Minute)})
	defer func(n int) { codeSimHistoryN = n }(codeSimHistoryN)
	codeSimHistoryN = 4
	hist, err := r.CodeSimHistory(ctx, 1, []string{"c", "cpp"}, t0.Add(40*time.Minute))
	if err != nil {
		t.Fatalf("CodeSimHistory: %v", err)
	}
	equal("历史基线", ids(hist), 27, 26, 25, 24)
	if hist[0].Code == "" || hist[0].UID != 0 {
		t.Errorf("基线只需 lang 与 code：%+v", hist[0])
	}

	// 上限：范围候选超限报错
	defer func(n int) { codeSimStubLimit = n }(codeSimStubLimit)
	large := CodeSimFilter{UIDs: []int64{1}, PIDs: []int64{30}, PublishedOnly: true}
	codeSimStubLimit = 5
	if _, err := r.CodeSimStubs(ctx, large); err != ErrCodeSimTooMany {
		t.Errorf("超限应返回 ErrCodeSimTooMany，got %v", err)
	}
	codeSimStubLimit = 100
	if _, err := r.CodeSimStubs(ctx, large); err != nil {
		t.Errorf("限内不应报错：%v", err)
	}

	// 执行计划：三种查询都必须走索引，不得全表扫
	for _, c := range []struct {
		name   string
		filter bson.M
	}{
		{"作业范围", bson.M{"uid": bson.M{"$in": []int64{1, 2}}, "pid": bson.M{"$in": []int64{10, 11}}, "published": true}},
		{"场次范围", bson.M{"contestId": int64(77)}},
		{"历史基线", bson.M{"uid": int64(1), "published": true, "lang": bson.M{"$in": []string{"c", "cpp"}}, "createdAt": bson.M{"$lt": t0}}},
	} {
		f := codeSimLive()
		for k, v := range c.filter {
			f[k] = v
		}
		var res bson.M
		if err := r.db.RunCommand(ctx, bson.D{{Key: "explain", Value: bson.D{{Key: "find", Value: r.submissions.Name()}, {Key: "filter", Value: f}}}}).Decode(&res); err != nil {
			t.Fatalf("explain %s: %v", c.name, err)
		}
		raw, _ := bson.MarshalExtJSON(res["queryPlanner"], false, false)
		if plan := string(raw); !strings.Contains(plan, "IXSCAN") || strings.Contains(plan, "COLLSCAN") {
			t.Errorf("%s应走索引，实际计划 %s", c.name, plan)
		}
	}
}
