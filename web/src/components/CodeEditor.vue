<script setup lang="ts">
// 代码编辑器（v0.5.3）：CodeMirror 6 共享组件，提交弹窗与在线编程复用。
// CM6 全量走动态 import → 独立懒加载 chunk（不进主包、零 CDN）；
// 语言 / 自动补全 / 主题（明暗 + 字体字号）用 Compartment 热切换；自动补全开关走 utils/code.ts 的
// 策略接口（等级门槛 + 默认关闭，v0.57）。
// 补全三层源：include 上下文 → 精选清单（utils/completions.ts）→ 文档内词（completeAnyWord）。
import { onMounted, onUnmounted, ref, watch } from 'vue'

import { CPP_COMPLETIONS, CPP_HEADERS, PY_COMPLETIONS } from '@/utils/completions'
import { watchTheme } from '@/utils/theme'

const props = withDefaults(
  defineProps<{
    modelValue: string
    language?: string // cpp / c / python3（c 复用 cpp 高亮）
    height?: string // 如 '420px'；'100%' 时父容器需有确定高度
    autocomplete?: boolean
    placeholder?: string
    fontSize?: number // px（12-48）
    fontFamily?: string // Consolas / Menlo / Monaco
    wrap?: boolean
    tabIndent?: boolean // Tab 键插入缩进，补全弹层开着时优先接受补全（在线编程开启；关闭时 Tab 移出焦点便于表单导航）
    readOnly?: boolean // 只读查看态（2026-10-27 评测详情/我的提交等代码展示）：不可编辑、无编辑光标，仍可选择复制
  }>(),
  {
    language: 'cpp',
    height: '420px',
    autocomplete: false, // 全站默认关闭；调用方一律显式传值（编辑类走 utils/code.ts 的 acOn）
    placeholder: '',
    fontSize: 14,
    fontFamily: 'Consolas',
    tabIndent: false,
    readOnly: false,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: string): void
  (e: 'ready', scrollDOM: HTMLElement): void // CM 异步挂载完成，带出滚动容器（悬浮件量滚动条占位用）
}>()

const el = ref<HTMLDivElement>()
let view: any = null // EditorView（CM6 经动态 import，类型取不到静态声明，统一 any）
let inner = props.modelValue // 防止 setValue 触发的回显循环
let wrapComp: any = null
let wrapExtension: any = []
let isolateHistory: any = null
let langComp: any = null
let acComp: any = null
let themeComp: any = null
let acFactory: (() => any) | null = null
let themeKit: typeof import('@/utils/cmTheme') | null = null
let unwatchTheme: (() => void) | null = null

// 语言包懒加载（C 与 C++ 共用 C++ 高亮；Java/Go 届时加包）
async function langExt(language: string) {
  if (language === 'python3') {
    const { python } = await import('@codemirror/lang-python')
    return python()
  }
  const { cpp } = await import('@codemirror/lang-cpp')
  return cpp()
}

// 主题组 = 基础主题 + 深色高亮（utils/cmTheme，站内唯一实现）：按当前字体偏好与就近主题重算，
// 放进 themeComp；切主题 / 换字体字号时重配置
function editorTheme() {
  return themeKit!.cmEditorTheme({
    host: el.value,
    fontFamily: `"${props.fontFamily}", Menlo, Monaco, monospace`,
    fontSize: props.fontSize + 'px',
    lineHeight: '1.6',
    height: '100%',
  })
}

function reconfigureTheme() {
  // Compartment.reconfigure 只产出 effect，必须 dispatch 才会生效
  if (!view || !themeComp || !themeKit) return
  view.dispatch({ effects: themeComp.reconfigure(editorTheme()) })
}

