package codesim

// 比对：共同指纹当锚点 → 向两侧按词法单元精确延伸成相同片段 → 合并求覆盖率；
// 同题同家族的池子出相似对与相似组。
//
// 相似度 = 较短一份里被「相同片段」覆盖的词法单元比例。相同片段 = 归一后连续 ≥ MinSpan 个
// 单元完全相同：winnowing 保证这么长的片段至少留下一对共同指纹（锚点），锚点两侧再按单元
// 精确延伸到片段边界——量出来就是真实的相同长度，不是近似。共用开头模板的独立写法到不了
// 阈值，改注释 / 改空白 / 改变量名 / 调换函数顺序则躲不过。

import "sort"

// Match 一对相似提交的比对结果。A / B 是池内下标（结果下发时由 PairOut 换成代表提交下标，不进 JSON）。
type Match struct {
	A            int32   `json:"-"`
	B            int32   `json:"-"`
	Sim          float32 `json:"sim"`           // 主数：较短一份被相同片段覆盖的比例
	SimA         float32 `json:"sim_a"`         // 甲被覆盖的比例
	SimB         float32 `json:"sim_b"`         // 乙被覆盖的比例
	Verbatim     float32 `json:"verbatim"`      // 原文流（变量名不归一）同口径——与 Sim 拉开 = 改了变量名
	Longest      int32   `json:"longest"`       // 最长相同片段（词法单元）
	LongestLines int32   `json:"longest_lines"` // 最长相同片段行数（按甲的行号）
	Chains       int32   `json:"chains"`        // 相同片段数
	PivotOnly    bool    `json:"pivot_only"`    // 大组里只与枢轴比过（组员照常列出）
}

// ScanResult 一个池（同题同家族）的比对结果。
type ScanResult struct {
	Matches   []Match   // 阈值以上，按相似度降序
	Groups    [][]int32 // 相似组（并查集连通分量，≥2 份），按组内最高相似度降序；组员下标升序
	Truncated bool      // 候选对或大组内的对因上限被截断
}

type blockCov struct {
	unionA, unionB int32
	longest        int32
	blocks         int32
	longLines      int32
}

// blockCover 两份文档的共同指纹 → 锚点 → 精确延伸成相同片段（≥ MinSpan 才计入）→ 各自的覆盖单元数。
// lineOf 是 A 的单元行号表（算最长片段的行数）。
func blockCover(codesA, codesB []uint64, fa, fb []FP, lineOf []int32) blockCov {
	nA, nB := int32(len(codesA)), int32(len(codesB))
	if len(fa) == 0 || len(fb) == 0 {
		return blockCov{}
	}
	// 共同指纹 → 锚点（p, q）：指纹按位置有序而不是按哈希有序，所以用哈希表找共同指纹；
	// 得到的锚点按 p、q 升序
	type anchor struct{ p, q int32 }
	posB := make(map[uint64][]int32, len(fb))
	for _, f := range fb {
		posB[f.Hash] = append(posB[f.Hash], f.Pos)
	}
	var anchors []anchor
	for _, f := range fa {
		for _, q := range posB[f.Hash] {
			anchors = append(anchors, anchor{f.Pos, q})
		}
	}
	// 每个锚点向两侧精确延伸；同一偏移上已被前一片段盖住的锚点不必再延伸
	type blk struct{ s, e, off int32 }
	var blocks []blk
	for _, an := range anchors {
		covered := false
		for _, b := range blocks {
			if an.p >= b.s && an.p < b.e && an.p+b.off == an.q {
				covered = true
				break
			}
		}
		if covered {
			continue
		}
		lo, loB := an.p, an.q
		for lo > 0 && loB > 0 && codesA[lo-1] == codesB[loB-1] {
			lo, loB = lo-1, loB-1
		}
		hi, hiB := an.p+csK, an.q+csK
		for hi < nA && hiB < nB && codesA[hi] == codesB[hiB] {
			hi, hiB = hi+1, hiB+1
		}
		blocks = append(blocks, blk{lo, hi, an.q - an.p})
	}
	var spansA, spansB [][2]int32
	var out blockCov
	for _, b := range blocks {
		if n := b.e - b.s; n >= csMinSpan {
			out.blocks++
			if n > out.longest {
				out.longest = n
				out.longLines = lineOf[b.e-1] - lineOf[b.s] + 1
			}
			spansA = append(spansA, [2]int32{b.s, b.e})
			spansB = append(spansB, [2]int32{b.s + b.off, b.e + b.off})
		}
	}
	out.unionA, out.unionB = unionLen(spansA), unionLen(spansB)
	return out
}

