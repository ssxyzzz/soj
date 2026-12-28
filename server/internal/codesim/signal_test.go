package codesim

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 带成套 AI 讲解注释的 C++（思路 / 复杂度 / 编号步骤 / 注意）。
const cppAI = `#include <bits/stdc++.h>
using namespace std;
/*
思路：前缀和
时间复杂度：O(n)
步骤：
1. 读入
2. 求前缀和
3. 回答询问
*/
int n, m, a[100005];
long long s[100005];
int main() {
    // 注意边界
    scanf("%d%d", &n, &m);
    for (int i = 1; i <= n; i++) {
        scanf("%d", &a[i]);
        s[i] = s[i - 1] + a[i];
    }
    while (m--) {
        int l, r;
        scanf("%d%d", &l, &r);
        printf("%lld\n", s[r] - s[l - 1]);
    }
    return 0;
}
`

func hintCodes(row SignalRow) string {
	var codes []string
	for _, h := range row.Hints {
		codes = append(codes, h.Code)
	}
	return strings.Join(codes, ",")
}

func TestMarkers(t *testing.T) {
	ai := Markers(mustDoc(t, "cpp", cppAI))
	for _, key := range []string{"ph:思路", "ph:复杂度", "ph:步骤", "ph:编号步骤", "ph:注意"} {
		if len(ai[key]) == 0 {
			t.Errorf("应命中惯用语 %s：%v", key, ai)
		}
	}
	if h, ok := MarkerHit(ai); !ok || h.Code != "markers" || !strings.Contains(h.Detail, "思路") || len(h.Evidence) < 4 {
		t.Errorf("成套讲解应成线索：%+v ok=%v", h, ok)
	}
	// 只有一句注意：不成线索
	one := Markers(mustDoc(t, "cpp", "int main() {\n    // 注意特判\n    int n; cin >> n; cout << n + 1 << endl;\n    return 0;\n}\n"))
	if _, ok := MarkerHit(one); ok {
		t.Errorf("单独一句注释不应成线索：%v", one)
	}
	// 普通学生代码：无命中
	if plain := Markers(mustDoc(t, "cpp", cppA)); len(plain) != 0 {
		t.Errorf("普通注释不应命中惯用语：%v", plain)
	}

	py := Markers(mustDoc(t, "python3", "from typing import List\n\ndef solve(n: int, a: List[int]) -> int:\n    \"\"\"Compute the answer.\"\"\"\n    return sum(a)\n\n@lru_cache\ndef g(x):\n    return x\n\nif __name__ == \"__main__\":\n    print(solve(3, [1, 2, 3]))\n"))
	for _, key := range []string{"py:typehint", "py:docstring", "py:typing", "py:decorator", "py:main"} {
		if len(py[key]) == 0 {
			t.Errorf("应命中 Python 构造 %s：%v", key, py)
		}
	}
	if h, ok := MarkerHit(py); !ok || !strings.Contains(h.Detail, "类型注解") {
		t.Errorf("Python 特有构造应成线索：%+v ok=%v", h, ok)
	}
	// 普通新手 Python：无命中
	if p := Markers(mustDoc(t, "python3", pyA)); len(p) != 0 {
		t.Errorf("普通 Python 不应命中：%v", p)
	}
	if Markers(nil) == nil {
		t.Error("nil 文档应返回空命中表")
	}
}

