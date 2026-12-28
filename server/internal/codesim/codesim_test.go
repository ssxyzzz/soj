package codesim

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// 一份带两个函数的 C++ 前缀和（基准代码 A）。
const cppA = `#include <bits/stdc++.h>
using namespace std;
int n, m;
long long a[100005], s[100005];
// prefix sums
void build() {
    s[0] = 0;
    for (int i = 1; i <= n; i++) {
        s[i] = s[i - 1] + a[i];
    }
}
long long query(int l, int r) {
    if (l > r) swap(l, r);
    return s[r] - s[l - 1];
}
int main() {
    scanf("%d%d", &n, &m);
    for (int i = 1; i <= n; i++) {
        scanf("%lld", &a[i]);
    }
    build();
    for (int i = 1; i <= m; i++) {
        int x, y;
        scanf("%d%d", &x, &y);
        printf("%lld\n", query(x, y));
    }
    return 0;
}
`

// A 调换两个函数的顺序。
const cppASwap = `#include <bits/stdc++.h>
using namespace std;
int n, m;
long long a[100005], s[100005];
// prefix sums
long long query(int l, int r) {
    if (l > r) swap(l, r);
    return s[r] - s[l - 1];
}
void build() {
    s[0] = 0;
    for (int i = 1; i <= n; i++) {
        s[i] = s[i - 1] + a[i];
    }
}
int main() {
    scanf("%d%d", &n, &m);
    for (int i = 1; i <= n; i++) {
        scanf("%lld", &a[i]);
    }
    build();
    for (int i = 1; i <= m; i++) {
        int x, y;
        scanf("%d%d", &x, &y);
        printf("%lld\n", query(x, y));
    }
    return 0;
}
`

// 同一道题的独立写法 B：vector + cin/cout，只与 A 共用开头模板。
const cppB = `#include <bits/stdc++.h>
using namespace std;
int main() {
    int n, m;
    cin >> n >> m;
    vector<long long> pre(n + 1);
    for (int i = 1; i <= n; i++) {
        long long x;
        cin >> x;
        pre[i] = pre[i - 1] + x;
    }
    while (m--) {
        int l, r;
        cin >> l >> r;
        if (l > r) swap(l, r);
        cout << pre[r] - pre[l - 1] << "\n";
    }
    return 0;
}
`

// 同一道题的独立写法 C：全局数组 + while + 手写交换。
const cppC = `#include <bits/stdc++.h>
using namespace std;
long long pre[100005];
int main()
{
    int n; int q;
    scanf("%d", &n);
    scanf("%d", &q);
    pre[0] = 0;
    for (int i = 1; i <= n; i++) {
        long long v;
        scanf("%lld", &v);
        pre[i] = pre[i - 1] + v;
    }
    while (q--) {
        int l, r;
        scanf("%d %d", &l, &r);
        if (l > r) {
            int t = l; l = r; r = t;
        }
        long long ans = pre[r] - pre[l - 1];
        printf("%lld\n", ans);
    }
    return 0;
}
`

// cspHeader 竞赛常见的文件 IO + 关流样板（29 个连续词法单元，够一条计入的片段）。
const cspHeader = "freopen(\"a.in\", \"r\", stdin);\nfreopen(\"a.out\", \"w\", stdout);\nios::sync_with_stdio(false);\ncin.tie(0);\n"

var renameA = map[string]string{
	"a": "arr", "s": "pre", "n": "cnt", "m": "qq", "build": "makePre", "query": "ask", "l": "lo", "r": "hi", "x": "u", "y": "v", "i": "k",
}

// dump 记号流的可读形式（I 标识符 / K 关键字 / B 内置名 / N 数字 / S 字符串 / O 运算符 / L 换行 / D 缩进变化）。
func dump(lang, code string) string {
	lx := lex(FamilyOf(lang), code)
	var b strings.Builder
	for _, t := range lx.toks {
		switch t.kind {
		case tkIdent:
			b.WriteString(" I:" + t.text)
		case tkKeyword:
			b.WriteString(" K:" + t.text)
		case tkBuiltin:
			b.WriteString(" B:" + t.text)
		case tkNumber:
			b.WriteString(" N:" + t.text)
		case tkString:
			b.WriteString(" S:" + t.text)
		case tkOp:
			b.WriteString(" O:" + t.text)
		case tkNewline:
			b.WriteString(" L")
		case tkIndent:
			fmt.Fprintf(&b, " D%+d", t.num)
		}
	}
	return b.String()
}

