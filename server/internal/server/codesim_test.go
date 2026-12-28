package server

// 代码查重 handler 测试（fake repo，无 Mongo）：范围权限矩阵、单任务 409、取消、
// 结果缓存只对范围管理者可见、阈值过滤与相似组重组、对照接口只认池内提交、
// worker panic → failed、超限提示、结果缓存淘汰与过期。
// 响应形状 {"code":0,"data":…} / {"code":1,"message":…}。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"soj/internal/codesim"
	"soj/internal/repo"
)

type simFake struct {
	*fakeRepo
	memberIDs []int64
	stubs     []*repo.Submission
	stubsErr  error
	codes     map[int64]*repo.Submission
	history   map[int64][]*repo.Submission
	gate      chan struct{} // 非 nil 时 CodeSimHistory 阻塞到关闭或取消（观察 running 态）
	panicOn   string        // "stubs" / "codes"：对应方法 panic
}

func (f *simFake) ClassMemberIDs(context.Context, int64) ([]int64, error) { return f.memberIDs, nil }

func (f *simFake) CodeSimStubs(context.Context, repo.CodeSimFilter) ([]*repo.Submission, error) {
	if f.panicOn == "stubs" {
		panic("boom-stubs")
	}
	return f.stubs, f.stubsErr
}

func (f *simFake) CodeSimCodes(_ context.Context, ids []int64) ([]*repo.Submission, error) {
	if f.panicOn == "codes" {
		panic("boom-codes")
	}
	var out []*repo.Submission
	for _, id := range ids {
		if s := f.codes[id]; s != nil {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *simFake) CodeSimHistory(ctx context.Context, uid int64, _ []string, _ time.Time) ([]*repo.Submission, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done(): // 真库查询同样随 ctx 取消返回
			return nil, ctx.Err()
		}
	}
	return f.history[uid], nil
}

const (
	simSrcA = "#include <bits/stdc++.h>\nusing namespace std;\nint n, m;\nlong long a[100005], s[100005];\nvoid build() {\n    s[0] = 0;\n    for (int i = 1; i <= n; i++) {\n        s[i] = s[i - 1] + a[i];\n    }\n}\nlong long query(int l, int r) {\n    if (l > r) swap(l, r);\n    return s[r] - s[l - 1];\n}\nint main() {\n    scanf(\"%d%d\", &n, &m);\n    for (int i = 1; i <= n; i++) {\n        scanf(\"%lld\", &a[i]);\n    }\n    build();\n    for (int i = 1; i <= m; i++) {\n        int x, y;\n        scanf(\"%d%d\", &x, &y);\n        printf(\"%lld\\n\", query(x, y));\n    }\n    return 0;\n}\n"
	simSrcB = "#include <bits/stdc++.h>\nusing namespace std;\nint cnt, qq;\nlong long arr[100005], pre[100005];\nvoid makePre() {\n    pre[0] = 0;\n    for (int k = 1; k <= cnt; k++) {\n        pre[k] = pre[k - 1] + arr[k];\n    }\n}\nlong long ask(int lo, int hi) {\n    if (lo > hi) swap(lo, hi);\n    return pre[hi] - pre[lo - 1];\n}\nint main() {\n    scanf(\"%d%d\", &cnt, &qq);\n    for (int k = 1; k <= cnt; k++) {\n        scanf(\"%lld\", &arr[k]);\n    }\n    makePre();\n    for (int k = 1; k <= qq; k++) {\n        int u, v;\n        scanf(\"%d%d\", &u, &v);\n        printf(\"%lld\\n\", ask(u, v));\n    }\n    return 0;\n}\n"
	// 丙：独立写法 + AI 讲解注释 + 长命名 / 空行 / 多函数（风格明显偏离朴素基线）
	simSrcAI = "#include <bits/stdc++.h>\nusing namespace std;\n\n/* 思路：前缀和\n时间复杂度：O(n + m)\n步骤：\n1. 读入数组\n2. 逐个累加得到前缀和\n3. 每个询问用前缀和相减 */\n\nvector<long long> buildPrefix(const vector<int>& values) {\n    vector<long long> prefix(values.size() + 1, 0);\n    for (size_t i = 0; i < values.size(); i++) {\n        prefix[i + 1] = prefix[i] + values[i];\n    }\n    return prefix;\n}\n\nlong long rangeSum(const vector<long long>& prefix, int left, int right) {\n    return prefix[right] - prefix[left - 1];\n}\n\nint main() {\n    int n, m;\n    cin >> n >> m;\n\n    vector<int> values(n);\n    for (int i = 0; i < n; i++) {\n        cin >> values[i];\n    }\n\n    vector<long long> prefix = buildPrefix(values);\n    while (m--) {\n        int left, right;\n        cin >> left >> right;\n        cout << rangeSum(prefix, left, right) << \"\\n\";\n    }\n    return 0;\n}\n"
	// 丁：抄了甲的前半段（全局变量 + build），主函数另写 → 中等相似
	simSrcD = "#include <bits/stdc++.h>\nusing namespace std;\nint n, m;\nlong long a[100005], s[100005];\nvoid build() {\n    s[0] = 0;\n    for (int i = 1; i <= n; i++) {\n        s[i] = s[i - 1] + a[i];\n    }\n}\nint main() {\n    scanf(\"%d\", &n);\n    for (int i = 1; i <= n; i++) {\n        scanf(\"%lld\", &a[i]);\n    }\n    build();\n    for (int i = 1; i <= n; i++) {\n        printf(\"%lld \", s[i]);\n    }\n    return 0;\n}\n"
)

