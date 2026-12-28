package codesim

// 词法归一：C / C++ / Python 三种判题语言共用一套手写扫描器（C 与 C++ 同一支），
// 产出与原码位置对应的原始记号流，再由 codesim.go 派生结构归一流、原文流、改名文本与风格特征。
// 只做词法级归一、不建语法树——查重要的是「改注释 / 改空白 / 改变量名 / 调顺序」躲不过，
// 这几样都在词法层就能抹平。

import (
	"strconv"
	"strings"
)

type tokKind uint8

const (
	tkIdent   tokKind = iota // 标识符（变量 / 函数 / 类型名——归一后视作同一记号）
	tkKeyword                // 语言关键字
	tkBuiltin                // 标准库 / 内置名（归一后保留身份，改名时豁免）
	tkNumber
	tkString
	tkOp
	tkNewline // Python 逻辑行结束
	tkIndent  // Python 缩进变化
)

type rawTok struct {
	kind       tokKind
	start, end int32  // 源码字节区间 [start, end)
	line       int32  // 所在行（1 起）
	text       string // 标识符 / 关键字 / 内置名 / 运算符的原文；数字为字面量、字符串为内容
	num        int32  // tkIndent：层数变化（正 = 缩进，负 = 回退）
}

type lexed struct {
	family     Family
	src        string
	toks       []rawTok
	comments   []Comment
	imports    []string // Python：import 行引入的模块名（import 行本身丢弃）
	decorators int      // Python：装饰器个数（逻辑行首个记号是 @）
	lineCount  int32
	lineChars  []int32 // 每行代码字符数（不含空白、不含注释）
	hasCode    []bool
	hasComment []bool
}

func wordSet(s string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, w := range strings.Fields(s) {
		m[w] = struct{}{}
	}
	return m
}

// cKeywords C11 + C++14 关键字。
var cKeywords = wordSet(`alignas alignof and and_eq asm auto bitand bitor bool break case catch char
char16_t char32_t class compl const constexpr const_cast continue decltype default delete do double
dynamic_cast else enum explicit export extern false float for friend goto if inline int long mutable
namespace new noexcept not not_eq nullptr operator or or_eq private protected public register
reinterpret_cast return short signed sizeof static static_assert static_cast struct switch template
this thread_local throw true try typedef typeid typename union unsigned using virtual void volatile
wchar_t while xor xor_eq`)

var pyKeywords = wordSet(`False None True and as assert async await break class continue def del elif
else except finally for from global if import in is lambda nonlocal not or pass raise return try
while with yield`)

// cBuiltins 标准库 / 内置名：归一后保留身份（两份独立写法用不用 sort、cin 还是 scanf 是真差异），
// 改名视图里豁免。只收竞赛代码常见名，不追求全。
var cBuiltins = wordSet(`cin cout cerr endl std ios sync_with_stdio tie precision fixed setprecision setw
setfill boolalpha hex dec oct flush ws scanf printf fprintf sprintf snprintf sscanf fscanf puts putchar
getchar gets fgets fputs fopen fclose freopen fflush stdin stdout stderr EOF NULL malloc calloc realloc
free memset memcpy memmove memcmp strcmp strncmp strcpy strncpy strlen strstr strchr strrchr strcat
strtol atoi atol atof strtok qsort bsearch abs labs fabs fabsf sqrt pow log log2 log10 exp sin cos tan
atan atan2 floor ceil round fmod cbrt hypot trunc isnan isinf isfinite fmax fmin toupper tolower
isalpha isdigit isspace isupper islower isalnum sort stable_sort nth_element partial_sort max min
max_element min_element swap reverse fill count find accumulate iota unique lower_bound upper_bound
binary_search next_permutation prev_permutation __gcd __lg __builtin_popcount __builtin_popcountll
__builtin_clz __builtin_ctz __builtin_bswap32 INT_MAX INT_MIN LLONG_MAX LLONG_MIN LONG_MAX LONG_MIN
DBL_MAX DBL_MIN EPS numeric_limits size_t vector string wstring pair make_pair queue priority_queue
stack deque list set multiset map multimap unordered_map unordered_set bitset array tuple get tie
make_tuple push_back pop_back push pop top front back empty size length substr c_str append erase
insert begin end rbegin rend clear resize assign at first second to_string stoi stol stoll stod
stringstream istringstream ostringstream getline hash less greater iterator const_iterator npos
push_heap pop_heap make_heap sort_heap inplace_merge merge set_intersection set_union set_difference
exit abort assert rand srand time clock CLOCKS_PER_SEC EXIT_SUCCESS EXIT_FAILURE div modf frexp
ldexp __int128 split`)

