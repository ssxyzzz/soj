import type { CodeFormat } from '@/types'

// clang-format 决定断行和缩进。仅在词法边界上应用额外的空格偏好，保护注释、字面量和宏。
const lexeme = /(?:u8?|U|L)?R"([^\s()\\]{0,16})\([\s\S]*?\)\1"|(?:u8?|U|L)?(?:"(?:\\[\s\S]|[^"\\\n])*"|'(?:\\[\s\S]|[^'\\\n])*')|\/\/(?:\\\n|[^\n])*|\/\*[\s\S]*?\*\/|(?:\d|\.\d)(?:[eEpP][+-]|[\w.'])*|[\w$\u0080-\uffff]+|>>=|<<=|<=>|->\*|\.\.\.|::|\.\*|->|[+\-*/%&|^!=<>]=|\+\+|--|&&|\|\||>>|<<|##|[^\s]/g
const binary = /^(?:[+*/%&|^=<>-]|[+\-*/%&|^!=<>]=|<<=?|>>=?|<=>|&&|\|\|)$/
const joinHazard = /^(?:\+\+|--|->|\/[/*]|&&|\|\||<<|>>|::|##|[+\-*/%&|^!=<>]=|[<>%]:|%>|:>)$/

function scan(text: string) {
  const parts: { text: string; gap: string; directive: boolean }[] = []
  let end = 0
  let directive = false
  for (const m of text.matchAll(lexeme)) {
    const gap = text.slice(end, m.index)
    const token = m[0]
    if (!parts.length || gap.includes('\n')) directive = token === '#' || (directive && parts.at(-1)?.text === '\\')
    if (token === '"' || token === "'" || (token === '/' && text[m.index! + 1] === '*'))
      throw new Error('请先补全字符串或注释')
    parts.push({ text: token, gap, directive })
    end = m.index! + token.length
  }
  return parts
}

export function cppStyle(p: CodeFormat) {
  return JSON.stringify({
    BasedOnStyle: 'LLVM', ColumnLimit: 0, IndentWidth: 4, ContinuationIndentWidth: 4,
    UseTab: 'Never', IndentCaseLabels: true, IndentPPDirectives: 'None',
    BreakBeforeBraces: !p.indentOnly && p.attachBrace ? 'Attach' : 'Allman',
    SpaceBeforeParens: !p.indentOnly && p.compactKeywords ? 'Never' : 'ControlStatements',
    SortIncludes: 'Never', ReflowComments: 'Never', FixNamespaceComments: false,
    SkipMacroDefinitionBody: true, AllowShortFunctionsOnASingleLine: 'None',
    AllowShortBlocksOnASingleLine: 'Never', AllowShortIfStatementsOnASingleLine: 'Never',
    AllowShortLoopsOnASingleLine: false, AllowShortLambdasOnASingleLine: 'None',
    AllowShortEnumsOnASingleLine: false, MaxEmptyLinesToKeep: p.keepBlankLines ? 65535 : 1,
  })
}

export function applyCppSpacing(source: string, formatted: string, prefs: CodeFormat): string {
  const original = scan(source)
  const tokens = scan(formatted)
  const same = (parts: typeof tokens) =>
    original.length === parts.length && original.every((p, i) => p.text === parts[i].text)
  const unsafe = '无法安全格式化，请检查语法。原代码已保留'
  if (!same(tokens)) throw new Error(unsafe)
  const stack: string[] = []
  const closers: Record<string, string> = { '(': ')', '{': '}', '[': ']' }
  const output: string[] = []
  let prevBinary = false
  for (const [i, part] of tokens.entries()) {
    const orig = original[i]
    const prev = original[i - 1]?.text ?? ''
    let gap = part.gap
    if (!orig.directive) {
      if (Object.hasOwn(closers, part.text)) stack.push(closers[part.text])
      if ([')', '}', ']'].includes(part.text) && stack.pop() !== part.text) throw new Error(unsafe)
    }
    // 仅缩进时只替换原行首空白，不拆行。宏及续行完整保留。
    const isBinary = binary.test(part.text) && !!part.gap && !!tokens[i + 1]?.gap
    if (orig.directive || prev === '\\') {
      gap = orig.gap
    } else if (prefs.indentOnly) {
      if (i === 0 || orig.gap.includes('\n')) {
        gap = orig.gap.slice(0, orig.gap.lastIndexOf('\n') + 1) + (gap.match(/ *$/)?.[0] ?? '')
      } else gap = orig.gap
    } else if (gap.includes('\n') || i === 0) {
      const breaks = orig.gap.split('\n').length - 1
      if (breaks > 1) {
        const count = prefs.keepBlankLines ? breaks : i === 0 ? 1 : 2
        gap = '\n'.repeat(count) + gap.slice(gap.lastIndexOf('\n') + 1)
      }
    } else if (gap && !joinHazard.test(prev.slice(-1) + part.text[0])) {
      if ((prefs.compactCommas && prev === ',') ||
          (prefs.compactOperators && (prevBinary || isBinary) && !part.text.startsWith('//') && !part.text.startsWith('/*'))) gap = ''
    }
    prevBinary = isBinary
    output.push(gap, orig.text)
  }
  if (stack.length) throw new Error(unsafe)
  const tail = source.slice(source.trimEnd().length)
  const result = output.join('') + (prefs.indentOnly || prefs.keepBlankLines ? tail : tail.includes('\n') ? '\n' : '')
  if (!same(scan(result))) throw new Error(unsafe)
  return result
}