func simPlain(k int) string {
	return fmt.Sprintf("int main(){\n    int n, m, s = 0;\n    cin >> n >> m;\n    for (int i = 0; i < n; i++) { int x; cin >> x; if (x %% %d == 0) s += x; }\n    cout << s + m << endl;\n    return 0;\n}\n", k)
}

var simT0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// simWorld 一套固定数据：班级 1（建班人 7、班级管理员 8、学生 9）、作业 5（题 100）、月考 3（组织者 7）。
// 甲（9）原始、乙（11）抄甲改名（上一份 #4 是短码）、丙（12）独立 + AI 讲解（有 6 份朴素历史）。
func simWorld() (*Handlers, *simFake) {
	f := &simFake{fakeRepo: baseFake(), codes: map[int64]*repo.Submission{}, history: map[int64][]*repo.Submission{}}
	f.classes[1] = &repo.Class{ID: 1, Name: "一班", OwnerID: 7}
	f.memberRoles[[2]int64{1, 8}] = repo.ClassRoleAdmin
	f.assignments[5] = &repo.Assignment{ID: 5, ClassID: 1, Title: "作业一", Problems: []int64{100}}
	f.rounds = []*repo.Contest{{ID: 3, Title: "月考", CreatedBy: 7, Start: simT0}}
	f.memberIDs = []int64{7, 8, 9, 11, 12}
	f.stubs = []*repo.Submission{simSub(1, 9, "甲", simSrcA, 10), simSub(4, 11, "乙", "int main(){int a,b;cin>>a>>b;cout<<a+b;}", 11),
		simSub(2, 11, "乙", simSrcB, 12), simSub(3, 12, "丙", simSrcAI, 30)}
	f.stubs[1].Status = repo.StatusWrongAnswer // 乙的上一份没过 → 代表提交是之后通过的那份
	for _, s := range f.stubs {
		f.codes[s.ID] = s
	}
	f.codes[777] = simSub(777, 42, "外人", simSrcA, 1) // 不在范围内的提交
	// 甲设了昵称 → 展示名用昵称；乙丙没设昵称 → 沿用登录名
	f.users[9] = &repo.User{ID: 9, Username: "甲", Nickname: "甲同学"}
	for k := 1; k <= 6; k++ {
		f.history[12] = append(f.history[12], &repo.Submission{ID: int64(100 + k), Language: "cpp", Code: simPlain(k)})
	}
	h := newTestHandlers(f.fakeRepo)
	h.repo = f // 查重相关方法挂在 simFake 上
	return h, f
}

func simSub(sid, uid int64, name, code string, min int) *repo.Submission {
	return &repo.Submission{ID: sid, UID: uid, Username: name, ProblemID: 100, ProblemTitle: "前缀和", Language: "cpp",
		Status: repo.StatusAccepted, CreatedAt: simT0.Add(time.Duration(min) * time.Minute), Code: code}
}

var simOwn = []string{repo.PermClassEditOwn}

// simCall 直接调 handler（登录态 + handler 内范围权限；游客不注入身份）。
func simCall(handler gin.HandlerFunc, method, target, body string, uid int64, role string, perms ...string) (int, map[string]any) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, target, nil)
	}
	c.Request = req
	if role != "" {
		c.Set("uid", uid)
		c.Set("uname", "tester")
		c.Set("role", role)
		c.Set("perms", perms)
	}
	handler(c)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func simData(t *testing.T, code int, res map[string]any) map[string]any {
	t.Helper()
	if code != http.StatusOK {
		t.Fatalf("status %d： %v", code, res["message"])
	}
	d, _ := res["data"].(map[string]any)
	return d
}

// simWait 等当前任务离开 running，返回最终快照。
func simWait(t *testing.T, h *Handlers) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.simMu.Lock()
		job := h.simTask
		h.simMu.Unlock()
		if job != nil && !job.running() {
			return job.snapshot()
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("查重任务 5 秒内未结束")
	return nil
}

// simScan 以班主身份启动作业 5 的扫描并等它结束。
func simScan(t *testing.T, h *Handlers) map[string]any {
	t.Helper()
	if code, res := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...); code != 200 {
		t.Fatalf("启动扫描：%d %v", code, res)
	}
	return simWait(t, h)
}