// pyBuiltins Python 内置与常见标准库名。
var pyBuiltins = wordSet(`print input range len int float str list tuple dict set frozenset bool complex
abs min max sum sorted enumerate zip map filter reduce ord chr hex oct bin round pow divmod any all
isinstance issubclass type open read readline readlines write writelines split rsplit splitlines join
strip lstrip rstrip replace find rfind index startswith endswith format format_map lower upper title
capitalize swapcase center ljust rjust zfill isdigit isalpha isalnum isspace isupper islower encode
decode append extend insert remove count reverse sort pop clear copy keys values items get update
setdefault fromkeys defaultdict deque Counter OrderedDict heapq heappush heappop heapify heappushmax
heappopmax nlargest nsmallest bisect bisect_left bisect_right insort math sqrt floor ceil gcd inf pi e
sys stdin stdout setrecursionlimit maxsize exit argv object super self classmethod staticmethod property
Exception ValueError TypeError KeyError IndexError RuntimeError RecursionError IOError OSError
StopIteration ArithmeticError ZeroDivisionError OverflowError NameError AttributeError ImportError
MemoryError eval exec repr id hash iter next slice reversed vars dir locals globals functools lru_cache
cache itertools combinations permutations product accumulate combinations_with_replacement chain groupby
collections typing List Dict Tuple Set Optional Union Callable TypeVar Any __name__ __main__ __doc__
__slots__ __init__ __repr__ __str__ __len__`)

// opList 运算符与标点（长者优先；Python 的 // 与 ** 在 C 族里到不了这里——// 是注释）。
var opList = []string{
	"<<=", ">>=", "**=", "//=", "...",
	"<<", ">>", "<=", ">=", "==", "!=", "&&", "||", "++", "--",
	"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "->", "::", "**", "//", ":=", "@=",
	"+", "-", "*", "/", "%", "=", "<", ">", "!", "&", "|", "^", "~", "?", ":", ";", ",", ".",
	"(", ")", "[", "]", "{", "}", "@", "$",
}

var opIndex = func() map[string]int {
	m := make(map[string]int, len(opList))
	for i, s := range opList {
		m[s] = i + 1
	}
	return m
}()

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func isIdentByte(c byte) bool { return isIdentStart(c) || (c >= '0' && c <= '9') }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// column 行首空白的显示列（制表符按 8 列停靠）。
func column(ws string) int {
	col := 0
	for i := 0; i < len(ws); i++ {
		if ws[i] == '\t' {
			col += 8 - col%8
		} else {
			col++
		}
	}
	return col
}