onMounted(async () => {
  const [cm, state, vm, autocompleteMod, languageMod, commandsMod, lang, searchZhMod, kit] = await Promise.all([
    import('codemirror'),
    import('@codemirror/state'),
    import('@codemirror/view'),
    import('@codemirror/autocomplete'),
    import('@codemirror/language'),
    import('@codemirror/commands'),
    langExt(props.language),
    import('@/utils/cmSearchZh'), // 搜索面板中文化（默认面板英文裸样式；utils/cmSearchZh）
    import('@/utils/cmTheme'),
  ])
  // 三层补全源（数据在 utils/completions.ts；Ctrl+Space 可显式唤起）：
  // ① include 上下文（#include <…> 内只出标准头，路径字符放宽到 [\w./+]，否则 bits/stdc++.h 打一半即断）
  // ② 精选清单（关键字/std/常用函数/片段，仅词首触发）
  // ③ 文档内词（completeAnyWord：buffer 里出现过的标识符也能补）
  const includeFrom = (ctx: any) => {
    const line = ctx.state.doc.lineAt(ctx.pos)
    const m = line.text.slice(0, ctx.pos - line.from).match(/#include\s*<([^<>]*)$/)
    return m ? ctx.pos - m[1].length : -1
  }
  const includeSource = (ctx: any) => {
    const from = includeFrom(ctx)
    return from < 0 ? null : { from, options: CPP_HEADERS, validFor: /^[\w./+]*$/ }
  }
  const listSource = (ctx: any) => {
    if (includeFrom(ctx) >= 0) return null // include 上下文不混普通词
    // from 含 # 前缀（v0.76.2）：\w 不含 #，旧写法替换范围从 # 之后起，Tab 接受
    // 「#include …」片段时已打的 # 留在原地拼成 ##include（用户实测）；#? 一并纳入
    // 后打 i 补全也带 #，validFor 同步放行 # 防逐键重拉源
    const word = ctx.matchBefore(/#?\w*/)
    if (!word || (word.from === word.to && !ctx.explicit)) return null
    const items = props.language === 'python3' ? PY_COMPLETIONS : CPP_COMPLETIONS
    return { from: word.from, options: items, validFor: /^#?\w*$/ }
  }
  const wordSource = (ctx: any) => (includeFrom(ctx) >= 0 ? null : autocompleteMod.completeAnyWord(ctx))
  wrapComp = new state.Compartment()
  wrapExtension = vm.EditorView.lineWrapping
  isolateHistory = commandsMod.isolateHistory
  langComp = new state.Compartment()
  acComp = new state.Compartment()
  themeComp = new state.Compartment()
  themeKit = kit
  acFactory = () => autocompleteMod.autocompletion({ override: [includeSource, listSource, wordSource] })
  const exts: any[] = [
    cm.basicSetup,
    searchZhMod.searchZh(),
    langComp.of(lang),
    themeComp.of(editorTheme()),
    wrapComp.of(props.wrap ? wrapExtension : []),
    acComp.of(props.autocomplete ? acFactory() : []),
    languageMod.indentUnit.of('    '), // 缩进单位统一 4 空格（自动缩进与 Tab 插入共用）
  ]
  // Tab：补全弹层开着时优先接受补全（CM6 默认键位不含 Tab，此前 indentWithTab 独占导致弹层开着也缩进）；
  // 无弹层时 acceptCompletion 返回 false 自然落回缩进（VS Code 同款）。补全关闭时无弹层，该绑定恒落空无害。
  if (props.tabIndent)
    exts.push(vm.keymap.of([{ key: 'Tab', run: autocompleteMod.acceptCompletion }, commandsMod.indentWithTab]))
  // 只读查看态：readOnly 挡编辑命令，editable:false 去掉编辑光标（内容仍可选择/复制）
  if (props.readOnly) exts.push(state.EditorState.readOnly.of(true), vm.EditorView.editable.of(false))
  if (props.placeholder) exts.push(vm.placeholder(props.placeholder))
  // 控制流语句（for/if/while 等）以 ) 结尾时，换行新行与该行对齐而非 +1 缩进——
  // 适配大括号独立成行的写法：for (...)\n{\n    ...\n}（函数调用的多行参数不受影响，仍 +1）
  exts.push(
    languageMod.indentService.of((context: any, pos: number) => {
      if (props.language === 'python3') return null
      const line = context.lineAt(pos)
      const t = line.text.trimEnd()
      // ① 控制流行悬空：新行与 for/if/while 对齐（大括号独立成行的写法）
      if (/(^|\s)(for|if|else if|while|switch)\s*\(.*\)\s*$/.test(t)) {
        return (t.match(/^\s*/)?.[0] ?? '').length
      }
      // ② 上一行以 { 结尾：新行进入块内，+1 缩进单位（4 空格）
      if (pos > 0) {
        const prev = context.lineAt(pos - 1)
        if (/\{\s*$/.test(prev.text.trimEnd())) {
          return (prev.text.match(/^\s*/)?.[0] ?? '').length + 4
        }
      }
      return null
    }),
  )
  exts.push(
    vm.EditorView.updateListener.of((u: any) => {
      if (u.docChanged) {
        inner = u.state.doc.toString()
        emit('update:modelValue', inner)
      }
    }),
  )
  if (!el.value) return // 等待 chunk 加载期间组件已卸载
  inner = props.modelValue
  view = new cm.EditorView({ doc: inner, extensions: exts, parent: el.value })
  emit('ready', view.scrollDOM)
  // 切主题：基础主题明暗 + 高亮配色整组重配置（恒白岛内的编辑器就近取浅色，重算后不变）
  unwatchTheme = watchTheme(reconfigureTheme)
})

watch(
  () => props.modelValue,
  (v) => {
    if (view && v !== inner) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: v ?? '' } })
      inner = v
    }
  },
)

