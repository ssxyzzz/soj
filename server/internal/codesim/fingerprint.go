package codesim

// 指纹：词法单元流 → k-gram 滚动哈希 → winnowing 抽指纹（MOSS 同原理）。
// winnowing 保证任取连续 W 个 k-gram 位置必有一个指纹被留下，所以两份代码只要有
// ≥ W+K-1 个词法单元的相同片段，就至少留下两个「位置偏移相同」的共同指纹可认。

// fnv32 / fnv64 FNV-1a（与 repo/duplicates.go 的 fnv32a 同式；纯计算包不引 repo）。
func fnv32(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func fnv64(s string) uint64 {
	h := uint64(14695981039346656037)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

const codeMask = (uint64(1) << 56) - 1

// tokCode 词法单元 → 64 位码：高 8 位记种类，低 56 位记载荷。
// 结构流（plain=false）：标识符 / 数字 / 字符串一律不带载荷——变量名、常量、输出文案的改动不进指纹。
// 原文流（plain=true）：三者带原文哈希——用来算「原文一致度」，区分逐字相同与改名后相同。
func tokCode(t rawTok, plain bool) uint64 {
	base := uint64(t.kind) << 56
	switch t.kind {
	case tkKeyword, tkBuiltin:
		return base | uint64(fnv32(t.text))
	case tkOp:
		return base | uint64(opIndex[t.text])
	case tkIndent:
		return base | uint64(uint32(t.num))
	case tkIdent, tkNumber, tkString:
		if plain {
			return base | (fnv64(t.text) & codeMask)
		}
	}
	return base
}

// mix64 splitmix64 终混：让低位也均匀（滚动哈希的低位只受末尾几个单元影响）。
func mix64(x uint64) uint64 {
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return x
}

// fingerprints 词法单元流 → 指纹（位置升序、无重复）。
func fingerprints(codes []uint64) []FP {
	return winnow(kgramHashes(codes))
}

// kgramHashes 每个位置的 k-gram 滚动哈希（多项式基 base，模 2^64 自然回绕）。
func kgramHashes(codes []uint64) []uint64 {
	n := len(codes)
	if n < csK {
		return nil
	}
	mixed := make([]uint64, n)
	for i, c := range codes {
		mixed[i] = mix64(c)
	}
	m := n - csK + 1
	hashes := make([]uint64, m)
	const base = uint64(0x100000001b3)
	h, pw := uint64(0), uint64(1)
	for i := 0; i < csK-1; i++ {
		pw *= base // base^(K-1)：滑出首单元时减它
	}
	for i := 0; i < csK; i++ {
		h = h*base + mixed[i] // 溢出回绕是期望行为（模 2^64 的多项式哈希）
	}
	hashes[0] = mix64(h)
	for i := csK; i < n; i++ {
		h -= mixed[i-csK] * pw
		h = h*base + mixed[i]
		hashes[i-csK+1] = mix64(h)
	}
	return hashes
}

// winnow 滑动窗口取最小哈希（并列取最右）。每 W 个连续位置至少留一个指纹。
func winnow(h []uint64) []FP {
	m := len(h)
	if m == 0 {
		return nil
	}
	if m <= csW {
		best := m - 1
		for i := m - 2; i >= 0; i-- {
			if h[i] < h[best] {
				best = i
			}
		}
		return []FP{{Hash: h[best], Pos: int32(best)}}
	}
	out := make([]FP, 0, 2*m/csW+2)
	var deque []int32 // 存下标，对应哈希严格递增：队首即窗口最小
	last := int32(-1)
	for e := 0; e < m; e++ {
		for len(deque) > 0 && h[deque[len(deque)-1]] >= h[e] {
			deque = deque[:len(deque)-1]
		}
		deque = append(deque, int32(e))
		if deque[0] <= int32(e-csW) {
			deque = deque[1:]
		}
		if e >= csW-1 && deque[0] != last {
			out = append(out, FP{Hash: h[deque[0]], Pos: deque[0]})
			last = deque[0]
		}
	}
	return out
}