// unionLen 区间并集的总长度。
func unionLen(spans [][2]int32) int32 {
	if len(spans) == 0 {
		return 0
	}
	sort.Slice(spans, func(a, b int) bool { return spans[a][0] < spans[b][0] })
	total := int32(0)
	cur := spans[0]
	for _, s := range spans[1:] {
		if s[0] > cur[1] {
			total += cur[1] - cur[0]
			cur = s
			continue
		}
		if s[1] > cur[1] {
			cur[1] = s[1]
		}
	}
	return total + cur[1] - cur[0]
}

// match 比对两份文档（同家族、均不短于 csMinTokens）。
func match(a, b *Doc) Match {
	m := Match{}
	na, nb := a.N, b.N
	if na == 0 || nb == 0 {
		return m
	}
	s := blockCover(a.codes, b.codes, a.fp, b.fp, a.lineOf)
	m.SimA = float32(s.unionA) / float32(na)
	m.SimB = float32(s.unionB) / float32(nb)
	m.Sim = max32f(m.SimA, m.SimB) // 较短一份的覆盖率
	p := blockCover(a.pcodes, b.pcodes, a.pfp, b.pfp, a.lineOf)
	m.Verbatim = max32f(float32(p.unionA)/float32(na), float32(p.unionB)/float32(nb))
	m.Longest, m.LongestLines, m.Chains = s.longest, s.longLines, s.blocks
	return m
}

func max32f(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// Compare 比对两份代码（外部入口：对照弹窗 / 提交突变线索）。不同家族或过短返回 ok=false。
func Compare(a, b *Doc) (m Match, ok bool) {
	if a == nil || b == nil || a.Family != b.Family || a.N < csMinTokens || b.N < csMinTokens {
		return Match{}, false
	}
	return match(a, b), true
}

type pkey uint64

func pairKey(a, b int32) pkey {
	if a > b {
		a, b = b, a
	}
	return pkey(uint64(uint32(a))<<32 | uint64(uint32(b)))
}

func keyAB(k pkey) (int32, int32) {
	return int32(uint32(k >> 32)), int32(uint32(k))
}

// uf 并查集（成组用）。
type uf struct{ p []int32 }

func newUF(n int) *uf {
	p := make([]int32, n)
	for i := range p {
		p[i] = int32(i)
	}
	return &uf{p: p}
}

func (u *uf) find(x int32) int32 {
	for u.p[x] != x {
		u.p[x] = u.p[u.p[x]] // 路径减半
		x = u.p[x]
	}
	return x
}

func (u *uf) union(a, b int32) {
	ra, rb := u.find(a), u.find(b)
	if ra != rb {
		u.p[rb] = ra
	}
}

func (u *uf) components(minSize int) [][]int32 {
	bucket := map[int32][]int32{}
	for i := range u.p {
		r := u.find(int32(i))
		bucket[r] = append(bucket[r], int32(i))
	}
	var out [][]int32
	for _, members := range bucket {
		if len(members) >= minSize {
			out = append(out, members)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a][0] < out[b][0] })
	return out
}

// evenly 从升序成员表里等距抽样。
func evenly(members []int32, k int) []int32 {
	if len(members) <= k {
		return members
	}
	out := make([]int32, 0, k)
	for s := 0; s < k; s++ {
		out = append(out, members[s*len(members)/k])
	}
	return out
}