func lineStarts(src string) []int32 {
	out := []int32{0}
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			out = append(out, int32(i+1))
		}
	}
	return out
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mini(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// pyImportModules 从 import 语句里取模块名：「import a, b as c」→ a、b；「from a.b import x」→ a.b。
func pyImportModules(stmt string) []string {
	fields := strings.Fields(stmt)
	if len(fields) < 2 {
		return nil
	}
	if fields[0] == "from" {
		return []string{fields[1]}
	}
	var out []string
	for _, f := range strings.Split(strings.Join(fields[1:], " "), ",") {
		fs := strings.Fields(f)
		if len(fs) > 0 {
			out = append(out, fs[0])
		}
	}
	return out
}

// lex 源码 → 原始记号流 + 注释表 + 逐行统计。
func lex(family Family, src string) *lexed {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lx := &lexed{family: family, src: src}
	py := family == FamilyPython
	n := len(src)
	line := int32(1) // 当前记号所在行
	lineStart := 0   // 当前物理行起点（算缩进列用）
	indents := []int{0}
	paren := 0
	atLineStart := true
	sig := false // 当前逻辑行（Python）已有有效记号

	// addTok 记号落在 startLine 行（跨行串 / 块注释后的行号推进不影响它）
	addTok := func(startLine int32, kind tokKind, start, end int32, text string, num int32) {
		lx.toks = append(lx.toks, rawTok{kind: kind, start: start, end: end, line: startLine, text: text, num: num})
	}
	// bump [from, to) 里的换行计入行号，lineStart 跟到其中最后一行
	bump := func(from, to int) {
		seg := src[from:to]
		if nl := strings.LastIndexByte(seg, '\n'); nl >= 0 {
			line += int32(strings.Count(seg, "\n"))
			lineStart = from + nl + 1
		}
	}
	// skipLine 从 i 起跳到行尾（含反斜杠续行），返回行尾下标
	skipLine := func(i int) int {
		for i < n {
			if src[i] == '\\' && i+1 < n && src[i+1] == '\n' {
				i += 2
				continue
			}
			if src[i] == '\n' {
				break
			}
			i++
		}
		return i
	}
	// scanQuoted 从 src[q] 的引号扫到配对引号（转义一并越过）；返回内容结束与记号结束
	scanQuoted := func(q int) (int, int) {
		ch := src[q]
		j := q + 1
		for j < n {
			if src[j] == '\\' && j+1 < n {
				j += 2
				continue
			}
			if src[j] == ch || src[j] == '\n' {
				break // 闭合或未到行尾即终止
			}
			j++
		}
		if j < n && src[j] == ch {
			return j, j + 1
		}
		return n, n
	}
	// lexString 从 src[q] 的引号扫一个字符串；start = 记号起点（含 r/b/f/u 前缀）。
	// Python 三引号串整段取，逻辑行首个记号的三引号串记作文档串。返回记号后的下标。
	lexString := func(start, q int, firstTok bool) int {
		startLine := line
		if py && q+2 < n && src[q+1] == src[q] && src[q+2] == src[q] {
			opener := src[q : q+3]
			off := strings.Index(src[q+3:], opener)
			content, e := src[q+3:], n
			if off >= 0 {
				content = src[q+3 : q+3+off]
				e = q + 3 + off + 3
			}
			if firstTok {
				lx.comments = append(lx.comments, Comment{Line: startLine, Text: content, Block: true, Doc: true})
			}
			bump(start, e)
			addTok(startLine, tkString, int32(start), int32(e), content, 0)
			return e
		}
		contentEnd, tokEnd := scanQuoted(q)
		addTok(startLine, tkString, int32(start), int32(tokEnd), src[q+1:contentEnd], 0)
		return tokEnd
	}

	i := 0
	for i < n {
		c := src[i]
		switch {
		case c == '\\' && i+1 < n && src[i+1] == '\n': // 续行
			line++
			i += 2
			lineStart = i
		case c == '\n':
			if py && paren == 0 {
				if sig {
					addTok(line, tkNewline, int32(i), int32(i+1), "", 0)
					sig = false
				}
				atLineStart = true
			}
			line++
			i++
			lineStart = i
		case c == ' ' || c == '\t' || c == '\v' || c == '\f' || c == '\\':
			i++
		case c == '#' && py:
			j := skipLine(i)
			lx.comments = append(lx.comments, Comment{Line: line, Text: src[i+1 : j]})
			i = j
		case c == '#': // C 族预处理：include / pragma / 条件编译整行丢弃（样板）；define 的宏名与宏体照常分词
			j := i + 1
			for j < n && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			k := j
			for k < n && isIdentByte(src[k]) {
				k++
			}
			if src[j:k] == "define" {
				i = k
				continue
			}
			i = skipLine(k)
		case c == '/' && !py && i+1 < n && src[i+1] == '/':
			j := skipLine(i)
			lx.comments = append(lx.comments, Comment{Line: line, Text: src[i+2 : j]})
			i = j
		case c == '/' && !py && i+1 < n && src[i+1] == '*':
			off := strings.Index(src[i+2:], "*/")
			text, e := src[i+2:], n
			if off >= 0 {
				text = src[i+2 : i+2+off]
				e = i + 2 + off + 2
			}
			lx.comments = append(lx.comments, Comment{Line: line, Text: text, Block: true})
			bump(i, e)
			i = e
		default:
			// Python 行首缩进：只在该行第一个有效记号处结算（空行 / 纯注释行不结算）
			if py && atLineStart && paren == 0 {
				col := column(src[lineStart:i])
				top := indents[len(indents)-1]
				switch {
				case col > top:
					indents = append(indents, col)
					addTok(line, tkIndent, int32(i), int32(i), "", 1)
				case col < top:
					pops := int32(0)
					for len(indents) > 1 && indents[len(indents)-1] > col {
						indents = indents[:len(indents)-1]
						pops++
					}
					addTok(line, tkIndent, int32(i), int32(i), "", -pops)
				}
			}
			firstTok := !sig // 逻辑行首个记号（Python 文档串判定用）
			atLineStart = false
			sig = true
			startLine := line

			switch {
			case isIdentStart(c):
				j := i + 1
				for j < n && isIdentByte(src[j]) {
					j++
				}
				name := src[i:j]
				if py && firstTok && (name == "import" || name == "from") { // import 语句整行丢弃（样板），模块名留档
					sig = false
					lx.imports = append(lx.imports, pyImportModules(src[i:skipLine(i)])...)
					i = skipLine(i)
					continue
				}
				if j < n && (src[j] == '"' || src[j] == '\'') {
					if py {
						switch strings.ToLower(name) {
						case "r", "b", "f", "u", "rb", "br", "fr", "rf": // 字符串前缀
							i = lexString(i, j, firstTok)
							continue
						}
					} else if src[j] == '"' && (name == "R" || name == "u8R" || name == "uR" || name == "UR" || name == "LR") {
						// C++11 原始字符串 R"定界符( … )定界符"
						p := strings.IndexByte(src[j+1:], '(')
						content, e := src[j+1:], n
						if p >= 0 && !strings.ContainsRune(src[j+1:j+1+p], '\n') {
							closer := ")" + src[j+1:j+1+p] + `"`
							if off := strings.Index(src[j+2+p:], closer); off >= 0 {
								content = src[j+2+p : j+2+p+off]
								e = j + 2 + p + off + len(closer)
							}
						}
						bump(i, e)
						addTok(startLine, tkString, int32(i), int32(e), content, 0)
						i = e
						continue
					} else if name == "u8" || name == "u" || name == "U" || name == "L" { // 编码前缀：记号从前缀起
						contentEnd, tokEnd := scanQuoted(j)
						addTok(startLine, tkString, int32(i), int32(tokEnd), src[j+1:contentEnd], 0)
						i = tokEnd
						continue
					}
				}
				kind := tkIdent
				if _, ok := cKeywords[name]; ok && !py {
					kind = tkKeyword
				} else if _, ok := pyKeywords[name]; ok && py {
					kind = tkKeyword
				} else if _, ok := cBuiltins[name]; ok && !py {
					kind = tkBuiltin
				} else if _, ok := pyBuiltins[name]; ok && py {
					kind = tkBuiltin
				}
				addTok(startLine, kind, int32(i), int32(j), name, 0)
				i = j

			case isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1])):
				j := i
				hex := i+1 < n && c == '0' && (src[i+1] == 'x' || src[i+1] == 'X' || src[i+1] == 'b' || src[i+1] == 'B')
				for j < n {
					ch := src[j]
					switch {
					case isIdentByte(ch):
						j++
					case ch == '.' && j+1 < n && isDigit(src[j+1]):
						j++
					case (ch == '+' || ch == '-') && !hex && j > i && (src[j-1] == 'e' || src[j-1] == 'E') && j+1 < n && isDigit(src[j+1]):
						j += 2
					case ch == '\'' && j > i && src[j-1] != '\'' && j+1 < n && isIdentByte(src[j+1]): // C++14 数字分隔符 1'000
						j += 2
					default:
						goto numDone
					}
				}
			numDone:
				addTok(startLine, tkNumber, int32(i), int32(j), src[i:j], 0)
				i = j

			case c == '"' || c == '\'':
				i = lexString(i, i, firstTok)

			default:
				matched := false
				for l := mini(3, n-i); l >= 1; l-- { // 长者优先；不足 3 字节时从实际长度起试
					op := src[i : i+l]
					if _, ok := opIndex[op]; !ok {
						continue
					}
					addTok(startLine, tkOp, int32(i), int32(i+l), op, 0)
					if py {
						switch {
						case op == "(" || op == "[" || op == "{":
							paren++
						case op == ")" || op == "]" || op == "}":
							if paren > 0 {
								paren--
							}
						case op == "@" && firstTok:
							lx.decorators++
						}
					}
					i += l
					matched = true
					break
				}
				if !matched {
					i++ // 认不出的字符丢弃
				}
			}
		}
	}
	lx.finish()
	return lx
}

