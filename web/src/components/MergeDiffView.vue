<script setup lang="ts">
// 代码对比结果视图（v0.104.12 自 DiffView 结果区抽出，/diff 与代码查重对照弹窗共用）：
// @codemirror/merge 分屏 / 上下只读 diff。显示恒为传入的原文（原格式 + 注释保留），
// 比对口径走 diffConfig.override——先按开关归一两侧再 diff，坐标映射回原文行边界
// （utils/codeDiff.ts mapNormalizedChanges）。观感与站内代码查看器同源：CM6 高亮 + 只读态
// （readOnly + editable:false）+ Consolas 主题，CodeEditor.vue 同款链路全量动态 import。
//
// a / b 只在构建时读取（改文本后由调用方调 rebuild()，不随每次击键重建）；
// 挂载时两侧非空即自动构建；语言 / 模式 / 口径开关变化时已构建则即时重比；切主题整组重建。
import { nextTick, onMounted, onUnmounted, ref, watch } from 'vue'

import { mapNormalizedChanges, prepareForDiff } from '@/utils/codeDiff'
import { watchTheme } from '@/utils/theme'

const props = withDefaults(
  defineProps<{
    a: string
    b: string
    lang: string
    mode?: 'split' | 'unified'
    stripComments?: boolean // 比对口径：过滤注释
    ignoreWs?: boolean // 比对口径：忽略空白（Python 缩进即语法，组件内强制不忽略）
    height?: string // 结果区高度（CSS 值）
    minHeight?: string // 结果区最小高度（CSS 值）
    collapse?: boolean // 相同段落折叠（长代码只展开差异段附近）；归一后零差异的场景关掉、整篇并排可见
  }>(),
  { mode: 'split', stripComments: false, ignoreWs: false, height: 'calc(100vh - 260px)', minHeight: '380px', collapse: true },
)

const rootEl = ref<HTMLDivElement>()

// 视图实例用 import type 持有类型（纯类型引用不产生静态 import，懒加载分包不受影响）
let splitView: import('@codemirror/merge').MergeView | null = null
let unifiedView: import('codemirror').EditorView | null = null
let built = false
let seq = 0 // 构建序号：并发重建只认最后一次（chunk 加载期间又变了就丢弃过期那次）

// 语言包懒加载（与 CodeEditor.vue 同款：C 与 C++ 共用 cpp 高亮）
async function langExt(language: string) {
  if (language === 'python3') {
    const { python } = await import('@codemirror/lang-python')
    return python()
  }
  const { cpp } = await import('@codemirror/lang-cpp')
  return cpp()
}

function destroyViews() {
  splitView?.destroy()
  splitView = null
  unifiedView?.destroy()
  unifiedView = null
}

async function rebuild() {
  if (!rootEl.value) return
  const my = ++seq
  const ws = props.ignoreWs && props.lang !== 'python3'
  const strip = props.stripComments
  const textA = props.a
  const textB = props.b
  destroyViews()
  const [cm, state, vm, merge, language, searchZhMod, themeKit] = await Promise.all([
    import('codemirror'),
    import('@codemirror/state'),
    import('@codemirror/view'),
    import('@codemirror/merge'),
    langExt(props.lang),
    import('@/utils/cmSearchZh'), // 搜索面板中文化（默认面板英文裸样式；utils/cmSearchZh）
    import('@/utils/cmTheme'),
  ])
  if (my !== seq || !rootEl.value) return // chunk 加载期间组件已卸载 / 已被更新的一次构建取代
  // 主题与 CodeEditor 同款（结果区只读，字号字体固定 14/Consolas；明暗随站点主题，utils/cmTheme）
  const theme = themeKit.cmEditorTheme({
    host: rootEl.value,
    fontFamily: '"Consolas", Menlo, Monaco, monospace',
    fontSize: '14px',
    lineHeight: '1.6',
  })
  // 只读态同 CodeEditor：readOnly 挡编辑命令，editable:false 去光标，仍可选中复制
  const readOnly = [state.EditorState.readOnly.of(true), vm.EditorView.editable.of(false)]
  const diffConfig: import('@codemirror/merge').DiffConfig = {
    override: (ra, rb) => {
      const na = prepareForDiff(ra, props.lang, strip, ws)
      const nb = prepareForDiff(rb, props.lang, strip, ws)
      const raw = merge.presentableDiff(na, nb, { scanLimit: 500 })
      return mapNormalizedChanges(ra, rb, na, nb, raw).map(
        (c) => new merge.Change(c.fromA, c.toA, c.fromB, c.toB),
      )
    },
  }
  if (props.mode === 'split') {
    splitView = new merge.MergeView({
      a: { doc: textA, extensions: [cm.basicSetup, searchZhMod.searchZh(), language, theme, ...readOnly] },
      b: { doc: textB, extensions: [cm.basicSetup, searchZhMod.searchZh(), language, theme, ...readOnly] },
      gutter: true,
      highlightChanges: true,
      // 相同段落折叠：长代码只展开差异段附近（可关）
      ...(props.collapse ? { collapseUnchanged: { margin: 3, minSize: 4 } } : {}),
      diffConfig,
    })
    rootEl.value.replaceChildren(splitView.dom)
  } else {
    unifiedView = new cm.EditorView({
      doc: textB,
      extensions: [
        cm.basicSetup,
        searchZhMod.searchZh(),
        language,
        theme,
        ...readOnly,
        merge.unifiedMergeView({ original: textA, diffConfig }),
      ],
      parent: rootEl.value,
    })
  }
  built = true
}

defineExpose({ rebuild })

// 语言 / 模式 / 口径 / 折叠变化：已构建则即时重比（a / b 仍是当前值）
watch([() => props.lang, () => props.mode, () => props.stripComments, () => props.ignoreWs, () => props.collapse], () => {
  if (built) void nextTick().then(rebuild)
})

// 切主题：结果区整组重建（与选项变化走同一条 rebuild 路径）
const stopThemeWatch = watchTheme(() => {
  if (built) void nextTick().then(rebuild)
})

onMounted(() => {
  if (props.a.trim() && props.b.trim()) void rebuild()
})

onUnmounted(() => {
  stopThemeWatch()
  destroyViews()
})
</script>

<template>
  <!-- 高度链：容器定高 → mergeView 双编辑器铺满；上下模式为单 .cm-editor -->
  <div ref="rootEl" class="diff-view" :style="{ height, minHeight }"></div>
</template>

<style scoped>
.diff-view {
  border: 1px solid var(--el-border-color);
  border-radius: var(--el-border-radius-base);
  overflow: hidden;
}

.diff-view :deep(.cm-mergeView),
.diff-view :deep(.cm-mergeView-editor),
.diff-view :deep(.cm-editor) {
  height: 100%;
}

.diff-view :deep(.cm-editor.cm-focused) {
  outline: none;
}
</style>
