// Package codesim 代码查重与 AI 代写线索的纯计算核：词法归一、指纹、比对、风格特征。
// 只吃内存里的字符串与时间，不碰 Mongo、不发外部请求——便于无库单测。
//
// 两件事分开（设计结论见 notes）：相似度是确定性证据，给老师看「谁和谁、多少比例、
// 相同在哪几段」；AI 线索只是线索，不出概率分、不做判定——公开研究结论是现有检测器
// 在代码上表现很差，初学者代码尤其难分，照「判定」去做得到的是一份会冤枉学生的名单。
package codesim

import "time"

// Family 语言家族：C 与 C++ 共用词法器互比，Python 单独比，不跨家族。
type Family string

const (
	FamilyC      Family = "c"
	FamilyPython Family = "python"
)

// FamilyOf 判题语言 id → 家族；不认识的语言返回空串（调用方跳过该提交）。
func FamilyOf(lang string) Family {
	switch lang {
	case "c", "cpp":
		return FamilyC
	case "python3":
		return FamilyPython
	}
	return ""
}

// 参数（常量口径，初值；验收期按本机真实提交校准）。
const (
	csK           = 10            // k-gram 长度（词法单元）
	csW           = 16            // winnowing 窗口 = 相邻指纹间距上限；任取连续 W 个位置必有一个指纹
	csMinSpan     = csW + csK - 1 // 计入覆盖的最短相同片段（25 个词法单元 ≈ 3–4 行）
	csMinTokens   = 40            // 归一后不足这么多词法单元的短代码不比对
	csMaxPairDocs = 50            // 同一题里同一指纹出现在超过这么多份提交里 → 不直接配对，走整组抽样
	csMaxGroupAll = 150           // 整组全量两两比对的成员上限；超过只与枢轴比（组员照常列出）
	csSampleDocs  = 24            // 整组抽样的样本数
	csMaxCode     = 64 << 10      // 单份代码上限（与提交上限同；防御性截断）
	csMaxCands    = 500000        // 候选对上限（超出只留共有指纹最多的）
)

// StatusAccepted 判题通过状态（与 repo.StatusAccepted 同值；纯计算包不引 repo）。
const StatusAccepted = "Accepted"

// FP 指纹：哈希与其在词法单元流中的起点（k-gram 首个单元下标）。
type FP struct {
	Hash uint64
	Pos  int32
}

// Comment 一段注释或文档串（线索取证与说明用）。
type Comment struct {
	Line  int32  // 起始行（1 起）
	Text  string // 正文（不含定界符）
	Block bool   // 块注释
	Doc   bool   // Python 文档串（三引号）
}

// Features 风格特征（「风格偏离本人」线索用；全部是代码文本的客观统计量）。
type Features struct {
	CommentRatio float32 // 注释字符 / 代码字符
	BlankRatio   float32 // 空行 / 总行数
	IdentLen     float32 // 标识符平均长度（不含关键字与标准库名）
	SingleLetter float32 // 单字母标识符占「不同标识符」的比例
	Descriptive  float32 // 下划线或驼峰命名的标识符占比（≥2 字符的标识符中）
	IndentCons   float32 // 缩进一致性：缩进宽度是主单位整数倍的代码行占比
	LineLen      float32 // 代码行平均字符数（不含空白）
	FuncCount    float32 // 函数定义数
}

// FeatureNames 与 Features 字段一一对应的展示名（证据文案用）。
var FeatureNames = []string{"注释密度", "空行率", "标识符平均长度", "单字母变量占比", "描述性命名占比", "缩进一致性", "代码行平均长度", "函数个数"}

// values 按 FeatureNames 顺序取值。
func (f Features) values() [8]float32 {
	return [8]float32{f.CommentRatio, f.BlankRatio, f.IdentLen, f.SingleLetter, f.Descriptive, f.IndentCons, f.LineLen, f.FuncCount}
}

// Doc 一份解析后的代码：结构流（变量名 / 数字 / 字符串归一）与原文流（只去注释空白）各一套指纹。
type Doc struct {
	SID    int64
	Family Family
	Lang   string
	N      int32 // 归一后词法单元数
	Lines  int32 // 源码总行数

	codes  []uint64 // 结构归一流，每单元一码
	pcodes []uint64 // 原文流，与 codes 等长同位
	lineOf []int32  // 每个单元所在行（1 起）
	fp     []FP     // 结构流指纹（位置升序）
	pfp    []FP     // 原文流指纹

	Feat Features
	lx   *lexed
}

// Parse 解析一份代码；语言不在支持范围或代码为空时返回 nil。
func Parse(lang, code string) *Doc {
	fam := FamilyOf(lang)
	if fam == "" || code == "" {
		return nil
	}
	if len(code) > csMaxCode {
		code = code[:csMaxCode]
	}
	lx := lex(fam, code)
	d := &Doc{Family: fam, Lang: lang, Lines: lx.lineCount, lx: lx}
	d.codes = make([]uint64, len(lx.toks))
	d.pcodes = make([]uint64, len(lx.toks))
	d.lineOf = make([]int32, len(lx.toks))
	for i, t := range lx.toks {
		d.codes[i] = tokCode(t, false)
		d.pcodes[i] = tokCode(t, true)
		d.lineOf[i] = t.line
	}
	d.N = int32(len(d.codes))
	d.fp = fingerprints(d.codes)
	d.pfp = fingerprints(d.pcodes)
	d.Feat = features(lx)
	return d
}

// Renamed 改名文本：用户自定义标识符按首次出现顺序统一改成 v1、v2…（标准库 / 内置名豁免），
// 其余原样——改了变量名的两份代码在这个视图下逐字相同，交给前端 merge 视图零差异。
func (d *Doc) Renamed() string { return renamedText(d.lx) }

// Comments 全部注释 / 文档串。
func (d *Doc) Comments() []Comment { return d.lx.comments }

// Source 改名前的原文（对照弹窗用）。
func (d *Doc) Source() string { return d.lx.src }

// At 扫描用的提交摘要（取数层填；纯计算只读时间与状态）。
type Stub struct {
	SID    int64
	UID    int64
	PID    int64
	Uname  string
	Lang   string
	Status string
	At     time.Time
}