func mustDoc(t testing.TB, lang, code string) *Doc {
	t.Helper()
	d := Parse(lang, code)
	if d == nil {
		t.Fatalf("Parse(%s) 返回 nil", lang)
	}
	return d
}

// rename 整词改名：只改代码里的标识符（字符串 / 注释里的同名声母不动）。
func rename(src string, pairs map[string]string) string {
	lx := lex(FamilyOf(langOf(src)), src)
	var b strings.Builder
	last := int32(0)
	for _, tk := range lx.toks {
		if tk.kind != tkIdent {
			continue
		}
		to, ok := pairs[tk.text]
		if !ok {
			continue
		}
		b.WriteString(src[last:tk.start])
		b.WriteString(to)
		last = tk.end
	}
	b.WriteString(src[last:])
	return b.String()
}

// langOf 测试里的 C++ 代码都以 #include 开头，其余按 Python 处理。
func langOf(src string) string {
	if strings.HasPrefix(src, "#include") {
		return "cpp"
	}
	return "python3"
}

func hasAll(t testing.TB, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("缺片段 %q\n记号流：%s", sub, s)
		}
	}
}

func hasNone(t testing.TB, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			t.Errorf("不应出现 %q\n记号流：%s", sub, s)
		}
	}
}

func TestLexC(t *testing.T) {
	src := "#include <bits/stdc++.h>\n" +
		"#define rep(i, a, b) for (int i = (a); i <= (b); i++)\n" +
		"#pragma GCC optimize(2)\n" +
		"int main() { // 行注释\n" +
		"  /* 块\n注释 */\n" +
		"  string s = \"a//b /* c */\"; char c = '\\''; auto r = R\"x( )\" )x\";\n" +
		"  long long v = 1'000'000LL, w = 1e9 + 7, h = 0x1F;\n" +
		"  cout << s << c << r << v << w << h << \"\\n\";\n" +
		"  return 0; }"
	d := dump("cpp", src)
	hasAll(t, d,
		" I:rep O:( I:i O:, I:a O:, I:b O:) K:for O:( K:int I:i O:= O:( I:a O:) O:; I:i O:<= O:( I:b O:) O:; I:i O:++ O:)",
		" K:int I:main O:( O:) O:{",
		" B:string I:s O:= S:a//b /* c */ O:;",
		" S:\\' O:;",
		" S: )\"  O:;",
		" N:1'000'000LL", " N:1e9", " N:7", " N:0x1F",
		" B:cout O:<< I:s O:<< I:c O:<< I:r O:<< I:v O:<< I:w O:<< I:h O:<< S:\\n O:;",
		" K:return N:0 O:; O:}",
	)
	hasNone(t, d, "include", "pragma", "optimize", "行注释", "块")
	lx := lex(FamilyC, src)
	if len(lx.comments) != 2 || lx.comments[0].Line != 4 || lx.comments[1].Line != 5 || !lx.comments[1].Block {
		t.Errorf("注释表不对：%+v", lx.comments)
	}
	if lx.lineCount != 10 {
		t.Errorf("行数 = %d，want 10", lx.lineCount)
	}
	seen := false
	for _, tk := range lx.toks {
		if tk.text == "s" && tk.kind == tkIdent && !seen {
			seen = true
			if tk.line != 7 {
				t.Errorf("块注释跨行后行号错位：s 在第 %d 行，want 7", tk.line)
			}
		}
	}
	// CRLF / 空白差异不影响记号流
	one, two := dump("cpp", "int main ( ) { return 0 ; }"), dump("cpp", "int main () {\r\n return 0; }\r\n")
	if one != two {
		t.Errorf("CRLF / 空白差异应不影响记号流：%s vs %s", one, two)
	}
	// 文件末尾不足 3 字节处的运算符也要认（末尾的 ; } 曾被整段吞掉）
	for _, s := range []string{"int main(){return 0;}", "int main(){return 0;}\n", "a = b }\n", "a >>= 1}", "x="} {
		if d := dump("cpp", s); !strings.HasSuffix(d, "O:;") && !strings.HasSuffix(d, "O:}") && !strings.HasSuffix(d, "O:>>=") && !strings.HasSuffix(d, "O:=") {
			t.Errorf("末尾运算符丢失：%q → %s", s, d)
		}
	}
	if d := dump("cpp", "a >>= 1}"); d != " I:a O:>>= N:1 O:}" {
		t.Errorf("3 字节运算符应优先：%s", d)
	}
}