// finish 逐行统计（行数、空行、每行代码字符数、注释覆盖）。
func (lx *lexed) finish() {
	lx.lineCount = int32(strings.Count(lx.src, "\n"))
	if lx.lineCount == 0 || !strings.HasSuffix(lx.src, "\n") {
		lx.lineCount++
	}
	lx.lineChars = make([]int32, lx.lineCount+1)
	lx.hasCode = make([]bool, lx.lineCount+1)
	lx.hasComment = make([]bool, lx.lineCount+1)
	for _, t := range lx.toks {
		if t.kind == tkIndent || t.kind == tkNewline {
			continue
		}
		if int(t.line) < len(lx.hasCode) {
			lx.hasCode[t.line] = true
			lx.lineChars[t.line] += int32(len(strings.Map(func(r rune) rune {
				if r == ' ' || r == '\t' {
					return -1
				}
				return r
			}, lx.src[t.start:t.end])))
		}
	}
	for _, cm := range lx.comments {
		for ln := cm.Line; ln <= cm.Line+int32(strings.Count(cm.Text, "\n")); ln++ {
			if int(ln) < len(lx.hasComment) {
				lx.hasComment[ln] = true
			}
		}
	}
}

// renamedText 改名文本：用户自定义标识符按首次出现顺序统一改成 v1、v2…（标准库 / 内置名豁免）。
func renamedText(lx *lexed) string {
	var b strings.Builder
	b.Grow(len(lx.src) + 32)
	last := int32(0)
	next := map[string]int{}
	for _, t := range lx.toks {
		// main 是程序入口不是变量：改名视图里保留（只影响展示，不进比对）
		if t.kind != tkIdent || t.text == "main" {
			continue
		}
		id, ok := next[t.text]
		if !ok {
			id = len(next) + 1
			next[t.text] = id
		}
		b.WriteString(lx.src[last:t.start])
		b.WriteByte('v')
		b.WriteString(strconv.Itoa(id))
		last = t.end
	}
	b.WriteString(lx.src[last:])
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	return strings.Join(lines, "\n")
}