// ScanPool 比对一个同题同家族的池子。
//
// 配对只认「非样板指纹」——出现在 ≤ csMaxPairDocs 份提交里的指纹两两出候选对（共有 ≥2 个才算）；
// 出现更多的指纹不直接配对：先把共用它的提交并成组，等距抽样验证组内是否真有长段相同——
// 有则整组列出（全量两两比对，超 csMaxGroupAll 只与枢轴比），没有就按样板丢弃。
// 这样「全班大半互抄」不会被当成样板漏掉，热门模板也不会把池子拖慢。
func ScanPool(docs []*Doc, threshold float32) ScanResult {
	var res ScanResult
	n := len(docs)
	if n < 2 {
		return res
	}
	index := map[uint64][]int32{}
	for i, d := range docs {
		for _, f := range d.fp {
			list := index[f.Hash]
			if len(list) > 0 && list[len(list)-1] == int32(i) {
				continue // 同一份里重复出现的 k-gram：文档只记一次
			}
			index[f.Hash] = append(list, int32(i))
		}
	}
	counts := map[pkey]int32{}
	big := newUF(n)
	for _, list := range index {
		df := len(list)
		switch {
		case df < 2:
		case df <= csMaxPairDocs:
			for x := 0; x < df; x++ {
				for y := x + 1; y < df; y++ {
					counts[pairKey(list[x], list[y])]++
				}
			}
		default:
			for y := 1; y < df; y++ {
				big.union(list[0], list[y])
			}
		}
	}
	cands := make([]pkey, 0, len(counts))
	for k, c := range counts {
		if c >= 2 {
			cands = append(cands, k)
		}
	}
	if len(cands) > csMaxCands {
		sort.Slice(cands, func(a, b int) bool { return counts[cands[a]] > counts[cands[b]] })
		cands = cands[:csMaxCands]
		res.Truncated = true
	}

	kept := map[pkey]Match{}
	verify := func(a, b int32, pivotOnly bool) bool {
		k := pairKey(a, b)
		if _, done := kept[k]; done {
			return true
		}
		x, y := a, b
		if x > y {
			x, y = y, x
		}
		m := match(docs[x], docs[y])
		m.A, m.B, m.PivotOnly = x, y, pivotOnly
		if m.Sim < threshold {
			return false
		}
		kept[k] = m
		return true
	}
	for _, k := range cands {
		a, b := keyAB(k)
		verify(a, b, false)
	}
	for _, members := range big.components(csMaxPairDocs + 1) {
		sample := evenly(members, csSampleDocs)
		pass := false
		for x := 0; x < len(sample); x++ {
			for y := x + 1; y < len(sample); y++ {
				if verify(sample[x], sample[y], false) {
					pass = true
				}
			}
		}
		if !pass {
			continue // 抽样里没有一对过阈值：按样板丢弃
		}
		if len(members) <= csMaxGroupAll {
			for x := 0; x < len(members); x++ {
				for y := x + 1; y < len(members); y++ {
					verify(members[x], members[y], false)
				}
			}
			continue
		}
		res.Truncated = true
		for _, other := range members[1:] {
			verify(members[0], other, true)
		}
	}

	// 成组：阈值以上的对按并查集连成相似组
	g := newUF(n)
	for k := range kept {
		a, b := keyAB(k)
		g.union(a, b)
	}
	best := map[int32]float32{}
	res.Matches = make([]Match, 0, len(kept))
	for _, m := range kept {
		res.Matches = append(res.Matches, m)
		if r := g.find(m.A); m.Sim > best[r] {
			best[r] = m.Sim
		}
	}
	sort.Slice(res.Matches, func(a, b int) bool {
		x, y := res.Matches[a], res.Matches[b]
		if x.Sim != y.Sim {
			return x.Sim > y.Sim
		}
		if x.Longest != y.Longest {
			return x.Longest > y.Longest
		}
		if x.A != y.A {
			return x.A < y.A
		}
		return x.B < y.B
	})
	res.Groups = g.components(2)
	for _, members := range res.Groups {
		sort.Slice(members, func(a, b int) bool { return members[a] < members[b] })
	}
	sort.Slice(res.Groups, func(a, b int) bool {
		ra, rb := g.find(res.Groups[a][0]), g.find(res.Groups[b][0])
		if best[ra] != best[rb] {
			return best[ra] > best[rb]
		}
		return ra < rb
	})
	return res
}