func TestMarkersPythonTypeHint(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		line      int // 首个带注解的 def 所在行，0 表示不应命中
	}{
		{"形参注解", "def f(x: int): return x", 1},
		{"仅返回值注解", "def f(x) -> int: return x", 1},
		{"空参数", "def f() -> None: pass", 1},
		{"多行签名与嵌套默认值", "async def f(\n    xs=tuple(range(3)),\n) -> list[int]: return list(xs)", 1},
		{"不带注解", "def f(x): return x", 0},
		{"函数体切片", "def f(x):\n    return x[1:2]", 0},
		{"函数体字典", "def f(x): return {'k': x}", 0},
		{"默认值内的冒号", "def f(x={'k': 1}, y=':', z=a[1:]): pass", 0},
		{"默认匿名函数", "def f(fn=lambda x: x): return fn(1)", 0},
		{"字符串内的右括号", "def f(x=')', y: int=2): return y", 1},
		{"默认匿名函数后还有形参注解", "def f(fn=lambda x: x, n: int=1): return fn(n)", 1},
		{"未闭合签名不吞下一函数", "def f(x\ndef g(y: int): return y", 2},
		{"证据只取首个带注解的函数", "def f(x): return x[:]\n\ndef g(y: int): return y\ndef h(z) -> int: return z", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Markers(mustDoc(t, "python3", tc.src))["py:typehint"]
			if tc.line == 0 {
				if len(got) != 0 {
					t.Errorf("误报类型注解：%v", got)
				}
				return
			}
			want := "L" + strconv.Itoa(tc.line) + ": def 带类型注解"
			if len(got) != 1 || got[0] != want {
				t.Errorf("类型注解证据 = %v，期望 %q", got, want)
			}
		})
	}
}

func TestDropClassTemplates(t *testing.T) {
	// 10 份里 4 份带「思路」（老师模板写法）→ 剔除；2 份带「复杂度」→ 保留
	all := make([]MarkerHits, 10)
	for i := range all {
		all[i] = MarkerHits{}
		if i < 4 {
			all[i]["ph:思路"] = []string{"L1: x"}
		}
		if i < 2 {
			all[i]["ph:复杂度"] = []string{"L2: y"}
		}
	}
	out, dropped := DropClassTemplates(all)
	if _, still := out[0]["ph:思路"]; still {
		t.Error("占 40% 的说法应按课堂模板剔除")
	}
	if _, still := out[0]["ph:复杂度"]; !still {
		t.Error("占 20% 的说法应保留")
	}
	if len(dropped) != 1 || dropped[0] != "思路" {
		t.Errorf("应报出被剔除的类别： %v", dropped)
	}
	// 小范围份数下限：两份里一份带（占 50%）不算课堂模板，保留
	small := make([]MarkerHits, 2)
	small[0], small[1] = MarkerHits{"ph:思路": []string{"L1: x"}}, MarkerHits{}
	out, dropped = DropClassTemplates(small)
	if _, still := out[0]["ph:思路"]; !still {
		t.Error("只有两份时一个人的说法不应被当成课堂模板剔除")
	}
	if len(dropped) != 0 {
		t.Errorf("小范围不应报剔除：%v", dropped)
	}
	// 三份里两份带（占 67%，但只有 2 份）→ 仍保留；三份都带 → 剔除
	three := make([]MarkerHits, 3)
	three[0], three[1] = MarkerHits{"ph:思路": []string{"L1: x"}}, MarkerHits{"ph:思路": []string{"L1: y"}}
	three[2] = MarkerHits{}
	if out, _ = DropClassTemplates(three); out[0]["ph:思路"] == nil {
		t.Error("两份带说法未到份数下限，应保留")
	}
	three[2]["ph:思路"] = []string{"L1: z"}
	if out, dropped = DropClassTemplates(three); out[0]["ph:思路"] != nil || len(dropped) != 1 {
		t.Errorf("三份都带应按课堂模板剔除：%v %v", out[0], dropped)
	}
	// 证据行去重：同一行命中同一说法只记一次
	h := MarkerHits{}
	h["ph:思路"] = appendUnique(appendUnique(h["ph:思路"], "L1: a"), "L1: a")
	if len(h["ph:思路"]) != 1 {
		t.Errorf("证据行应去重：%v", h)
	}
	// 同一行命中两个说法也只记一次
	hh := MarkerHits{"ph:思路": {"L1: 思路：前缀和"}, "ph:复杂度": {"L1: 思路：前缀和"}, "ph:步骤": {"L2: 步骤"}}
	if hint, ok := MarkerHit(hh); !ok || len(hint.Evidence) != 2 {
		t.Errorf("同一行命中两个说法只记一次：%v", hint.Evidence)
	}
}

// plainCpp 一个「不写注释、单字母变量」的学生风格。
func plainCpp(k int) string {
	return "int main(){\n    int n, m, s = 0;\n    cin >> n >> m;\n    for (int i = 0; i < n; i++) { int x; cin >> x; if (x % " + string(rune('0'+k)) + " == 0) s += x; }\n    cout << s + m << endl;\n    return 0;\n}\n"
}