// simWaitFetch 等任务走到取风格基线那一步（取候选、取码两步已完成）。
func simWaitFetch(t *testing.T, h *Handlers) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		h.simMu.Lock()
		job := h.simTask
		h.simMu.Unlock()
		if job != nil {
			snap := job.snapshot()
			if snap["done"].(int) >= 2 {
				return snap
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("查重任务 5 秒内未走到取基线")
	return nil
}

// simHints 线索行 → {提交号: "code,code,"}。
func simHints(t *testing.T, d map[string]any) map[string]string {
	t.Helper()
	reps := d["reps"].([]any)
	out := map[string]string{}
	for _, s := range d["signals"].([]any) {
		row := s.(map[string]any)
		sid := fmt.Sprint(reps[int(row["rep"].(float64))].(map[string]any)["sid"])
		for _, hh := range row["hints"].([]any) {
			out[sid] += hh.(map[string]any)["code"].(string) + ","
		}
	}
	return out
}

func TestSimScopePermissions(t *testing.T) {
	h, _ := simWorld()
	cases := []struct {
		name   string
		target string
		uid    int64
		role   string
		perms  []string
		want   int
	}{
		{"建班人可查作业", "/?kind=assignment&id=5", 7, "teacher", simOwn, 200},
		{"班级管理员可查作业", "/?kind=assignment&id=5", 8, "teacher", simOwn, 200},
		{"学生不可查作业", "/?kind=assignment&id=5", 9, "default", nil, 403},
		{"别班老师不可查作业", "/?kind=assignment&id=5", 10, "teacher", simOwn, 403},
		{"持改全部班级者可查", "/?kind=assignment&id=5", 10, "admin", []string{repo.PermClassEditAll}, 200},
		{"作业不存在", "/?kind=assignment&id=99", 7, "teacher", simOwn, 404},
		{"组织者可查场次", "/?kind=round&round=exam&id=3", 7, "teacher", nil, 200},
		{"非组织者不可查场次", "/?kind=round&round=exam&id=3", 9, "default", nil, 403},
		{"班级管理权不能查场次", "/?kind=round&round=exam&id=3", 8, "teacher", simOwn, 403},
		{"root 可查任意场次", "/?kind=round&round=exam&id=3", 1, repo.RoleRoot, nil, 200},
		{"场次不存在", "/?kind=round&round=exam&id=99", 7, "teacher", nil, 404},
		{"场次 kind 不合法", "/?kind=round&round=quiz&id=3", 7, "teacher", nil, 400},
		{"缺 id", "/?kind=assignment", 7, "teacher", simOwn, 400},
		{"不认识的 kind", "/?kind=class&id=1", 7, "teacher", simOwn, 400},
		{"游客不可查", "/?kind=assignment&id=5", 0, "", nil, 403},
	}
	for _, c := range cases {
		code, res := simCall(h.SimScope, http.MethodGet, c.target, "", c.uid, c.role, c.perms...)
		if code != c.want {
			t.Errorf("%s：status %d want %d（%v）", c.name, code, c.want, res["message"])
		}
	}
	// 进度、取消、结果及对照与启动扫描使用相同的范围权限。
	for name, handler := range map[string]gin.HandlerFunc{
		"scan": h.SimScan, "status": h.SimScanStatus, "cancel": h.SimScanCancel,
		"result": h.SimScanResult, "pair": h.SimPair,
	} {
		method := http.MethodGet
		if name == "scan" || name == "cancel" {
			method = http.MethodPost
		}
		if code, _ := simCall(handler, method, "/?kind=assignment&id=5", `{"kind":"assignment","id":5}`, 9, "default"); code != 403 {
			t.Errorf("学生调 %s 应 403：got %d", name, code)
		}
		if code, _ := simCall(handler, method, "/?kind=round&round=exam&id=3", `{"kind":"round","round":"exam","id":3}`, 8, "teacher", simOwn...); code != 403 {
			t.Errorf("非组织者调 %s 应 403：got %d", name, code)
		}
	}

	code, res := simCall(h.SimScope, http.MethodGet, "/?kind=assignment&id=5", "", 7, "teacher", simOwn...)
	d := simData(t, code, res)
	if d["title"] != "作业一" || d["students"] != float64(3) || d["problems"] != float64(1) || d["submissions"] != float64(4) || d["cached"] != false {
		t.Errorf("范围摘要不对：%v", d)
	}
	_, res = simCall(h.SimScope, http.MethodGet, "/?kind=round&round=exam&id=3", "", 7, "teacher")
	if d = res["data"].(map[string]any); d["title"] != "月考" || d["round"] != "exam" || d["start"] == nil {
		t.Errorf("场次范围摘要不对：%v", d)
	}
}

func TestSimScanFlow(t *testing.T) {
	h, f := simWorld()
	const scope = "/?kind=assignment&id=5"

	// 还没扫：结果 404；状态 idle
	if code, _ := simCall(h.SimScanResult, http.MethodGet, scope, "", 7, "teacher", simOwn...); code != 404 {
		t.Errorf("未扫描时结果应 404：got %d", code)
	}
	if code, res := simCall(h.SimScanStatus, http.MethodGet, scope, "", 7, "teacher", simOwn...); code != 200 || res["data"].(map[string]any)["state"] != "idle" {
		t.Errorf("未扫描时状态应 idle：%d %v", code, res)
	}

	// 基线取数阻塞住 → 观察进行中：第二次启动 409（别的范围也 409）、取消 → cancelled
	f.gate = make(chan struct{})
	if code, res := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...); code != 200 || res["data"].(map[string]any)["started"] != true {
		t.Fatalf("启动扫描：%d %v", code, res)
	}
	if code, _ := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...); code != http.StatusConflict {
		t.Errorf("进行中再启动应 409：got %d", code)
	}
	if code, _ := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"round","round":"exam","id":3}`, 7, "teacher"); code != http.StatusConflict {
		t.Errorf("全站单槽：别的范围也应 409：got %d", code)
	}
	simWaitFetch(t, h)
	_, res := simCall(h.SimScanStatus, http.MethodGet, scope, "", 7, "teacher", simOwn...)
	if d := res["data"].(map[string]any); d["state"] != "running" || d["phase"] != "fetch" || d["total"] != float64(3+3) || d["done"].(float64) < 2 || d["by"] != "tester" {
		t.Errorf("进行中状态不对：%v", d)
	}
	if code, _ := simCall(h.SimScanResult, http.MethodGet, scope, "", 7, "teacher", simOwn...); code != 404 {
		t.Errorf("进行中不应有结果：got %d", code)
	}
	// 同一位老师在另一场次的旧页面发起取消，不应中断本作业的任务。
	if code, res := simCall(h.SimScanCancel, http.MethodPost, "/", `{"kind":"round","round":"exam","id":3}`, 7, "teacher"); code != 200 || simData(t, code, res)["cancel_requested"] != false {
		t.Fatalf("不同范围不能取消：%d %v", code, res)
	}
	const body = `{"kind":"assignment","id":5}`
	if code, _ := simCall(h.SimScanCancel, http.MethodPost, "/", body, 9, "default"); code != 403 {
		t.Fatalf("学生不能取消：%d", code)
	}
	if code, res := simCall(h.SimScanCancel, http.MethodPost, "/", body, 7, "teacher", simOwn...); code != 200 || simData(t, code, res)["cancel_requested"] != true {
		t.Fatalf("作业管理员应能取消：%d %v", code, res)
	}
	if snap := simWait(t, h); snap["state"] != "cancelled" {
		t.Errorf("取消后应 cancelled：%v", snap)
	}
	if code, res := simCall(h.SimScanCancel, http.MethodPost, "/", body, 7, "teacher", simOwn...); code != 200 || simData(t, code, res)["cancel_requested"] != false {
		t.Errorf("没有任务时不应触发取消：%d %v", code, res)
	}

	// 参数：学生不能启动；缺 id 400；请求体不是 JSON 400
	if code, _ := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 9, "default"); code != 403 {
		t.Errorf("学生启动应 403：got %d", code)
	}
	if code, _ := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment"}`, 7, "teacher", simOwn...); code != 400 {
		t.Errorf("缺 id 应 400：got %d", code)
	}
	if code, _ := simCall(h.SimScan, http.MethodPost, "/", `not json`, 7, "teacher", simOwn...); code != 400 {
		t.Errorf("请求体不是 JSON 应 400：got %d", code)
	}

	// 正常跑完
	f.gate = nil
	if code, res := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5,"threshold":0.5}`, 7, "teacher", simOwn...); code != 200 {
		t.Fatalf("启动扫描：%d %v", code, res)
	}
	if snap := simWait(t, h); snap["state"] != "done" || snap["error"] != "" || snap["phase"] != "scan" {
		t.Fatalf("应跑完：%v", snap)
	}
	_, res = simCall(h.SimScanStatus, http.MethodGet, scope, "", 7, "teacher", simOwn...)
	if d := res["data"].(map[string]any); d["state"] != "done" || d["cached"] != true {
		t.Errorf("跑完后状态应 done（缓存命中）：%v", d)
	}
	_, res = simCall(h.SimScope, http.MethodGet, scope, "", 7, "teacher", simOwn...)
	if d := res["data"].(map[string]any); d["cached"] != true {
		t.Errorf("范围摘要应报已有结果：%v", d)
	}

	// 结果：一对（甲乙）、一个组、两行线索（乙 提交突变；丙 惯用语 + 风格偏离）；代表提交只含被引用者
	code, res := simCall(h.SimScanResult, http.MethodGet, scope, "", 7, "teacher", simOwn...)
	d := simData(t, code, res)
	reps, pairs, groups, signals := d["reps"].([]any), d["pairs"].([]any), d["groups"].([]any), d["signals"].([]any)
	if len(pairs) != 1 || len(groups) != 1 || len(signals) != 2 || len(reps) != 3 {
		t.Fatalf("结果形状不对：reps %d pairs %d groups %d signals %d", len(reps), len(pairs), len(groups), len(signals))
	}
	p := pairs[0].(map[string]any)
	if p["sim"].(float64) < 0.99 || p["verbatim"].(float64) > 0.1 || p["pivot_only"] != false || p["longest_lines"].(float64) < 20 {
		t.Errorf("甲乙：归一后高度相似、原文不一致、最长相同片段跨多行：%v", p)
	}
	sid := func(i int) string { return fmt.Sprint(reps[i].(map[string]any)["sid"]) }
	if sid(int(p["a"].(float64))) != "1" || sid(int(p["b"].(float64))) != "2" {
		t.Errorf("相似对应指向甲（#1）与乙（#2）：%v %v", p, reps)
	}
	g := groups[0].(map[string]any)
	if g["pid"].(float64) != 100 || len(g["members"].([]any)) != 2 || g["max_sim"].(float64) < 0.99 {
		t.Errorf("相似组不对：%v", g)
	}
	if got := simHints(t, d); got["2"] != "jump," || got["3"] != "markers,style," || len(got) != 2 {
		t.Errorf("线索不对：%v", got)
	}
	for _, r := range reps { // 线索行不出现的甲也在相似对里 → 三人都在；代表提交带上一份指针
		m := r.(map[string]any)
		if m["sid"] == "2" && m["prev_sid"] != float64(4) {
			t.Errorf("乙的代表提交应带上一份 #4：%v", m)
		}
		if m["uname"] == "" || m["pid"] != float64(100) || m["lines"] == float64(0) || m["tokens"] == float64(0) || m["short"] == true {
			t.Errorf("代表提交字段不全：%v", m)
		}
		if (m["sid"] == "1" && m["uname"] != "甲同学") || (m["sid"] == "2" && m["uname"] != "乙") {
			t.Errorf("展示名应昵称优先、缺省回落登录名：%v", m)
		}
	}
	st := d["stats"].(map[string]any)
	if st["reps"].(float64) != 3 || st["pairs"].(float64) != 1 || st["groups"].(float64) != 1 || st["signals"].(float64) != 2 || st["students"].(float64) != 3 || st["problems"].(float64) != 1 {
		t.Errorf("统计不对：%v", st)
	}
	if d["threshold"] != 0.5 {
		t.Errorf("默认阈值应为 0.5：%v", d["threshold"])
	}

	// 结果可见性：学生 / 别班老师 403；别的范围 404
	if code, _ := simCall(h.SimScanResult, http.MethodGet, scope, "", 9, "default"); code != 403 {
		t.Errorf("学生读结果应 403：got %d", code)
	}
	if code, _ := simCall(h.SimScanResult, http.MethodGet, scope, "", 10, "teacher", simOwn...); code != 403 {
		t.Errorf("别班老师读结果应 403：got %d", code)
	}
	if code, _ := simCall(h.SimScanResult, http.MethodGet, "/?kind=round&round=exam&id=3", "", 7, "teacher"); code != 404 {
		t.Errorf("没扫过的范围应 404：got %d", code)
	}

	// 对照接口：池内两份 → 代码 + 改名文本（两份改名后逐字相同）+ 比对结果
	code, res = simCall(h.SimPair, http.MethodGet, scope+"&a=1&b=2", "", 7, "teacher", simOwn...)
	d = simData(t, code, res)
	a, b := d["a"].(map[string]any), d["b"].(map[string]any)
	if a["code"].(string) != simSrcA || b["code"].(string) != simSrcB || a["uname"] != "甲同学" || b["uname"] != "乙" || a["lines"] == float64(0) {
		t.Errorf("对照两侧基本信息不对（甲有昵称用昵称、乙沿用登录名）：%v %v", a, b)
	}
	ra, rb := a["renamed"].(string), b["renamed"].(string)
	if ra != rb || !regexp.MustCompile(`\bint v\d+, v\d+;`).MatchString(ra) || strings.Contains(rb, "pre[") || strings.Contains(ra, "s[") {
		t.Errorf("改名文本应相同且不含原变量名：\n%s\n---\n%s", ra, rb)
	}
	if m := d["match"].(map[string]any); m["sim"].(float64) < 0.99 {
		t.Errorf("对照比对结果不对：%v", m)
	}
	// 「同题上一份」也在允许范围内（提交突变线索要能点开对比）
	if code, _ = simCall(h.SimPair, http.MethodGet, scope+"&a=2&b=4", "", 7, "teacher", simOwn...); code != 200 {
		t.Errorf("代表提交与其上一份应可对照：got %d", code)
	}
	for _, q := range []string{"a=1&b=777", "a=777&b=777", "a=1&b=1", "a=abc&b=1", "a=777"} {
		if code, _ := simCall(h.SimPair, http.MethodGet, scope+"&"+q, "", 7, "teacher", simOwn...); code != 404 {
			t.Errorf("池外 / 同号 / 缺参应 404（%s）：got %d", q, code)
		}
	}
	// 只带 a：取单份代码（线索弹窗用），不带另一侧与比对结果
	code, res = simCall(h.SimPair, http.MethodGet, scope+"&a=3", "", 7, "teacher", simOwn...)
	if d = simData(t, code, res); d["a"] == nil || d["b"] != nil || d["match"] != nil || d["a"].(map[string]any)["code"].(string) != simSrcAI {
		t.Errorf("单份取码不对：%v", d)
	}
	// 结果过期后对照也读不到
	h.simMu.Lock()
	for _, j := range h.simCache {
		j.EndedAt = time.Now().Add(-2 * simResultTTL)
	}
	h.simMu.Unlock()
	if code, _ := simCall(h.SimPair, http.MethodGet, scope+"&a=1&b=2", "", 7, "teacher", simOwn...); code != 404 {
		t.Errorf("结果过期后对照应 404：got %d", code)
	}
	if code, _ := simCall(h.SimScanResult, http.MethodGet, scope, "", 7, "teacher", simOwn...); code != 404 {
		t.Errorf("结果过期后应 404：got %d", code)
	}
}

// 即使没有任何相似组，四个列表也要能直接遍历，线索和未过滤的统计仍须可用。
func TestSimEmptyGroups(t *testing.T) {
	const short = "int main(){return 0;}"
	for _, tc := range []struct {
		name                       string
		codes                      []string
		sameStudent, otherProblem  bool
		short, comparable, signals int
	}{
		{name: "无提交"},
		{name: "单人重复短码", codes: []string{short, short}, sameStudent: true, short: 1},
		{name: "单人重复长码", codes: []string{simSrcA, simSrcB}, sameStudent: true},
		{name: "仅有线索", codes: []string{simSrcAI}, signals: 1},
		{name: "分属两题", codes: []string{simSrcA, simSrcA}, otherProblem: true},
		{name: "仅一份够长", codes: []string{simSrcA, short}, short: 1},
		{name: "同题未达阈值", codes: []string{simSrcA, simSrcD}, comparable: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, f := simWorld()
			f.stubs = nil
			for i, code := range tc.codes {
				uid := int64(9 + i)
				if tc.sameStudent {
					uid = 9
				}
				sub := simSub(int64(20+i), uid, "学生", code, 10+i)
				if tc.otherProblem {
					sub.ProblemID += int64(i)
				}
				f.stubs = append(f.stubs, sub)
				f.codes[sub.ID] = sub
			}
			if snap := simScan(t, h); snap["state"] != "done" {
				t.Fatal(snap)
			}
			const scope = "/?kind=assignment&id=5"
			status, res := simCall(h.SimScanResult, http.MethodGet, scope+"&min=0.9", "", 7, "teacher", simOwn...)
			d := simData(t, status, res)
			for key, want := range map[string]int{"pairs": 0, "groups": 0, "signals": tc.signals, "reps": tc.signals} {
				if list, ok := d[key].([]any); !ok || len(list) != want {
					t.Errorf("%s 应为长度 %d 的数组，得到 %#v", key, want, d[key])
				}
			}
			stats := d["stats"].(map[string]any)
			for key, want := range map[string]int{"submissions": len(tc.codes), "short": tc.short, "comparable": tc.comparable} {
				if stats[key] != float64(want) {
					t.Errorf("stats.%s = %v，期望 %d", key, stats[key], want)
				}
			}
			if tc.comparable > 0 {
				status, res = simCall(h.SimScanResult, http.MethodGet, scope+"&min=0.5", "", 7, "teacher", simOwn...)
				lo := simData(t, status, res)
				if len(lo["groups"].([]any)) != 1 || lo["stats"].(map[string]any)["comparable"] != float64(2) {
					t.Errorf("调低阈值应恢复相似组，可比份数不变：%v", lo)
				}
			}
		})
	}
}

func TestSimResultFilter(t *testing.T) {
	h, f := simWorld()
	const scope = "/?kind=assignment&id=5"
	// 丁（13）：抄了甲的前半段 → 与甲乙中等相似；三人成组
	ding := simSub(5, 13, "丁", simSrcD, 40)
	f.stubs = append(f.stubs, ding)
	f.codes[5] = ding

	if snap := simScan(t, h); snap["state"] != "done" {
		t.Fatalf("应跑完：%v", snap)
	}
	code, res := simCall(h.SimScanResult, http.MethodGet, scope, "", 7, "teacher", simOwn...)
	d := simData(t, code, res)
	pairs, groups := d["pairs"].([]any), d["groups"].([]any)
	if len(pairs) != 3 || len(groups) != 1 || len(groups[0].(map[string]any)["members"].([]any)) != 3 {
		t.Fatalf("默认阈值下应三对一组三人：pairs %d groups %v", len(pairs), groups)
	}
	// 相似对按相似度降序：甲乙最高
	if pairs[0].(map[string]any)["sim"].(float64) < pairs[1].(map[string]any)["sim"].(float64) {
		t.Errorf("相似对应按相似度降序：%v", pairs)
	}
	if got := simHints(t, d); got["1"] != "group," || got["2"] != "jump,group," || got["3"] != "markers,style," || got["5"] != "group," {
		t.Errorf("三人成组应挂「同源组」线索：%v", got)
	}

	// 阈值提到 90：只剩甲乙，相似组重组为两人
	_, res = simCall(h.SimScanResult, http.MethodGet, scope+"&min=0.9", "", 7, "teacher", simOwn...)
	d = res["data"].(map[string]any)
	pairs, groups = d["pairs"].([]any), d["groups"].([]any)
	if len(pairs) != 1 || len(groups) != 1 || len(groups[0].(map[string]any)["members"].([]any)) != 2 || d["threshold"] != 0.9 {
		t.Errorf("90%% 阈值应只剩甲乙两人一组：pairs %v groups %v threshold %v", pairs, groups, d["threshold"])
	}
	if sid := d["reps"].([]any)[int(pairs[0].(map[string]any)["a"].(float64))].(map[string]any)["sid"]; sid != float64(1) {
		t.Errorf("下标重排后应仍指向甲：%v", d["reps"])
	}
	if d["stats"].(map[string]any)["pairs"] != float64(1) {
		t.Errorf("统计里的对数应随过滤变：%v", d["stats"])
	}
	// 「同源组」线索随过滤后的组重算：90% 下只剩甲乙两人（不足 3 人）→ 甲丁的线索行整行消失、乙只剩提交突变
	if got := simHints(t, d); len(got) != 2 || got["2"] != "jump," || got["3"] != "markers,style," {
		t.Errorf("90%% 阈值下同源组线索应随组重算：%v", got)
	}
	if st := d["stats"].(map[string]any); st["signals"] != float64(2) || st["groups"] != float64(1) {
		t.Errorf("线索行数应随重算变：%v", st)
	}
	if len(d["reps"].([]any)) != 3 { // 甲乙（相似对）+ 丙（线索行）；丁只凭被去掉的线索行被引用，不再下发
		t.Errorf("只被去掉的线索行引用的代表提交不应下发：%d", len(d["reps"].([]any)))
	}
	// 越界 min 回落默认（与启动扫描同口径）
	_, res = simCall(h.SimScanResult, http.MethodGet, scope+"&min=0.99", "", 7, "teacher", simOwn...)
	if d = res["data"].(map[string]any); d["threshold"] != 0.5 || len(d["pairs"].([]any)) != 3 {
		t.Errorf("越界 min 应回落 0.5：%v %d", d["threshold"], len(d["pairs"].([]any)))
	}
}

// 低阈值下四人连成一组，调高后甲乙、丁戊之间不再相连。
func TestSimResultFilterSplitsGroup(t *testing.T) {
	h, f := simWorld()
	for _, s := range []*repo.Submission{simSub(5, 13, "丁", simSrcD, 40), simSub(6, 14, "戊", simSrcD, 50)} {
		f.stubs = append(f.stubs, s)
		f.codes[s.ID] = s
	}
	if snap := simScan(t, h); snap["state"] != "done" {
		t.Fatalf("扫描未完成：%v", snap)
	}
	for _, tc := range []struct {
		min          string
		groups, size int
	}{{"0.5", 1, 4}, {"0.9", 2, 2}, {"0.5", 1, 4}} {
		code, res := simCall(h.SimScanResult, http.MethodGet, "/?kind=assignment&id=5&min="+tc.min, "", 7, "teacher", simOwn...)
		d := simData(t, code, res)
		groups := d["groups"].([]any)
		if len(groups) != tc.groups {
			t.Fatalf("阈值 %s 应为 %d 组，实际 %v", tc.min, tc.groups, groups)
		}
		for _, g := range groups {
			if len(g.(map[string]any)["members"].([]any)) != tc.size {
				t.Errorf("阈值 %s 每组应为 %d 人，实际 %v", tc.min, tc.size, groups)
			}
		}
		if hints := simHints(t, d); strings.Contains(hints["1"], "group,") != (tc.size >= 3) {
			t.Errorf("阈值 %s 同源组线索未同步：%v", tc.min, hints)
		}
	}
}

func TestSimScanRoundAndFailures(t *testing.T) {
	h, f := simWorld()
	// 场次：组织者可扫、含开考时间 → 甲开考 3 分钟即「开考即过」；场次范围不算连续速通
	f.stubs[0].CreatedAt = simT0.Add(3 * time.Minute)
	if code, _ := simCall(h.SimScan, http.MethodPost, "/", `{"kind":"round","round":"exam","id":3}`, 7, "teacher"); code != 200 {
		t.Fatalf("组织者启动场次扫描：got %d", code)
	}
	if snap := simWait(t, h); snap["state"] != "done" {
		t.Fatalf("应跑完：%v", snap)
	}
	_, res := simCall(h.SimScanResult, http.MethodGet, "/?kind=round&round=exam&id=3", "", 7, "teacher")
	if got := simHints(t, res["data"].(map[string]any)); got["1"] != "early," || strings.Contains(got["2"], "streak") {
		t.Errorf("场次范围应出「开考即过」且无连续速通：%v", got)
	}

	// worker panic → failed（不是让进程退出）；之后可以重新启动
	f.panicOn = "stubs"
	simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...)
	if snap := simWait(t, h); snap["state"] != "failed" || !strings.Contains(snap["error"].(string), "查重任务异常") {
		t.Errorf("worker panic 应落 failed：%v", snap)
	}
	f.panicOn = "codes"
	simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...)
	if snap := simWait(t, h); snap["state"] != "failed" {
		t.Errorf("取码 panic 应落 failed：%v", snap)
	}
	if code, _ := simCall(h.SimScanResult, http.MethodGet, "/?kind=assignment&id=5", "", 7, "teacher", simOwn...); code != 404 {
		t.Errorf("失败的范围不应有结果：got %d", code)
	}
	_, res = simCall(h.SimScanStatus, http.MethodGet, "/?kind=assignment&id=5", "", 7, "teacher", simOwn...)
	if d := res["data"].(map[string]any); d["state"] != "failed" || d["error"] == "" {
		t.Errorf("状态应报 failed 与错误文案：%v", d)
	}

	// 取数错误：候选超上限 → 提示缩小范围；其它错误 → 读取失败
	f.panicOn = ""
	f.stubsErr = repo.ErrCodeSimTooMany
	simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...)
	if snap := simWait(t, h); snap["state"] != "failed" || !strings.Contains(snap["error"].(string), "范围过大") {
		t.Errorf("候选超上限应提示缩小范围：%v", snap)
	}
	f.stubsErr = errors.New("disk")
	simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...)
	if snap := simWait(t, h); snap["state"] != "failed" || snap["error"] != "读取提交失败" {
		t.Errorf("取数错误应落 failed：%v", snap)
	}

	// 代表提交超限 → failed 并提示缩小范围（不必等取码）
	f.stubsErr = nil
	for i := 0; i < codesim.MaxReps; i++ {
		f.stubs = append(f.stubs, &repo.Submission{ID: int64(10000 + i), UID: int64(500 + i), ProblemID: int64(200 + i), Language: "cpp", Status: repo.StatusAccepted, CreatedAt: simT0})
	}
	simCall(h.SimScan, http.MethodPost, "/", `{"kind":"assignment","id":5}`, 7, "teacher", simOwn...)
	if snap := simWait(t, h); snap["state"] != "failed" || !strings.Contains(snap["error"].(string), "范围过大") {
		t.Errorf("超限应落 failed 并提示缩小范围：%v", snap)
	}
}

func TestSimCacheEviction(t *testing.T) {
	h, _ := simWorld()
	base := time.Now().Add(-10 * time.Minute)
	for i := 0; i < simResultsCap+2; i++ {
		h.simPutCacheLocked(fmt.Sprintf("assignment::%d", i), &simJob{State: "done", EndedAt: base.Add(time.Duration(i) * time.Minute), Res: &codesim.Result{}})
	}
	if h.simGetCache("assignment::0") != nil || h.simGetCache("assignment::1") != nil {
		t.Error("超出容量应淘汰最旧的两个")
	}
	if h.simGetCache(fmt.Sprintf("assignment::%d", simResultsCap+1)) == nil || len(h.simCache) != simResultsCap {
		t.Errorf("最新的 %d 个应保留：%d", simResultsCap, len(h.simCache))
	}
	h.simPutCacheLocked("assignment::2", &simJob{State: "done", EndedAt: time.Now(), Res: &codesim.Result{}})
	if len(h.simCache) != simResultsCap || h.simGetCache("assignment::3") == nil {
		t.Error("重扫已有范围不应挤掉其它范围")
	}
	h.simPutCacheLocked("stale", &simJob{State: "done", EndedAt: time.Now().Add(-2 * simResultTTL), Res: &codesim.Result{}})
	if h.simGetCache("stale") != nil {
		t.Error("过期结果应读不到")
	}
	if h.simGetCache("missing") != nil {
		t.Error("不存在的范围应读不到")
	}
	if _, ok := h.simCache["assignment::9"]; !ok {
		t.Error("过期清理只清过期项，未过期的应保留")
	}
}