// features 风格特征（Features 各字段的口径见类型注释）。
func features(lx *lexed) Features {
	var f Features
	totalChars := int32(0)
	for _, c := range lx.lineChars {
		totalChars += c
	}
	commentChars := 0
	for _, cm := range lx.comments {
		commentChars += len([]rune(strings.TrimSpace(cm.Text)))
	}
	f.CommentRatio = float32(commentChars) / float32(max32(1, totalChars))

	blank, codeLines := int32(0), int32(0)
	for ln := int32(1); ln <= lx.lineCount; ln++ {
		switch {
		case lx.hasCode[ln]:
			codeLines++
		case !lx.hasComment[ln]:
			blank++
		}
	}
	f.BlankRatio = float32(blank) / float32(max32(1, lx.lineCount))
	f.LineLen = float32(totalChars) / float32(max32(1, codeLines))

	occ, lenSum := 0, 0
	distinct := map[string]struct{}{}
	for _, t := range lx.toks {
		if t.kind != tkIdent {
			continue
		}
		occ++
		lenSum += len([]rune(t.text))
		distinct[t.text] = struct{}{}
	}
	if occ > 0 {
		f.IdentLen = float32(lenSum) / float32(occ)
	}
	single, desc, multi := 0, 0, 0
	for name := range distinct {
		r := []rune(name)
		if len(r) == 1 {
			single++
			continue
		}
		multi++
		if strings.ContainsRune(name, '_') || strings.ToUpper(string(r[1])) != string(r[1]) {
			desc++
		}
	}
	f.SingleLetter = float32(single) / float32(maxi(1, len(distinct)))
	f.Descriptive = float32(desc) / float32(maxi(1, multi))

	// 缩进一致性：缩进行的主单位 = 出现最多的缩进宽度；一致 = 宽度是主单位的整数倍
	starts := lineStarts(lx.src)
	hist := map[int]int{}
	indented := 0
	for ln := int32(1); ln <= lx.lineCount; ln++ {
		if !lx.hasCode[ln] || int(ln-1) >= len(starts) {
			continue
		}
		s := int(starts[ln-1])
		e := s
		for e < len(lx.src) && (lx.src[e] == ' ' || lx.src[e] == '\t') {
			e++
		}
		if col := column(lx.src[s:e]); col > 0 {
			indented++
			hist[col]++
		}
	}
	f.IndentCons = 1
	if indented > 0 {
		unit, best := 0, -1
		for col, cnt := range hist {
			if cnt > best || (cnt == best && col < unit) {
				unit, best = col, cnt
			}
		}
		ok := 0
		for col, cnt := range hist {
			if col%unit == 0 {
				ok += cnt
			}
		}
		f.IndentCons = float32(ok) / float32(indented)
	}
	f.FuncCount = float32(funcCount(lx))
	return f
}

