package codesim

// AI 代写线索：只列可疑迹象与依据，不出概率分、不做判定。
//
// 六条线索各自的判据都是经验初值（验收期按本机真实提交校准）：
//   - markers  AI 惯用语：注释里成套的讲解（思路 / 复杂度 / 步骤…），或 Python 里新手几乎不写的构造；
//   - style    风格偏离本人：8 项风格特征里 ≥3 项越出本人历史范围（需 ≥5 份同语言历史提交）；
//   - jump     提交突变：与同题上一份提交间隔很短、却是几乎无关的全新代码；
//   - early    开考即过（场次）：开考几分钟内该题首次提交就 AC 且代码不短；
//   - streak   连续速通（作业）：连续多道不同题的首 AC 间隔都很短；
//   - group    同源组：该提交在 ≥3 人的相似组里（来自比对结果，不是 AI 专属）。

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Hint 一条线索。
type Hint struct {
	Code     string   `json:"code"`               // markers | style | jump | early | streak | group
	Title    string   `json:"title"`              // 标签文字
	Detail   string   `json:"detail"`             // 一句话依据
	Evidence []string `json:"evidence,omitempty"` // 证据行
}

// 判据阈值（常量口径）。
const (
	csStyleMinHistory = 5   // 风格基线需要的同语言历史份数
	csStyleMinDevi    = 3   // 越出历史范围的特征数
	csTemplateShare   = 0.3 // 同一说法在这个比例以上的提交里出现 → 按课堂模板剔除
	csTemplateMinDocs = 3   // 且至少这么多份都有才算模板（小范围里一个人的说法不算课堂模板）
	csJumpMaxGap      = 20 * time.Minute
	csJumpMaxCover    = 0.15
	csEarlyMaxGap     = 5 * time.Minute
	csStreakMaxGap    = 4 * time.Minute
	csStreakMinRun    = 3
	csMinSignalTokens = 60 // 时间类线索要求的代码下限（词法单元）
)

// markerPhrases 注释里的 AI 惯用语：类别 → 说法（英文不区分大小写，中文按子串）。
var markerPhrases = []struct {
	cat     string
	label   string
	phrases []string
}{
	{"approach", "思路", []string{"思路", "解法", "核心思想", "核心思路", "算法思路", "做法", "approach", "idea:", "algorithm", "strategy", "solution:"}},
	{"complexity", "复杂度", []string{"复杂度", "complexity", "o(n", "o(1)", "o(log", "o(m", "o(k", "o(2", "o(s", "o(max", "o(min"}},
	{"steps", "步骤", []string{"步骤", "step 1", "step 2", "step 3", "第一步", "第二步", "第三步", "首先", "然后", "最后"}},
	{"explain", "讲解", []string{"注意", "边界", "特判", "解释", "说明", "为什么", "因为", "即可", "note:", "notes:", "example", "input:", "output:", "returns", "return:", "参数", "返回值", "args", "param", "细节"}},
	{"summary", "总结", []string{"总结", "优化", "综上", "summary", "in summary", "overall"}},
}

var numberedLine = regexp.MustCompile(`^\s*(\d+[.、)]|[①②③④⑤⑥⑦⑧⑨⑩])`)

// MarkerHits 一份代码里的 AI 惯用语与新手几乎不写的构造：key → 证据行（行号 + 原文）。
type MarkerHits map[string][]string

func evidenceLine(line int32, text string) string {
	return fmt.Sprintf("L%d: %s", line, strings.TrimSpace(text))
}

