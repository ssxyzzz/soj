// CodeMirror 主题（v0.102）：站内编辑器明暗观感的唯一实现，CodeEditor / DiffView / MdEditorInner 共用。
// - 基础主题：字号 / 字体 / 行高 + 明暗标记（{ dark }）。CM 自带深色基础变体——行号槽 / 活动行 /
//   选区 / 补全弹层 / 折叠占位随 dark 标记切换，不必手写 CSS；深色下再叠站内深色代码面的底色与字色。
// - 语法高亮：配色是 JS 定值（HighlightStyle），类名运行时生成、CSS 覆盖不到。浅色沿用 CM 默认的
//   defaultHighlightStyle（basicSetup 内置的回退高亮，观感不变）；深色换一份 HighlightStyle，颜色直接
//   引 main.css 的 --hl-* token——与 Markdown 代码块（main.css hljs 段）同一套定值，换色只改 main.css。
// - 明暗取自编辑器宿主的就近 data-theme（utils/theme.ts themeOf）：恒白岛（挑战页等）里的编辑器
//   恒为浅色，与所在页面一致。
// 切主题：调用方把 cmEditorTheme() 放进 Compartment，在 watchTheme 回调里重配置。
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { tags } from '@lezer/highlight'
import type { Extension } from '@codemirror/state'
import { EditorView } from '@codemirror/view'

import { isDark, themeOf } from './theme'

export interface EditorFace {
  /** 挂载宿主：判定就近主题用；缺省按 <html> */
  host?: Element | null
  /** CSS font-family 整串（含引号与回落栈） */
  fontFamily: string
  fontSize: string
  lineHeight: string
  /** 编辑器根高度（'100%' 时父容器需有确定高度）；缺省不设 */
  height?: string
  /** .cm-content 内距；缺省不设 */
  contentPadding?: string
  /** 行号槽字号；缺省随编辑器 */
  guttersFontSize?: string
}

/** 深色高亮：--hl-* 的深色值见 main.css 深色块（关键字 = --soj-code-kw 蓝，注释蓝灰） */
const darkHighlight = HighlightStyle.define(
  [
    { tag: tags.meta, color: 'var(--hl-keyword)' },
    { tag: tags.link, color: 'var(--hl-fg)', textDecoration: 'underline' },
    { tag: tags.heading, color: 'var(--hl-fg)', fontWeight: 'bold' },
    { tag: [tags.emphasis, tags.strong], color: 'var(--hl-fg)' },
    { tag: tags.strikethrough, textDecoration: 'line-through' },
    { tag: tags.keyword, color: 'var(--hl-keyword)' },
    { tag: [tags.atom, tags.bool, tags.url, tags.contentSeparator, tags.labelName], color: 'var(--hl-const)' },
    { tag: [tags.literal, tags.inserted], color: 'var(--hl-const)' },
    { tag: [tags.string, tags.deleted], color: 'var(--hl-string)' },
    { tag: [tags.regexp, tags.escape, tags.special(tags.string)], color: 'var(--hl-string)' },
    { tag: tags.definition(tags.variableName), color: 'var(--hl-title)' },
    { tag: tags.local(tags.variableName), color: 'var(--hl-fg)' },
    { tag: [tags.typeName, tags.namespace], color: 'var(--hl-builtin)' },
    { tag: tags.className, color: 'var(--hl-builtin)' },
    { tag: [tags.special(tags.variableName), tags.definition(tags.propertyName)], color: 'var(--hl-title)' },
    { tag: tags.comment, color: 'var(--hl-comment)' },
    { tag: tags.invalid, color: 'var(--hl-del)' },
  ],
  { themeType: 'dark' },
)

type Rule = Record<string, string>

/**
 * 编辑器主题扩展（基础主题 + 深色时的语法高亮），放进 Compartment 使用；
 * extra 为各编辑器私有的样式补充（与 EditorView.theme 的 spec 同形）。
 */
export function cmEditorTheme(face: EditorFace, extra: Record<string, Rule> = {}): Extension {
  const dark = isDark(themeOf(face.host))
  const root: Rule = { fontSize: face.fontSize }
  if (face.height) root.height = face.height
  const content: Rule = { fontFamily: face.fontFamily, lineHeight: face.lineHeight }
  if (face.contentPadding) content.padding = face.contentPadding
  const gutters: Rule = { fontFamily: face.fontFamily }
  if (face.guttersFontSize) gutters.fontSize = face.guttersFontSize
  // 深色 = 站内深色代码面（与 CodePane / Markdown 代码块同一张脸）；活动行 / 占位字
  // 把 CM 深色基础变体的默认值（灰底条、#888 占位）对齐到站内 token
  const darkRules: Record<string, Rule> = {}
  if (dark) {
    root.backgroundColor = 'var(--soj-code-bg)'
    root.color = 'var(--soj-code-fg)'
    gutters.backgroundColor = 'transparent'
    gutters.color = 'var(--soj-code-ln)'
    darkRules['.cm-activeLine'] = { backgroundColor: 'rgba(255, 255, 255, 0.045)' }
    darkRules['.cm-activeLineGutter'] = { backgroundColor: 'transparent' }
    darkRules['.cm-placeholder'] = { color: 'var(--soj-ink-3)' }
  }
  const base = EditorView.theme(
    { '&': root, '.cm-content': content, '.cm-gutters': gutters, '.cm-line': { lineHeight: face.lineHeight }, ...darkRules, ...extra },
    { dark },
  )
  return dark ? [base, syntaxHighlighting(darkHighlight)] : base
}