func TestStyleDeviation(t *testing.T) {
	var history []*Doc
	for k := 1; k <= 6; k++ {
		history = append(history, mustDoc(t, "cpp", plainCpp(k)))
	}
	ev, ok := StyleDeviation(mustDoc(t, "cpp", cppAI), history)
	if !ok || len(ev) < csStyleMinDevi {
		t.Errorf("AI 风格代码应明显偏离该生历史：ok=%v %v", ok, ev)
	}
	for _, e := range ev {
		if !strings.Contains(e, "本人历史") {
			t.Errorf("证据应带本人历史区间：%s", e)
		}
	}
	ev, ok = StyleDeviation(mustDoc(t, "cpp", plainCpp(7)), history)
	if !ok || len(ev) >= csStyleMinDevi {
		t.Errorf("同一风格的代码不应偏离：ok=%v %v", ok, ev)
	}
	if _, ok := StyleDeviation(mustDoc(t, "cpp", cppAI), history[:4]); ok {
		t.Error("历史不足 5 份应标基线不足")
	}
	if _, ok := StyleHint(ev); ok {
		t.Error("无偏离不应成线索")
	}
}

func TestTimeHints(t *testing.T) {
	start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if h, ok := EarlyHint(start.Add(3*time.Minute+20*time.Second), start, StatusAccepted, 120); !ok || !strings.Contains(h.Detail, "3 分 20 秒") {
		t.Errorf("开考 3 分 20 秒即过应成线索：%+v ok=%v", h, ok)
	}
	if _, ok := EarlyHint(start.Add(6*time.Minute), start, StatusAccepted, 120); ok {
		t.Error("开考 6 分钟不算「即过」")
	}
	if _, ok := EarlyHint(start.Add(time.Minute), start, "Wrong Answer", 120); ok {
		t.Error("未通过不算")
	}
	if _, ok := EarlyHint(start.Add(time.Minute), start, StatusAccepted, 20); ok {
		t.Error("代码太短不算")
	}
	if _, ok := EarlyHint(start.Add(time.Minute), time.Time{}, StatusAccepted, 120); ok {
		t.Error("作业范围没有开考即过")
	}

	if h, ok := JumpHint(5*time.Minute, 0.05, 150, 30, 777); !ok || !strings.Contains(h.Detail, "#777") || !strings.Contains(h.Detail, "5 分钟前") {
		t.Errorf("5 分钟内换成全新代码应成线索：%+v", h)
	}
	if h, ok := JumpHint(20*time.Second, 0, 150, 30, 777); !ok || !strings.Contains(h.Detail, "不到 1 分钟前") {
		t.Errorf("不足一分钟不能写成「0 分钟前」：%+v", h)
	}
	if _, ok := JumpHint(30*time.Minute, 0.05, 150, 30, 777); ok {
		t.Error("间隔 30 分钟不算")
	}
	if _, ok := JumpHint(5*time.Minute, 0.4, 150, 30, 777); ok {
		t.Error("与上一份仍有四成相同不算")
	}

	// 连续速通：4 题首 AC 间隔 3、2、40 分钟 → 最长连续 3 题
	times := []time.Time{start, start.Add(3 * time.Minute), start.Add(5 * time.Minute), start.Add(45 * time.Minute), start.Add(47 * time.Minute)}
	lo, hi, avg, ok := StreakRun(times)
	if !ok || hi-lo != 3 || lo != 0 || avg != 2*time.Minute+30*time.Second {
		t.Errorf("应识别出前 3 题连续速通（平均间隔 2 分 30 秒）：lo=%d hi=%d avg=%v ok=%v", lo, hi, avg, ok)
	}
	times = []time.Time{start, start.Add(9 * time.Minute), start.Add(20 * time.Minute)}
	if _, _, _, ok := StreakRun(times); ok {
		t.Error("间隔都超 4 分钟不算")
	}
	if _, _, _, ok := StreakRun(times[:2]); ok {
		t.Error("不足 3 题不算")
	}
	if _, ok := GroupHint(3); !ok {
		t.Error("3 人同源组应成线索")
	}
	if _, ok := GroupHint(2); ok {
		t.Error("2 人不算同源组线索（那只是相似对）")
	}
}