// Markers 找出一份代码里的惯用语与构造。
func Markers(d *Doc) MarkerHits {
	hits := MarkerHits{}
	if d == nil {
		return hits
	}
	commentText := func(c Comment) string {
		if c.Doc {
			return c.Text
		}
		return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(c.Text), "//"), "/*")
	}
	for _, c := range d.lx.comments {
		text := commentText(c)
		if len([]rune(strings.TrimSpace(text))) < 2 {
			continue
		}
		var numbered []string
		for i, raw := range strings.Split(text, "\n") {
			ln := c.Line + int32(i)
			low := strings.ToLower(raw)
			for _, g := range markerPhrases {
				for _, p := range g.phrases {
					if strings.Contains(low, p) {
						key := "ph:" + p
						hits[key] = appendUnique(hits[key], evidenceLine(ln, raw))
					}
				}
			}
			if numberedLine.MatchString(raw) {
				numbered = append(numbered, evidenceLine(ln, raw))
			}
		}
		if len(numbered) >= 2 { // 单独一行编号不算成套步骤
			hits["ph:编号步骤"] = appendUnique(hits["ph:编号步骤"], numbered...)
		}
	}
	if d.Family == FamilyPython {
		toks := d.lx.toks
		for i, t := range toks {
			if t.kind == tkKeyword && t.text == "def" && pythonSignatureAnnotated(toks[i+1:]) {
				hits["py:typehint"] = []string{fmt.Sprintf("L%d: def 带类型注解", t.line)}
				break
			}
		}
		for _, c := range d.lx.comments {
			if c.Doc && len([]rune(c.Text)) >= 8 {
				hits["py:docstring"] = []string{evidenceLine(c.Line, `"""`+c.Text)}
				break
			}
		}
		for _, m := range d.lx.imports {
			if m == "typing" {
				hits["py:typing"] = []string{"import: from typing import …"}
				break
			}
		}
		for _, t := range d.lx.toks {
			if t.kind == tkBuiltin && t.text == "__name__" {
				hits["py:main"] = []string{fmt.Sprintf("L%d: if __name__ == \"__main__\"", t.line)}
				break
			}
		}
		if d.lx.decorators > 0 {
			hits["py:decorator"] = []string{fmt.Sprintf("装饰器 %d 处", d.lx.decorators)}
		}
	}
	return hits
}

// pythonSignatureAnnotated 从 def 之后检查签名。形参列表闭合时只看紧随的 ->，
// 避免把函数体中的切片、字典或后续函数的注解记在当前 def 上。
func pythonSignatureAnnotated(sig []rawTok) bool {
	depth, lambdas := 0, 0
	for i, t := range sig {
		switch t.kind {
		case tkNewline:
			return false
		case tkKeyword:
			if t.text == "def" { // 残缺签名也不能跨到下一个函数
				return false
			}
			if depth == 1 && t.text == "lambda" {
				lambdas++ // 默认值 lambda 的冒号与形参注解同层
			}
		case tkOp:
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
				if depth == 0 && t.text == ")" {
					return i+1 < len(sig) && sig[i+1].kind == tkOp && sig[i+1].text == "->"
				}
			case ":":
				if depth == 1 {
					if lambdas == 0 {
						return true
					}
					lambdas--
				}
			}
		}
	}
	return false
}

func appendUnique(list []string, more ...string) []string {
	for _, s := range more {
		dup := false
		for _, x := range list {
			if x == s {
				dup = true
				break
			}
		}
		if !dup {
			list = append(list, s)
		}
	}
	return list
}

// markerCategory 惯用语的展示类别。
func markerCategory(key string) string {
	switch {
	case strings.HasPrefix(key, "py:"):
		switch key {
		case "py:typehint":
			return "类型注解"
		case "py:docstring":
			return "文档串"
		case "py:main":
			return "__main__ 守卫"
		case "py:typing":
			return "typing 导入"
		case "py:decorator":
			return "装饰器"
		}
		return key
	case key == "ph:编号步骤":
		return "编号步骤"
	}
	for _, g := range markerPhrases {
		for _, p := range g.phrases {
			if key == "ph:"+p {
				return g.label
			}
		}
	}
	return key
}