const pySrc = "import sys\n" +
	"from math import gcd\n" +
	"def solve(n: int, a):\n" +
	"    \"\"\"Solve it.\n" +
	"    yes\"\"\"\n" +
	"    s = 0\n" +
	"    for x in a:\n" +
	"        s += x  # add\n" +
	"    total = sum(\n" +
	"        x * 2\n" +
	"        for x in a\n" +
	"    )\n" +
	"    return s\n" +
	"if __name__ == \"__main__\":\n" +
	"    data = list(map(int, sys.stdin.read().split()))\n" +
	"    print(solve(data[0], data[1:]))\n"

func TestLexPython(t *testing.T) {
	d := dump("python3", pySrc)
	// 冒号结尾的复合语句头是一个逻辑行的结束（L），下一行首个记号前结算缩进（D）
	hasAll(t, d,
		" K:def I:solve O:( I:n O:: B:int O:, I:a O:) O:: L D+1",
		" S:Solve it.\n    yes L",
		" I:s O:= N:0 L K:for I:x K:in I:a O:: L D+1 I:s O:+= I:x L D-1",
		" D-1 I:total O:= B:sum O:( I:x O:* N:2 K:for I:x K:in I:a O:) L K:return I:s L D-1",
		" K:if B:__name__ O:== S:__main__ O:: L D+1",
		" I:data O:= B:list O:( B:map O:( B:int O:, B:sys O:. B:stdin O:. B:read O:( O:) O:. B:split O:( O:) O:) O:) L",
		" B:print O:( I:solve O:( I:data O:[ N:0 O:] O:, I:data O:[ N:1 O:: O:] O:) O:) L",
	)
	hasNone(t, d, "import", "from", "gcd", "# add")
	if strings.HasPrefix(d, " L") {
		t.Errorf("被丢弃的 import 行不应留下换行记号：%s", d[:40])
	}
	between := d[strings.Index(d, "B:sum"):strings.Index(d, "K:return")]
	if strings.Count(between, " L") != 1 {
		t.Errorf("括号内续行不应产生换行记号（sum( … ) 之后只一个 L）：%s", between)
	}
	lx := lex(FamilyPython, pySrc)
	if len(lx.comments) != 2 || !lx.comments[0].Doc || lx.comments[0].Line != 4 || lx.comments[1].Text != " add" {
		t.Errorf("注释 / 文档串表不对：%+v", lx.comments)
	}
	if lx.lineCount != 16 {
		t.Errorf("行数 = %d，want 16", lx.lineCount)
	}
	// 非逻辑行首个记号的三引号串是普通字符串，不记文档串；转义引号不截断
	if lx := lex(FamilyPython, "x = '''not doc'''\ny = \"a\\\"b\"\n"); len(lx.comments) != 0 || len(lx.toks) != 8 {
		t.Errorf("赋值右侧的三引号串不应记文档串、转义引号不应截断：%+v %d", lx.comments, len(lx.toks))
	}
	if d := dump("python3", "s = f\"{x}\"\nprint(s)\n"); d != " I:s O:= S:{x} L B:print O:( I:s O:) L" {
		t.Errorf("f 前缀字符串：%s", d)
	}
}

func TestRenamedText(t *testing.T) {
	a := mustDoc(t, "cpp", cppA)
	b := mustDoc(t, "cpp", rename(cppA, renameA))
	if a.Renamed() != b.Renamed() {
		t.Errorf("改名后改名文本应一致\n---\n%s\n---\n%s", a.Renamed(), b.Renamed())
	}
	hasAll(t, a.Renamed(), "int v1, v2;", "long long v3[100005], v4[100005];", "void v5()", "scanf(", "int main()") // main 是入口不是变量，保留
	hasNone(t, a.Renamed(), " query(", "cin")
	if a.Source() != cppA {
		t.Error("Source 应为原码")
	}
	py := mustDoc(t, "python3", "def f(xs):\n    n = len(xs)\n    return n * n\n")
	if got := py.Renamed(); got != "def v1(v2):\n    v3 = len(v2)\n    return v3 * v3\n" {
		t.Errorf("Python 改名文本不对：%q", got)
	}
}