func TestPickReps(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }
	stubs := []Stub{
		{SID: 5, UID: 2, PID: 100, Status: "Wrong Answer", At: at(0)},
		{SID: 3, UID: 1, PID: 100, Status: StatusAccepted, At: at(30)},
		{SID: 1, UID: 1, PID: 100, Status: "Wrong Answer", At: at(10)},
		{SID: 2, UID: 1, PID: 100, Status: "Runtime Error", At: at(20)},
		{SID: 4, UID: 1, PID: 100, Status: StatusAccepted, At: at(50)},
		{SID: 6, UID: 1, PID: 101, Status: "Time Limit Exceeded", At: at(60)},
	}
	reps := PickReps(stubs)
	want := []struct {
		sid, prev int64
	}{{3, 2}, {6, 0}, {5, 0}}
	if len(reps) != len(want) {
		t.Fatalf("应选 3 份代表提交：got %d", len(reps))
	}
	for i, w := range want {
		if reps[i].SID != w.sid || reps[i].PrevSID != w.prev {
			t.Errorf("第 %d 份：sid=%d prev=%d，want sid=%d prev=%d", i, reps[i].SID, reps[i].PrevSID, w.sid, w.prev)
		}
	}
	if reps[0].PID != 100 || reps[2].PID != 100 || reps[1].PID != 101 {
		t.Errorf("应按 (uid, pid) 排序：%+v", reps)
	}
}