// DropClassTemplates 课堂模板剔除：同一说法在 ≥ csTemplateShare 的提交里出现（且至少 csTemplateMinDocs 份），
// 视为老师给的模板写法，从各份的命中里去掉。返回过滤后的命中与被剔除的说法类别（说明卡用）。
// 份数下限防止小范围（三五个人的作业）里一个学生的说法被当成全班模板丢掉。
func DropClassTemplates(all []MarkerHits) ([]MarkerHits, []string) {
	n := len(all)
	if n == 0 {
		return all, nil
	}
	docsWith := map[string]int{}
	for _, h := range all {
		for key := range h {
			docsWith[key]++
		}
	}
	dropped := map[string]bool{}
	for key, c := range docsWith {
		if c >= csTemplateMinDocs && float64(c)/float64(n) >= csTemplateShare {
			dropped[key] = true
		}
	}
	out := make([]MarkerHits, n)
	cats := map[string]bool{}
	for i, h := range all {
		out[i] = MarkerHits{}
		for key, lines := range h {
			if dropped[key] {
				cats[markerCategory(key)] = true
				continue
			}
			out[i][key] = lines
		}
	}
	var labels []string
	for c := range cats {
		labels = append(labels, c)
	}
	sort.Strings(labels)
	return out, labels
}

// MarkerHit 惯用语线索：成套讲解（≥2 类）、或有 Python 特有构造、或命中 ≥3 行。
// 证据行按行去重（同一行命中两个说法只记一次）。
func MarkerHit(hits MarkerHits) (Hint, bool) {
	cats := map[string]bool{}
	seen := map[string]bool{}
	var evidence []string
	py := 0
	for key, lines := range hits {
		if strings.HasPrefix(key, "py:") {
			py++
		}
		cats[markerCategory(key)] = true
		for _, l := range lines {
			if !seen[l] {
				seen[l] = true
				evidence = append(evidence, l)
			}
		}
	}
	if len(cats) < 2 && py == 0 && len(evidence) < 3 {
		return Hint{}, false
	}
	var labels []string
	for c := range cats {
		labels = append(labels, c)
	}
	sort.Strings(labels)
	detail := fmt.Sprintf("注释与写法带 AI 讲解痕迹：%s", strings.Join(labels, "、"))
	sort.Strings(evidence)
	if len(evidence) > 8 {
		evidence = append(evidence[:8:8], fmt.Sprintf("…另有 %d 处", len(evidence)-8))
	}
	return Hint{Code: "markers", Title: "AI 惯用语", Detail: detail, Evidence: evidence}, true
}

// StyleDeviation 风格偏离本人：8 项特征里越出本人历史范围的那些（证据文案）。
// history 为该生同语言、时间更早的提交；不足 csStyleMinHistory 份时 ok=false（「基线不足」不给结论）。
func StyleDeviation(d *Doc, history []*Doc) (evidence []string, ok bool) {
	if d == nil || len(history) < csStyleMinHistory {
		return nil, false
	}
	cur := d.Feat.values()
	var lo, hi [8]float32
	for i := range lo {
		lo[i], hi[i] = history[0].Feat.values()[i], history[0].Feat.values()[i]
	}
	for _, h := range history[1:] {
		v := h.Feat.values()
		for i := range v {
			if v[i] < lo[i] {
				lo[i] = v[i]
			}
			if v[i] > hi[i] {
				hi[i] = v[i]
			}
		}
	}
	for i, v := range cur {
		span := hi[i] - lo[i]
		tol := 0.15 * span
		if tol < 0.01 {
			tol = 0.01
		}
		if v < lo[i]-tol || v > hi[i]+tol {
			evidence = append(evidence, fmt.Sprintf("%s %.2f（本人历史 %.2f–%.2f）", FeatureNames[i], v, lo[i], hi[i]))
		}
	}
	return evidence, true
}

