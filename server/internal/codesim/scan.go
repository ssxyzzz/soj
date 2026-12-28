package codesim

// 整次扫描的编排（纯计算）：代表提交选取 → 按「题 × 语言家族」分池比对 → 聚合 AI 线索。
// 取数（范围查询、批量取码、历史基线）在 repo 层，这里只吃已取好的摘要与代码。

import (
	"sort"
	"time"
)

// 扫描上限（常量口径；超出部分截断并标记，调用方据此提示缩小范围）。
const (
	MaxReps       = 10000   // 参与比对的最大份数
	MaxTokens     = 4000000 // 参与比对的代码合计词法单元上限（约 16MB 源码）
	csMaxPairsOut = 5000    // 相似对保留上限（按相似度降序）
	csMaxSignals  = 2000    // 线索行保留上限（按线索数降序）
)

// Rep 一份参与扫描的代表提交（取数层填好摘要与解析结果）。
type Rep struct {
	Stub
	Doc     *Doc  // 解析结果；语言不支持时为 nil
	PrevSID int64 // 同题上一份提交（提交突变线索用；0 = 无）
}

// PrevInfo 同题上一份提交的时间与解析结果。
type PrevInfo struct {
	At  time.Time
	Doc *Doc
}

// ScanInput 一次扫描的输入。
type ScanInput struct {
	Reps       []Rep              // 代表提交（任意顺序）
	Prev       map[int64]PrevInfo // 提交号 → 同题上一份提交（可空）
	History    map[int64][]*Doc   // uid → 该生以往提交（风格基线；只取同家族的，可空）
	RoundStart time.Time          // 场次开考时间；零值 = 作业范围
	Threshold  float32            // 相似度阈值（0–1）
}

// ScanRep 结果里的一份代表提交（下标被相似对 / 相似组 / 线索行引用）。
type ScanRep struct {
	SID     int64     `json:"sid"`
	UID     int64     `json:"uid"`
	Uname   string    `json:"uname"`
	PID     int64     `json:"pid"`
	Lang    string    `json:"lang"`
	Status  string    `json:"status"`
	At      time.Time `json:"at"`
	PrevSID int64     `json:"prev_sid,omitempty"`
	Lines   int32     `json:"lines"` // 源码行数
	Tokens  int32     `json:"tokens"`
	Short   bool      `json:"short,omitempty"` // 过短未比对
}

// PairOut 一对相似提交。
type PairOut struct {
	A int32 `json:"a"` // Result.Reps 下标
	B int32 `json:"b"`
	Match
}

// Group 一个相似组（同题、同语言家族）。
type Group struct {
	PID     int64   `json:"pid"`
	Members []int32 `json:"members"` // Result.Reps 下标，升序
	MaxSim  float32 `json:"max_sim"`
}

// SignalRow 一生一题的线索行。
type SignalRow struct {
	Rep   int32  `json:"rep"` // Result.Reps 下标
	Hints []Hint `json:"hints"`
}

// Stats 扫描统计。
type Stats struct {
	Submissions int      `json:"submissions"` // 取代表提交前的候选数，由扫描任务填入
	Reps        int      `json:"reps"`        // 达到长度要求的代表提交，含没有比对对象的单份
	Short       int      `json:"short"`       // 过短
	Unavailable int      `json:"unavailable"` // 未取到代码或无法解析
	Comparable  int      `json:"comparable"`  // 同题、同语言家族至少两份，独立于展示阈值
	MaxSim      float32  `json:"max_sim"`     // 扫描保留的最高相似度，供空结果提示调整阈值
	Students    int      `json:"students"`    // 涉及的学生数
	Problems    int      `json:"problems"`    // 涉及的题目数
	Pairs       int      `json:"pairs"`
	Groups      int      `json:"groups"`
	Signals     int      `json:"signals"`
	Truncated   bool     `json:"truncated"`
	Dropped     []string `json:"dropped,omitempty"` // 被按课堂模板剔除的惯用语类别
}

// Result 一次扫描的结果（可直接 JSON 下发；代码不在这里——对照弹窗按提交号回库取）。
type Result struct {
	Reps    []ScanRep   `json:"reps"`
	Pairs   []PairOut   `json:"pairs"`
	Groups  []Group     `json:"groups"`
	Signals []SignalRow `json:"signals"`
	Stats   Stats       `json:"stats"`
}

// Hint 的 JSON 形状见 signal.go（线索行里嵌套）。