func TestFeatures(t *testing.T) {
	a := mustDoc(t, "cpp", cppA)
	if a.Feat.FuncCount != 3 {
		t.Errorf("C++ 函数定义数 = %v，want 3", a.Feat.FuncCount)
	}
	if a.Feat.IdentLen < 1 || a.Feat.CommentRatio <= 0 || a.Feat.SingleLetter <= 0 {
		t.Errorf("特征取值异常：%+v", a.Feat)
	}
	py := mustDoc(t, "python3", "def f(n):\n    '''doc'''\n    return n\n\ndef g():\n    return 1\n")
	if py.Feat.FuncCount != 2 || py.Feat.IndentCons != 1 {
		t.Errorf("Python 特征不对：%+v", py.Feat)
	}
	messy := mustDoc(t, "cpp", "int main(){\n  int a=1;\n     a++;\n    return a;\n}\n")
	if messy.Feat.IndentCons >= 1 {
		t.Errorf("缩进不一致的代码 IndentCons 应 < 1：%v", messy.Feat.IndentCons)
	}
}

func TestKgramRolling(t *testing.T) {
	codes := make([]uint64, 200)
	for i := range codes {
		codes[i] = mix64(uint64(i) * 0x9E3779B97F4A7C15)
	}
	got := kgramHashes(codes)
	const base = uint64(0x100000001b3)
	for pos := 0; pos+csK <= len(codes); pos += 37 {
		var h uint64
		for i := 0; i < csK; i++ {
			h = h*base + mix64(codes[pos+i])
		}
		if got[pos] != mix64(h) {
			t.Fatalf("位置 %d 滚动哈希与朴素重算不一致", pos)
		}
	}
}

// naiveWinnow 朴素定义：每个窗口取最右最小值，集合去重。
func naiveWinnow(h []uint64) map[int32]bool {
	m := len(h)
	out := map[int32]bool{}
	if m == 0 {
		return out
	}
	if m <= csW {
		best := 0
		for i := 1; i < m; i++ {
			if h[i] <= h[best] {
				best = i
			}
		}
		out[int32(best)] = true
		return out
	}
	for s := 0; s+csW <= m; s++ {
		best := s
		for p := s + 1; p < s+csW; p++ {
			if h[p] <= h[best] {
				best = p
			}
		}
		out[int32(best)] = true
	}
	return out
}

