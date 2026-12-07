// 内容限长工具（v0.8）：富文本时代的 utils/richtext.ts 已随查看端渲染管道一并退役，
// 表单校验在用的字节限长是唯一幸存者，落到这里。口径与服务端对齐（UTF-8 字节数）。

/** 题面/说明/题解等内容上限（与服务端 maxStatementSize 一致） */
export const MAX_CONTENT_BYTES = 256 << 10

/** 首页公告上限（与服务端 UpdateSettings 一致） */
export const NOTICE_MAX_BYTES = 64 << 10

export function contentBytes(s: string): number {
  return new TextEncoder().encode(s).length
}

// ---- 代码块复制按钮（站内自建 md-copy-btn） ----
// 在 pre 上挂自建按钮：主蓝文字「复制」（无图标无描边，全站统一的复制入口观感，
// 样式落 main.css .md-copy-btn，与 CopyButton 同款），点击后换「已复制」、变绿并弹
// toast，COPIED_RESET_MS 后恢复。复制走 utils/clipboard 的统一入口（与 CopyButton 同一份）。
// 代码块由查看端/预览动态渲染，MutationObserver（rAF 去抖）补挂新 pre；
// 图示/公式类代码块不挂按钮。

import { COPIED_RESET_MS, copyText } from '@/utils/clipboard'

const copyTimers = new WeakMap<Element, number>()

/** 不挂复制按钮的代码块（图示/公式渲染容器，复制无意义） */
const noCopyLangs = /language-(mermaid|flowchart|echarts|mindmap|plantuml|markmap|abc|graphviz|math|smiles)/

/** 按钮内容：普通代码块（pre 内）与样例格头同一份 */
const COPY_BTN_HTML = '<span class="md-copy-text">复制</span>'

function injectCopyButtons(root: HTMLElement) {
  root.querySelectorAll('pre > code').forEach((code) => {
    const pre = code.parentElement
    if (!pre || pre.querySelector(':scope > .md-copy-btn')) return
    if (noCopyLangs.test(code.className)) return
    // 样例格（.md-io）的 pre 不挂按钮：复制入口在格头「复制」文字按钮（pairIOSamples 创建）
    if (pre.closest('.md-io')) return
    const btn = document.createElement('button')
    btn.type = 'button'
    btn.className = 'md-copy-btn'
    btn.innerHTML = COPY_BTN_HTML
    pre.appendChild(btn)
  })
}

// ---- 样例卡片（```input1/```output1 围栏 → .md-io 网格） ----
// 成对优先：紧邻同号 inputN/outputN 配成两列；落单的编号围栏（只有一侧/错号/隔内容）
// 也生成单列单卡（.md-io-single），格头同为「样例输入 #N/样例输出 #N」（2026-10-25）。
// 只认带编号的围栏：无编号 input/output、「输入：」+裸围栏等写法一律不碰（普通代码块竖排）。
// 位置只认内容根（.vditor-reset）与折叠框（<details>）的直接子块——折叠框里写「样例」
// 是题面常见写法，框内同样成卡；引用块 / 列表项等更深一层的嵌套维持普通代码块。
// 与复制按钮同一套渲染后 DOM 增强管道（观察者 rAF 去抖里跑）：查看端与编辑器分屏
// 预览（MdViewInner，内容根 .vditor-reset——lute 输出 DOM 的类名契约）都生效。

const IO_FENCE_RE = /\blanguage-(input|output)(\d+)\b/

/** pre>code 的围栏信息：inputN/outputN（带编号）返回方向与编号，其余 null */
function ioFenceInfo(code: Element): { dir: 'input' | 'output'; n: string } | null {
  const m = code.className.match(IO_FENCE_RE)
  return m ? { dir: m[1] as 'input' | 'output', n: m[2] } : null
}

function makeIOCell(label: string, pre: HTMLElement): HTMLElement {
  // pre 在配对前可能已被 injectCopyButtons 挂上按钮，移动进卡前摘除
  //（复制入口统一为格头「复制」；配对后 .md-io 内的 pre 不会再被注入）
  pre.querySelector(':scope > .md-copy-btn')?.remove()
  const cell = document.createElement('div')
  cell.className = 'md-io-cell'
  // v3-full codeblk 格头：标签居左 + 「复制」文字按钮居右（样式落 main.css .md-io-head）
  const head = document.createElement('div')
  head.className = 'md-io-head'
  const btn = document.createElement('button')
  btn.type = 'button'
  btn.className = 'md-copy-btn'
  btn.innerHTML = COPY_BTN_HTML
  head.append(document.createTextNode(label), btn)
  cell.append(head, pre) // append 移动 pre 节点，不复制
  return cell
}