func TestScan(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	at := func(min int) time.Time { return t0.Add(time.Duration(min) * time.Minute) }
	renamed := rename(cppA, renameA)
	// 五个学生：甲原始、乙抄甲（改名）、丙独立 + AI 注释、丁短码、戊语言不支持
	reps := []Rep{
		{Stub: Stub{SID: 11, UID: 4, PID: 100, Uname: "丁", Lang: "cpp", Status: StatusAccepted, At: at(60)}, Doc: mustDoc(t, "cpp", "int main(){int a,b;cin>>a>>b;cout<<a+b;}")},
		{Stub: Stub{SID: 9, UID: 3, PID: 100, Uname: "丙", Lang: "cpp", Status: StatusAccepted, At: at(40)}, Doc: mustDoc(t, "cpp", cppAI)},
		{Stub: Stub{SID: 5, UID: 2, PID: 100, Uname: "乙", Lang: "cpp", Status: StatusAccepted, At: at(20)}, PrevSID: 4, Doc: mustDoc(t, "cpp", renamed)},
		{Stub: Stub{SID: 1, UID: 1, PID: 100, Uname: "甲", Lang: "cpp", Status: StatusAccepted, At: at(3)}, Doc: mustDoc(t, "cpp", cppA)},
		{Stub: Stub{SID: 8, UID: 2, PID: 101, Uname: "乙", Lang: "cpp", Status: StatusAccepted, At: at(23)}, Doc: mustDoc(t, "cpp", cppB)},
		{Stub: Stub{SID: 10, UID: 2, PID: 102, Uname: "乙", Lang: "cpp", Status: StatusAccepted, At: at(26)}, Doc: mustDoc(t, "cpp", cppC)},
		{Stub: Stub{SID: 12, UID: 5, PID: 100, Uname: "戊", Lang: "java", Status: StatusAccepted, At: at(61)}, Doc: nil},
	}
	var hist []*Doc
	for k := 1; k <= 6; k++ {
		hist = append(hist, mustDoc(t, "cpp", plainCpp(k)))
	}
	in := ScanInput{
		Reps:       reps,
		Prev:       map[int64]PrevInfo{4: {At: at(18), Doc: mustDoc(t, "cpp", "int main(){int a,b;cin>>a>>b;cout<<a+b;}")}},
		RoundStart: t0,
		Threshold:  0.5,
	}
	res := Scan(in)
	if res.Stats.Reps != 5 || res.Stats.Short != 1 || res.Stats.Unavailable != 1 || res.Stats.Comparable != 3 ||
		res.Stats.Students != 5 || res.Stats.Problems != 3 || res.Stats.MaxSim < 0.99 {
		t.Errorf("统计不对：%+v", res.Stats)
	}
	if len(res.Pairs) != 1 || res.Pairs[0].Sim < 0.99 {
		t.Errorf("应只有甲乙一对：%+v", res.Pairs)
	}
	a, b := res.Reps[res.Pairs[0].A], res.Reps[res.Pairs[0].B]
	if (a.UID == 1 && b.UID != 2) || (a.UID == 2 && b.UID != 1) {
		t.Errorf("相似对应指向甲与乙：%+v", res.Pairs[0])
	}
	if len(res.Groups) != 1 || len(res.Groups[0].Members) != 2 || res.Groups[0].PID != 100 || res.Groups[0].MaxSim < 0.99 {
		t.Errorf("应只有一个两人相似组：%+v", res.Groups)
	}
	// 场次范围：甲「开考即过」、乙「提交突变」、丙「AI 惯用语」；丁（短码）与戊（语言不支持）无线索
	got := map[string]string{}
	for _, row := range res.Signals {
		got[res.Reps[row.Rep].Uname+"-"+strconv.FormatInt(res.Reps[row.Rep].PID, 10)] = hintCodes(row)
	}
	want := map[string]string{
		"甲-100": "early",
		"乙-100": "jump",
		"丙-100": "markers",
	}
	checkSignals(t, got, want)
	// 作业范围：没有「开考即过」，乙的三题首 AC 间隔 3 分钟 → 「连续速通」
	in.RoundStart = time.Time{}
	res = Scan(in)
	got = map[string]string{}
	for _, row := range res.Signals {
		got[res.Reps[row.Rep].Uname+"-"+strconv.FormatInt(res.Reps[row.Rep].PID, 10)] = hintCodes(row)
	}
	checkSignals(t, got, map[string]string{
		"乙-100": "jump,streak",
		"乙-101": "streak",
		"乙-102": "streak",
		"丙-100": "markers",
	})
	// 同一输入两次扫描结果一致、JSON 可下发（池内下标 A/B 不进 JSON）
	again := Scan(in)
	if j1, j2 := mustJSON(res), mustJSON(again); j1 != j2 || !strings.Contains(j1, `"sim"`) || strings.Contains(j1, `"A"`) || strings.Contains(j1, `"B"`) {
		t.Errorf("两次扫描应一致且 JSON 形状正确")
	}
	// 基线按同家族过滤：给乙塞 Python 历史不算基线
	pyHist := make([]*Doc, 6)
	for i := range pyHist {
		pyHist[i] = mustDoc(t, "python3", pyA)
	}
	in.History = map[int64][]*Doc{2: pyHist}
	for _, row := range Scan(in).Signals {
		for _, h := range row.Hints {
			if h.Code == "style" {
				t.Error("跨语言的历史不应作为风格基线")
			}
		}
	}
	// 有基线的 AI 风格代码出「风格偏离」：乙的朴素历史 vs 一份带 AI 讲解的代码
	in.History = map[int64][]*Doc{2: hist}
	in.Reps = append(cloneReps(reps), Rep{Stub: Stub{SID: 20, UID: 2, PID: 103, Uname: "乙", Lang: "cpp", Status: StatusAccepted, At: at(90)}, Doc: mustDoc(t, "cpp", cppAI)})
	res = Scan(in)
	got = map[string]string{}
	for _, row := range res.Signals {
		got[strconv.FormatInt(res.Reps[row.Rep].SID, 10)] = hintCodes(row)
	}
	if !strings.Contains(got["20"], "style") || !strings.Contains(got["20"], "markers") {
		t.Errorf("有基线时 AI 风格代码应出风格偏离与惯用语：%v", got)
	}
	// 上限：份数超限
	if !OverLimit(make([]Rep, MaxReps+1)) || OverLimit(nil) {
		t.Error("份数上限判断不对")
	}
}

func cloneReps(reps []Rep) []Rep {
	out := make([]Rep, len(reps))
	copy(out, reps)
	return out
}

func checkSignals(t *testing.T, got, want map[string]string) {
	t.Helper()
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s 的线索 = %q，want %q（全部：%v）", k, got[k], w, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("线索行数不对：%v", got)
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