// PickReps 每生每题选一份代表提交：最早一次 AC，否则最后一次。入参是范围内的全部提交摘要
// （取数层已剔除取消成绩与非终态）；出参按 (uid, pid, 提交时间) 稳定排序，PrevSID 指向同题上一份。
func PickReps(stubs []Stub) []Rep {
	sort.SliceStable(stubs, func(a, b int) bool {
		x, y := stubs[a], stubs[b]
		if x.UID != y.UID {
			return x.UID < y.UID
		}
		if x.PID != y.PID {
			return x.PID < y.PID
		}
		if !x.At.Equal(y.At) {
			return x.At.Before(y.At)
		}
		return x.SID < y.SID
	})
	var out []Rep
	for i := 0; i < len(stubs); {
		j := i
		for j < len(stubs) && stubs[j].UID == stubs[i].UID && stubs[j].PID == stubs[i].PID {
			j++
		}
		pick := j - 1 // 没有 AC 就是最后一次
		for k := i; k < j; k++ {
			if stubs[k].Status == StatusAccepted {
				pick = k
				break // 最早一次 AC
			}
		}
		r := Rep{Stub: stubs[pick]}
		if pick > i {
			r.PrevSID = stubs[pick-1].SID
		}
		out = append(out, r)
		i = j
	}
	return out
}

// OverLimit 参与比对的份数 / 代码量是否超限；超限时返回 true（调用方提示缩小范围）。
func OverLimit(reps []Rep) bool {
	if len(reps) > MaxReps {
		return true
	}
	total := int64(0)
	for _, r := range reps {
		if r.Doc != nil {
			total += int64(r.Doc.N)
		}
	}
	return total > MaxTokens
}

// Scan 跑一次扫描。
func Scan(in ScanInput) Result {
	var res Result
	reps := in.Reps
	res.Reps = make([]ScanRep, len(reps))
	for i, r := range reps {
		sr := ScanRep{SID: r.SID, UID: r.UID, Uname: r.Uname, PID: r.PID, Lang: r.Lang, Status: r.Status, At: r.At, PrevSID: r.PrevSID}
		if r.Doc != nil {
			sr.Lines, sr.Tokens = r.Doc.Lines, r.Doc.N
			sr.Short = r.Doc.N < csMinTokens
			if !sr.Short {
				res.Stats.Reps++
			} else {
				res.Stats.Short++
			}
		} else {
			sr.Short = true
			res.Stats.Unavailable++
		}
		res.Reps[i] = sr
	}

	// 按「题 × 语言家族」分池比对
	type poolKey struct {
		pid int64
		fam Family
	}
	pools := map[poolKey][]int32{}
	uids, pids := map[int64]bool{}, map[int64]bool{}
	for i, r := range reps {
		uids[r.UID] = true
		pids[r.PID] = true
		if r.Doc == nil || r.Doc.N < csMinTokens {
			continue
		}
		k := poolKey{r.PID, r.Doc.Family}
		pools[k] = append(pools[k], int32(i))
	}
	res.Stats.Students, res.Stats.Problems = len(uids), len(pids)

	memberGroup := make([]int32, len(reps)) // 每份所在相似组的人数
	var keys []poolKey
	for k := range pools {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a].pid != keys[b].pid {
			return keys[a].pid < keys[b].pid
		}
		return keys[a].fam < keys[b].fam
	})
	threshold := in.Threshold
	if threshold <= 0 {
		threshold = 0.5
	}
	for _, k := range keys {
		idx := pools[k]
		if len(idx) < 2 {
			continue
		}
		res.Stats.Comparable += len(idx)
		docs := make([]*Doc, len(idx))
		for x, i := range idx {
			docs[x] = reps[i].Doc
		}
		pr := ScanPool(docs, threshold)
		if pr.Truncated {
			res.Stats.Truncated = true
		}
		for _, m := range pr.Matches {
			res.Pairs = append(res.Pairs, PairOut{A: idx[m.A], B: idx[m.B], Match: m})
		}
		g0 := len(res.Groups)
		docGroup := map[int32]int{}
		for gi, members := range pr.Groups {
			g := Group{PID: k.pid, Members: make([]int32, len(members))}
			for x, m := range members {
				g.Members[x] = idx[m]
				docGroup[m] = gi
			}
			res.Groups = append(res.Groups, g)
		}
		for _, m := range pr.Matches {
			if gi, ok := docGroup[m.A]; ok && m.Sim > res.Groups[g0+gi].MaxSim {
				res.Groups[g0+gi].MaxSim = m.Sim
			}
		}
		for gi := g0; gi < len(res.Groups); gi++ {
			for _, mi := range res.Groups[gi].Members {
				memberGroup[mi] = int32(len(res.Groups[gi].Members))
			}
		}
	}
	sort.Slice(res.Pairs, func(a, b int) bool {
		x, y := res.Pairs[a], res.Pairs[b]
		if x.Sim != y.Sim {
			return x.Sim > y.Sim
		}
		if x.A != y.A {
			return x.A < y.A
		}
		return x.B < y.B
	})
	if len(res.Pairs) > csMaxPairsOut {
		res.Pairs = res.Pairs[:csMaxPairsOut]
		res.Stats.Truncated = true
	}
	if len(res.Pairs) > 0 {
		res.Stats.MaxSim = res.Pairs[0].Sim
	}
	sortGroups(res.Groups)

	res.Signals, res.Stats.Dropped = scanSignals(reps, in, memberGroup)
	res.Stats.Pairs, res.Stats.Groups, res.Stats.Signals = len(res.Pairs), len(res.Groups), len(res.Signals)
	return res
}