// funcCount 函数定义数：C 族 = 「标识符 ( … ) [const/noexcept/override/final] {」且花括号深度 ≤ 1；
// Python = def 个数。
func funcCount(lx *lexed) int {
	toks := lx.toks
	if lx.family == FamilyPython {
		n := 0
		for _, t := range toks {
			if t.kind == tkKeyword && t.text == "def" {
				n++
			}
		}
		return n
	}
	n, depth := 0, 0
	for i, t := range toks {
		switch {
		case t.kind == tkOp && t.text == "{":
			depth++
		case t.kind == tkOp && t.text == "}":
			if depth > 0 {
				depth--
			}
		case t.kind == tkIdent && i+1 < len(toks) && toks[i+1].text == "(":
			p, j := 1, i+2
			for ; j < len(toks) && p > 0; j++ {
				switch toks[j].text {
				case "(":
					p++
				case ")":
					p--
				}
			}
			// j = 配对右括号之后；尾随限定符与尾置返回类型跳过
			for j < len(toks) && ((toks[j].kind == tkKeyword && (toks[j].text == "const" || toks[j].text == "noexcept" || toks[j].text == "override" || toks[j].text == "final")) || toks[j].text == "->") {
				if toks[j].text == "->" {
					j++
				}
				j++
			}
			if j < len(toks) && toks[j].text == "{" && depth <= 1 {
				n++
			}
		}
	}
	return n
}