func TestWinnowGuarantee(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for trial := 0; trial < 300; trial++ {
		n := csK + rnd.Intn(500)
		codes := make([]uint64, n)
		for i := range codes {
			codes[i] = uint64(rnd.Intn(50)) // 小字母表制造大量并列最小值
		}
		h := kgramHashes(codes)
		fp := winnow(h)
		sel := map[int32]bool{}
		prev := int32(-1)
		for _, f := range fp {
			if f.Pos <= prev || f.Hash != h[f.Pos] {
				t.Fatalf("指纹应位置升序无重复且哈希对位：trial %d %+v", trial, f)
			}
			prev = f.Pos
			sel[f.Pos] = true
		}
		if want := naiveWinnow(h); fmt.Sprint(sel) != fmt.Sprint(want) {
			t.Fatalf("trial %d（n=%d）：与朴素定义不一致\ngot  %v\nwant %v", trial, n, sel, want)
		}
		for s := 0; s+csW <= len(h); s++ {
			found := false
			for p := s; p < s+csW; p++ {
				if sel[int32(p)] {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("trial %d：窗口 [%d,%d) 没有被选中的指纹", trial, s, s+csW)
			}
		}
	}
	// 恰好一个窗口的流：并列取最右
	one := make([]uint64, csK+csW-1)
	for i := range one {
		one[i] = 7
	}
	if got := fingerprints(one); len(got) != 1 || got[0].Pos != csW-1 {
		t.Errorf("单窗口流应只出一个指纹且取最右：%v", got)
	}
}

func TestInvarianceTable(t *testing.T) {
	a := mustDoc(t, "cpp", cppA)

	// 逐字相同
	m, ok := Compare(a, mustDoc(t, "cpp", cppA))
	if !ok || m.Sim < 0.999 || m.Verbatim < 0.999 || m.Chains != 1 || m.Longest != a.N {
		t.Errorf("逐字相同：ok=%v %+v N=%d", ok, m, a.N)
	}

	// 只改注释与空白（逐行加倍空格 + 乱加空行与注释）
	lines := strings.Split(strings.TrimSuffix(cppA, "\n"), "\n")
	var sb strings.Builder
	sb.WriteString(lines[0] + "\n" + lines[1] + "\n/* 说明 */\n")
	for _, ln := range lines[2:] {
		sb.WriteString("  " + strings.ReplaceAll(ln, " ", "  ") + " // 尾注\n\n")
	}
	m, ok = Compare(a, mustDoc(t, "cpp", sb.String()))
	if !ok || m.Sim < 0.999 {
		t.Errorf("改注释 / 空白：ok=%v %+v", ok, m)
	}

	// 改全部变量名
	m, _ = Compare(a, mustDoc(t, "cpp", rename(cppA, renameA)))
	if m.Sim < 0.999 || m.Verbatim > 0.2 {
		t.Errorf("改变量名：结构相似度应 ≈100%%、原文一致度应很低：%+v", m)
	}

	// 调换两个函数的顺序：三段各自对上（片段接缝处各损失几个单元，≈90%）
	m, _ = Compare(a, mustDoc(t, "cpp", cppASwap))
	t.Logf("调换函数顺序：Sim=%.3f Chains=%d", m.Sim, m.Chains)
	if m.Sim < 0.85 || m.Chains < 3 {
		t.Errorf("调换函数顺序：应仍高度相似、碎成多段：%+v", m)
	}

	// 独立写法（只共用开头模板）
	m, ok = Compare(a, mustDoc(t, "cpp", cppB))
	if !ok {
		t.Fatal("独立写法应可比对")
	}
	t.Logf("独立写法 A/B：Sim=%.3f Verbatim=%.3f Longest=%d", m.Sim, m.Verbatim, m.Longest)
	if m.Sim >= 0.5 {
		t.Errorf("独立写法不应过阈值：%+v", m)
	}
	for _, pr := range [][2]string{{cppA, cppB}, {cppA, cppC}, {cppB, cppC}} {
		if mm, _ := Compare(mustDoc(t, "cpp", pr[0]), mustDoc(t, "cpp", pr[1])); mm.Sim >= 0.3 {
			t.Errorf("独立写法之间不应有 30%% 以上的相同片段：%+v", mm)
		}
	}

	// 只多共用文件 IO 模板：公共前缀 = 模板 + using namespace std ; + int + 一个标识符（n 与 main 归一后相同）
	prefix := mustDoc(t, "cpp", cspHeader+"using namespace std;\nint x").N
	m, _ = Compare(mustDoc(t, "cpp", cspHeader+cppA), mustDoc(t, "cpp", cspHeader+cppB))
	t.Logf("共用文件 IO 模板：Sim=%.3f Longest=%d（公共前缀 %d 单元）", m.Sim, m.Longest, prefix)
	if m.Sim >= 0.5 || m.Longest != prefix {
		t.Errorf("共用模板：只应计入模板那一段（%d 单元）、且不应过阈值：%+v", prefix, m)
	}

	// 相同片段长度的门槛：公共前缀 22 + int + i + = = 25 单元（≥25）恰好计为一段 25；
	// 少一个 = 是 23 单元（<25），与其后的 19 单元尾段都不计
	head := "int main() { int n, m; cin >> n >> m; int a[100]; int i"
	tail := " sort(a, a + n); cout << a[0]; return 0; }\n"
	if mm, ok := Compare(mustDoc(t, "cpp", head+" = 0;"+tail), mustDoc(t, "cpp", head+" = n;"+tail)); !ok || mm.Longest != 25 || mm.Chains != 1 {
		t.Errorf("25 单元的相同片段应恰好计为一段 25：%+v", mm)
	}
	if mm, ok := Compare(mustDoc(t, "cpp", head+" = 0;"+tail), mustDoc(t, "cpp", head+";"+tail)); !ok || mm.Longest >= 25 || mm.Sim > 0 {
		t.Errorf("23 / 19 单元的相同片段都不应计入：%+v", mm)
	}

	// 短码 / 跨家族不比对
	if _, ok := Compare(a, mustDoc(t, "cpp", "int main(){int a,b;cin>>a>>b;cout<<a+b;}")); ok {
		t.Error("不足 40 个词法单元的短码不应比对")
	}
	if _, ok := Compare(a, mustDoc(t, "python3", strings.Repeat("x = x + 1\n", 20))); ok {
		t.Error("跨家族不应比对")
	}
}

const pyA = "n = int(input())\na = list(map(int, input().split()))\ns = [0] * (n + 1)\nfor i in range(1, n + 1):\n    s[i] = s[i - 1] + a[i - 1]\nm = int(input())\nfor _ in range(m):\n    l, r = map(int, input().split())\n    if l > r:\n        l, r = r, l\n    print(s[r] - s[l - 1])\n"

func TestComparePython(t *testing.T) {
	a := mustDoc(t, "python3", pyA)
	b := mustDoc(t, "python3", rename(pyA, map[string]string{"s": "pre", "a": "vals", "l": "lo", "r": "hi"}))
	if m, ok := Compare(a, b); !ok || m.Sim < 0.999 {
		t.Errorf("Python 改名：ok=%v %+v", ok, m)
	}
	// 缩进变化是结构差异：if 体里的交换挪到外面
	c := mustDoc(t, "python3", strings.Replace(pyA, "    if l > r:\n        l, r = r, l\n", "    l, r = r, l\n    if l > r:\n        pass\n", 1))
	m, _ := Compare(a, c)
	t.Logf("Python 缩进结构变化：Sim=%.3f Longest=%d Chains=%d", m.Sim, m.Longest, m.Chains)
	if m.Sim < 0.3 || m.Sim > 0.95 {
		t.Errorf("缩进结构不同的两份应部分相似（前半相同、后半不同）：%+v", m)
	}
}

func TestScanPool(t *testing.T) {
	docs := []*Doc{mustDoc(t, "cpp", cppA), mustDoc(t, "cpp", rename(cppA, renameA)), mustDoc(t, "cpp", cppB), mustDoc(t, "cpp", cppC)}
	res := ScanPool(docs, 0.5)
	if len(res.Matches) != 1 || res.Matches[0].A != 0 || res.Matches[0].B != 1 || res.Truncated {
		t.Errorf("应只有一对（A 与其改名版）：%+v truncated=%v", res.Matches, res.Truncated)
	}
	if len(res.Groups) != 1 || len(res.Groups[0]) != 2 || res.Groups[0][0] != 0 || res.Groups[0][1] != 1 {
		t.Errorf("应只有一个相似组 {0,1}：%v", res.Groups)
	}
	if again := ScanPool(docs, 0.5); fmt.Sprint(again) != fmt.Sprint(res) {
		t.Error("同一池两次扫描结果应一致")
	}
	if got := ScanPool(docs[:1], 0.5); len(got.Matches) != 0 || len(got.Groups) != 0 {
		t.Error("单份池不应出结果")
	}
	// 阈值降到 0.3 也只有那一对（独立写法之间的相同片段不到 30%）
	if got := ScanPool(docs, 0.3); len(got.Matches) != 1 {
		t.Errorf("阈值 0.3 下仍应只有一对：got %d", len(got.Matches))
	}
}

// distinctBody 第 i 份的结构与其余各份都不同的函数体：每条语句的运算符与形态由 (i, k) 的哈希
// 决定，任意两份之间凑不出连续 25 个单元的相同片段（注意别让同一语句反复出现——重复行本身
// 就是真实的相同片段，两份都有的话确实该报相似）。
func distinctBody(i int) string {
	ops := []string{"+", "-", "*", "^", "|", "&", "%"}
	var b strings.Builder
	b.WriteString("    int x = 0, y = 0;\n")
	for k := 0; k < 30; k++ {
		h := mix64(uint64(i)*0x9E3779B1 + uint64(k)*0x85EBCA6B)
		o1, o2, o3 := ops[h%7], ops[(h/7)%7], ops[(h/49)%7]
		switch (h / 343) % 3 {
		case 0:
			fmt.Fprintf(&b, "    x = x %s y %s 1;\n", o1, o2)
		case 1:
			fmt.Fprintf(&b, "    if (x %s y) { y = y %s x; }\n", o1, o2)
		case 2:
			fmt.Fprintf(&b, "    while (y %s x) { y = y %s 2; x = x %s 1; }\n", o1, o2, o3)
		}
	}
	b.WriteString("    return x;\n}\n")
	return b.String()
}

func TestScanPoolBoilerplateNotMatched(t *testing.T) {
	// 60 份结构互不相同的代码，共用「using namespace std ; int main ( ) {」+ 31 单元文件 IO 模板：
	// 这些指纹出现 60 次（> csMaxPairDocs），走整组抽样路径——抽样里没有一对过阈值 → 按样板丢弃
	docs := make([]*Doc, 60)
	for i := range docs {
		docs[i] = mustDoc(t, "cpp", "#include <bits/stdc++.h>\nusing namespace std;\nint main() {\n"+cspHeader+distinctBody(i))
	}
	res := ScanPool(docs, 0.5)
	if len(res.Matches) != 0 || len(res.Groups) != 0 || res.Truncated {
		t.Errorf("只共用模板不应出相似对：%d 对 %d 组 truncated=%v", len(res.Matches), len(res.Groups), res.Truncated)
	}
	// 前提自检：任意两份之间的相同片段不到 30%（否则这份测试数据本身就互抄）
	for j := 1; j < 6; j++ {
		if m, _ := Compare(docs[0], docs[j]); m.Sim >= 0.3 {
			t.Errorf("测试数据 0 / %d 过于相似：%+v", j, m)
		}
	}
}

func TestScanPoolMassCopy(t *testing.T) {
	// 全班 60 份互抄（只差注释）：所有指纹都出现 60 次，直接配对路径一对候选都出不来，
	// 必须靠整组抽样兜住
	docs := make([]*Doc, 60)
	for i := range docs {
		docs[i] = mustDoc(t, "cpp", fmt.Sprintf("// 学号 %d\n%s", i, cppA))
	}
	res := ScanPool(docs, 0.5)
	if len(res.Groups) != 1 || len(res.Groups[0]) != 60 {
		t.Fatalf("60 份互抄应聚成一组：组 %v", res.Groups)
	}
	if len(res.Matches) != 60*59/2 || res.Truncated {
		t.Errorf("≤ csMaxGroupAll 应全量两两比对：got %d 对 truncated=%v", len(res.Matches), res.Truncated)
	}

	// 超过 csMaxGroupAll：样本（24 份）内全量两两比，其余只与枢轴比；成员照常列出，标记截断
	big := make([]*Doc, 200)
	for i := range big {
		big[i] = mustDoc(t, "cpp", fmt.Sprintf("// 学号 %d\n%s", i, cppA))
	}
	res = ScanPool(big, 0.5)
	if len(res.Groups) != 1 || len(res.Groups[0]) != 200 {
		t.Fatalf("200 份互抄应聚成一组：组数 %d", len(res.Groups))
	}
	if want := csSampleDocs*(csSampleDocs-1)/2 + 200 - csSampleDocs; len(res.Matches) != want || !res.Truncated {
		t.Errorf("大组：样本内全量 + 其余只与枢轴比 = %d 对并标截断：got %d truncated=%v", want, len(res.Matches), res.Truncated)
	}
	pivot, full := 0, 0
	for _, m := range res.Matches {
		if m.PivotOnly {
			pivot++
		} else {
			full++
		}
	}
	if pivot != 200-csSampleDocs || full != csSampleDocs*(csSampleDocs-1)/2 {
		t.Errorf("枢轴对 %d / 全量对 %d", pivot, full)
	}
}

func TestParseEdges(t *testing.T) {
	if Parse("java", "x") != nil || Parse("cpp", "") != nil {
		t.Error("不支持的语言 / 空代码应返回 nil")
	}
	if d := Parse("cpp", strings.Repeat("a", csMaxCode+100)); d == nil || len(d.Source()) != csMaxCode {
		t.Error("超长代码应截断到上限")
	}
	if d := Parse("python3", "x = 1"); d == nil || len(d.fp) != 0 {
		t.Error("极短代码应可解析且无指纹")
	}
}