// GroupsForPairs 根据当前阈值下保留的相似对重新连组。去掉连接两组的相似对后，
// 原组可能拆成多组，不能只从原组移除落单的成员。返回的成员列表与缓存相互独立。
func GroupsForPairs(reps []ScanRep, pairs []PairOut) []Group {
	groups := []Group{}
	if len(pairs) == 0 {
		return groups
	}
	u := newUF(len(reps))
	for _, p := range pairs {
		u.union(p.A, p.B)
	}
	byRoot := make(map[int32]int)
	for _, p := range pairs {
		root := u.find(p.A)
		i, ok := byRoot[root]
		if !ok {
			i = len(groups)
			byRoot[root] = i
			groups = append(groups, Group{PID: reps[p.A].PID})
		}
		groups[i].MaxSim = max32f(groups[i].MaxSim, p.Sim)
	}
	// 按下标升序收集成员，不为单独的提交分配列表。
	for i := range reps {
		if g, ok := byRoot[u.find(int32(i))]; ok {
			groups[g].Members = append(groups[g].Members, int32(i))
		}
	}
	sortGroups(groups)
	return groups
}

func sortGroups(groups []Group) {
	sort.Slice(groups, func(i, j int) bool {
		x, y := groups[i], groups[j]
		if x.MaxSim != y.MaxSim {
			return x.MaxSim > y.MaxSim
		}
		return x.Members[0] < y.Members[0]
	})
}

// scanSignals 聚合六条线索；只留至少一条线索的行，按线索数降序，截到 csMaxSignals。
// 第二个返回值是被按课堂模板剔除的惯用语类别。
func scanSignals(reps []Rep, in ScanInput, memberGroup []int32) ([]SignalRow, []string) {
	n := len(reps)
	// 惯用语 + 课堂模板剔除（分享按全部解析成功的提交算）
	all := make([]MarkerHits, n)
	for i, r := range reps {
		all[i] = Markers(r.Doc)
	}
	filtered, dropped := DropClassTemplates(all)

	hintsOf := make([][]Hint, n)
	for i, r := range reps {
		if h, ok := MarkerHit(filtered[i]); ok {
			hintsOf[i] = append(hintsOf[i], h)
		}
		if r.Doc != nil {
			var same []*Doc
			for _, h := range in.History[r.UID] {
				if h != nil && h.Family == r.Doc.Family {
					same = append(same, h)
				}
			}
			if ev, ok := StyleDeviation(r.Doc, same); ok {
				if h, ok := StyleHint(ev); ok {
					hintsOf[i] = append(hintsOf[i], h)
				}
			}
			if r.PrevSID != 0 {
				if p, ok := in.Prev[r.PrevSID]; ok && p.Doc != nil {
					cover := float32(0) // 上一份过短：与它谈不上「相同片段」
					if m, ok := Compare(r.Doc, p.Doc); ok {
						cover = m.Sim
					}
					if h, ok := JumpHint(r.At.Sub(p.At), cover, r.Doc.N, r.Doc.Lines, r.PrevSID); ok {
						hintsOf[i] = append(hintsOf[i], h)
					}
				}
			}
		}
		var tokens int32
		if r.Doc != nil {
			tokens = r.Doc.N
		}
		if h, ok := EarlyHint(r.At, in.RoundStart, r.Status, tokens); ok {
			hintsOf[i] = append(hintsOf[i], h)
		}
		if h, ok := GroupHint(int(memberGroup[i])); ok {
			hintsOf[i] = append(hintsOf[i], h)
		}
	}

	// 连续速通（仅作业范围）：每生各题首 AC 的时间序列
	if in.RoundStart.IsZero() {
		byUID := map[int64][]int32{}
		for i, r := range reps {
			if r.Status == StatusAccepted && r.Doc != nil && r.Doc.N >= csMinSignalTokens {
				byUID[r.UID] = append(byUID[r.UID], int32(i))
			}
		}
		for _, list := range byUID {
			sort.Slice(list, func(a, b int) bool { return reps[list[a]].At.Before(reps[list[b]].At) })
			times := make([]time.Time, len(list))
			for x, i := range list {
				times[x] = reps[i].At
			}
			if lo, hi, avg, ok := StreakRun(times); ok {
				hint, _ := StreakHint(hi-lo, avg)
				for x := lo; x < hi; x++ {
					hintsOf[list[x]] = append(hintsOf[list[x]], hint)
				}
			}
		}
	}

	var rows []SignalRow
	for i, hs := range hintsOf {
		if len(hs) > 0 {
			rows = append(rows, SignalRow{Rep: int32(i), Hints: hs})
		}
	}
	sort.Slice(rows, func(a, b int) bool {
		if len(rows[a].Hints) != len(rows[b].Hints) {
			return len(rows[a].Hints) > len(rows[b].Hints)
		}
		return rows[a].Rep < rows[b].Rep
	})
	if len(rows) > csMaxSignals {
		rows = rows[:csMaxSignals]
	}
	return rows, dropped
}