export function pairIOSamples(root: HTMLElement) {
  root.querySelectorAll('pre > code').forEach((code) => {
    const pre = code.parentElement
    if (!pre) return
    if (pre.closest('.md-io')) return // 已成卡（幂等：观察者会因节点移动再次触发）
    const parent = pre.parentElement
    if (!parent || !(parent.classList.contains('vditor-reset') || parent.tagName === 'DETAILS')) return
    const info = ioFenceInfo(code)
    if (!info) return
    // 成对优先：紧邻下一个兄弟为同号 output 才双列；否则落单也成卡（单列）
    const nextPre = pre.nextElementSibling
    const nextInfo =
      nextPre?.tagName === 'PRE' ? ioFenceInfo(nextPre.querySelector(':scope > code') ?? nextPre) : null
    const wrap = document.createElement('div')
    wrap.className = 'md-io'
    pre.before(wrap)
    if (info.dir === 'input' && nextInfo && nextInfo.dir === 'output' && nextInfo.n === info.n) {
      wrap.appendChild(makeIOCell('样例输入 #' + info.n, pre))
      wrap.appendChild(makeIOCell('样例输出 #' + nextInfo.n, nextPre as HTMLElement))
    } else {
      wrap.classList.add('md-io-single')
      wrap.appendChild(makeIOCell((info.dir === 'input' ? '样例输入 #' : '样例输出 #') + info.n, pre))
    }
  })
}

export function bindCopyFeedback(root: HTMLElement): () => void {
  injectCopyButtons(root)
  pairIOSamples(root)
  let scheduled = false
  const mo = new MutationObserver(() => {
    if (scheduled) return
    scheduled = true
    requestAnimationFrame(() => {
      scheduled = false
      injectCopyButtons(root)
      pairIOSamples(root)
    })
  })
  mo.observe(root, { childList: true, subtree: true })

  const handler = async (e: Event) => {
    const btn = (e.target as HTMLElement | null)?.closest?.('.md-copy-btn') as HTMLButtonElement | null
    if (!btn) return
    // 普通代码块：按钮在 pre 内；样例格：按钮在格头，pre 在同一 cell 里
    const pre = btn.closest('pre') ?? btn.closest('.md-io-cell')?.querySelector('pre')
    const code = pre?.querySelector('code')
    if (!code) return
    // 代码文本里的不换行空格归一成普通空格、去掉围栏尾换行再复制
    const text = (code.textContent ?? '').replace(/\u00a0/g, ' ').trimEnd()
    if (!(await copyText(text, '已复制'))) return // 失败提示由 copyText 统一弹
    btn.classList.add('md-copied')
    const label = btn.querySelector('.md-copy-text')
    if (label) label.textContent = '已复制'
    window.clearTimeout(copyTimers.get(btn))
    copyTimers.set(
      btn,
      window.setTimeout(() => {
        btn.classList.remove('md-copied')
        const l = btn.querySelector('.md-copy-text')
        if (l) l.textContent = '复制'
      }, COPIED_RESET_MS),
    )
  }
  root.addEventListener('click', handler)
  return () => {
    root.removeEventListener('click', handler)
    mo.disconnect()
  }
}

/** 题面样例解析（```inputN / ```outputN 围栏，与 pairIOSamples 同一口径）：
    按题面顺序返回、编号配对（Map 保序）；输出缺失则期望留空；剔除围栏内容尾换行。
    供在线编程/挑战页「一键填充样例」用（自测面板多组输入）。 */
export function parseIOSamples(md: string): { stdin: string; expected: string }[] {
  const inputs = new Map<string, string>()
  const outputs = new Map<string, string>()
  const re = /```(input|output)(\d+)[^\n]*\n([\s\S]*?)```/g
  for (const m of md.matchAll(re)) {
    ;(m[1] === 'input' ? inputs : outputs).set(m[2], m[3].replace(/\n$/, ''))
  }
  return Array.from(inputs.keys(), (n) => ({
    stdin: inputs.get(n) ?? '',
    expected: outputs.get(n) ?? '',
  }))
}