watch(
  () => props.language,
  async (lang) => {
    // Compartment.reconfigure 只产出 effect，必须 dispatch 才会生效
    if (!view || !langComp) return
    const ext = await langExt(lang)
    if (view && props.language === lang) view.dispatch({ effects: langComp.reconfigure(ext) })
  },
)

watch(
  () => props.autocomplete,
  (v) => {
    if (!view || !acComp) return
    view.dispatch({ effects: acComp.reconfigure(v && acFactory ? acFactory() : []) })
  },
)

watch([() => props.fontFamily, () => props.fontSize], () => {
  // 字号 / 字体偏好热切换：同样经 themeComp 重配置，实时重绘
  reconfigureTheme()
})

watch(() => props.wrap, (enabled) => {
  if (view) view.dispatch({ effects: wrapComp.reconfigure(enabled ? wrapExtension : []) })
})

// 用单次独立事务替换全文，撤销不会连带删除格式化前的输入。
function applyFormat(next: string) {
  if (!view || view.state.doc.toString() === next) return
  const pos = view.state.selection.main.head
  const line = view.state.doc.lineAt(pos)
  const rows = next.split('\n')
  const idx = Math.min(rows.length - 1, line.number - 1)
  const head = rows.slice(0, idx).reduce((n, row) => n + row.length + 1, 0) + Math.min(rows[idx].length, pos - line.from)
  const scroll = view.scrollDOM.scrollTop
  view.dispatch({
    changes: { from: 0, to: view.state.doc.length, insert: next },
    selection: { anchor: head },
    annotations: isolateHistory.of('full'),
  })
  view.scrollDOM.scrollTop = scroll
}
defineExpose({ applyFormat })

onUnmounted(() => {
  unwatchTheme?.()
  view?.destroy()
  view = null
})
</script>

<template>
  <!-- 包装层撑满父容器（el-form-item__content 是 flex，子项不会自动拉伸）；CM6 高度由包装层决定 -->
  <div class="code-editor" :style="{ height: props.height }">
    <div ref="el"></div>
  </div>
</template>

<style scoped>
.code-editor {
  width: 100%;
  /* border-box：自带 1px 边框必须算进 100%，否则在卡体里恒溢出 2px 画出横向滚动条 */
  box-sizing: border-box;
  border: 1px solid var(--el-border-color);
  border-radius: var(--el-border-radius-base);
  overflow: hidden;
}

/* 高度链：包装层(高度 prop) → 挂载层(100%) → .cm-editor(100%,主题) → .cm-scroller(滚动) */
.code-editor > div {
  height: 100%;
}

.code-editor :deep(.cm-editor) {
  height: 100%;
}

.code-editor :deep(.cm-editor.cm-focused) {
  outline: none;
}

.code-editor :deep(.cm-scroller) {
  overflow: auto;
}

.code-editor :deep(.cm-gutters) {
  border-right: 1px solid var(--el-border-color);
  background: var(--el-fill-color-lighter);
}

</style>