// StyleHint 风格偏离线索（越出范围的特征 ≥ csStyleMinDevi 才成立）。
func StyleHint(evidence []string) (Hint, bool) {
	if len(evidence) < csStyleMinDevi {
		return Hint{}, false
	}
	return Hint{
		Code:     "style",
		Title:    "风格偏离本人",
		Detail:   fmt.Sprintf("%d 项风格特征越出本人历史范围（需对照本人以往提交判断）", len(evidence)),
		Evidence: evidence,
	}, true
}

// JumpHint 提交突变线索：与同题上一份提交间隔 ≤ csJumpMaxGap、相同片段覆盖 < csJumpMaxCover、新代码 ≥ csMinSignalTokens。
func JumpHint(gap time.Duration, cover float32, n int32, lines int32, prevSID int64) (Hint, bool) {
	if gap > csJumpMaxGap || cover >= csJumpMaxCover || n < csMinSignalTokens || gap < 0 {
		return Hint{}, false
	}
	when := fmt.Sprintf("%d 分钟前", int(gap.Minutes()))
	if gap < time.Minute {
		when = "不到 1 分钟前"
	}
	return Hint{
		Code:  "jump",
		Title: "提交突变",
		Detail: fmt.Sprintf("与 %s同题的上一份提交（#%d）几乎无关联：相同片段仅 %d%%，却是 %d 行的新代码",
			when, prevSID, int(cover*100), lines),
	}, true
}

// EarlyHint 开考即过线索（场次范围）：开考 ≤ csEarlyMaxGap 内该题首次提交即 AC 且代码 ≥ csMinSignalTokens。
func EarlyHint(at, roundStart time.Time, status string, n int32) (Hint, bool) {
	gap := at.Sub(roundStart)
	if roundStart.IsZero() || gap > csEarlyMaxGap || gap < 0 || status != StatusAccepted || n < csMinSignalTokens {
		return Hint{}, false
	}
	return Hint{
		Code:   "early",
		Title:  "开考即过",
		Detail: fmt.Sprintf("开考 %d 分 %d 秒该题首次提交即通过", int(gap.Minutes()), int(gap.Seconds())%60),
	}, true
}

// StreakRun 连续速通：times 为该生各题首 AC 时间（升序），找出相邻间隔都 ≤ csStreakMaxGap 的最长一段。
// 返回该段区间 [lo, hi) 与平均间隔；不足 csStreakMinRun 题时 ok=false。
func StreakRun(times []time.Time) (lo, hi int, avg time.Duration, ok bool) {
	bestLo, bestHi, bestAvg := 0, 0, time.Duration(0)
	curLo, curSpan := 0, time.Duration(0)
	for i := 1; i < len(times); i++ {
		gap := times[i].Sub(times[i-1])
		if gap >= 0 && gap <= csStreakMaxGap {
			curSpan += gap
			if i+1-curLo > bestHi-bestLo {
				bestLo, bestHi, bestAvg = curLo, i+1, curSpan/time.Duration(i-curLo)
			}
			continue
		}
		curLo, curSpan = i, 0
	}
	if bestHi-bestLo < csStreakMinRun {
		return 0, 0, 0, false
	}
	return bestLo, bestHi, bestAvg, true
}

// StreakHint 连续速通线索。
func StreakHint(run int, avg time.Duration) (Hint, bool) {
	if run < csStreakMinRun {
		return Hint{}, false
	}
	return Hint{
		Code:   "streak",
		Title:  "连续速通",
		Detail: fmt.Sprintf("连续 %d 道不同题的首个通过，相邻间隔平均 %d 分钟", run, int(avg.Minutes())),
	}, true
}

// GroupHint 同源组线索。
func GroupHint(size int) (Hint, bool) {
	if size < 3 {
		return Hint{}, false
	}
	return Hint{
		Code:   "group",
		Title:  "同源组",
		Detail: fmt.Sprintf("与另外 %d 人的本题代码高度相似（见「相似组」页签）", size-1),
	}, true
}
