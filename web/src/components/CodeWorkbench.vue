<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'

import CodeEditor from '@/components/CodeEditor.vue'
import ProblemStatement from '@/components/problem/ProblemStatement.vue'
import SelfTestPanel from '@/components/SelfTestPanel.vue'
import EditorSettings from '@/components/EditorSettings.vue'
import { useCodeDraft } from '@/composables/useCodeDraft'
import { useListener } from '@/composables/useWindowListener'
import { useUserStore } from '@/stores/user'
import { autocompleteOn, defaultCodeFormat, languageOptions } from '@/utils/code'
import { parseIOSamples } from '@/utils/md'
import type { ProblemDetail } from '@/types'

// 在线编程（v0.4.6 右列入口）：全屏覆盖层，左侧题面（ProblemStatement 与详情页主列同卡复用）、
// 右侧代码，中间分隔条可拖动调整两栏宽度；提交动作由父组件接手。
const props = defineProps<{
  modelValue: boolean
  title: string
  draftScope: string
  hideFavorite?: boolean
  problem: ProblemDetail // 左栏题面与详情页主列同卡渲染（含标题/限制/文件 IO 提示）
  fileIo?: boolean // 本场启用文件 IO 时左栏与主列同款提示
  disabled?: boolean
  disabledReason?: string
  initialCode?: string // 函数题学生模板（v0.9.1）：打开时预填，优先于个人默认模板
  langOnly?: string | string[] // 语言锁（函数题 = 'cpp'；交互题 = ['cpp','c']）
  submitting?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'submit', lang: string, code: string): void
  (e: 'favorite', id: number, value: boolean): void
}>()

// 语言候选：无锁 = 全量；有锁 = 锁定的那几种（函数题 cpp / 交互题 cpp+c）
const allowedLangs = computed(() => {
  const lock = props.langOnly
  if (!lock) return languageOptions
  const list = Array.isArray(lock) ? lock : [lock]
  return languageOptions.filter((o) => list.includes(o.value))
})
const userStore = useUserStore()
const { code, lang, changeLang, key } = useCodeDraft(
  () => props.modelValue,
  () => props.draftScope + ':' + props.problem.id,
  () => allowedLangs.value.map(o => o.value),
  () => props.initialCode,
)
const editor = ref<InstanceType<typeof CodeEditor>>()
const narrow = ref(false)
const tab = ref<'statement' | 'code'>('statement')
const right = ref<HTMLElement>()
const manualHeight = ref<number>()
const workbench = ref<HTMLElement>()
const formatting = ref(false)
let formatter: Worker | undefined
let formatTimer: ReturnType<typeof setTimeout> | undefined

function stopFormat() {
  clearTimeout(formatTimer)
  formatter?.terminate()
  formatter = undefined
  formatting.value = false
}

function alignCode() {
  if (!code.value.trim() || formatting.value) return
  const source = code.value
  const language = lang.value
  const target = key.value
  function fail(reason: string) {
    stopFormat()
    ElMessage.warning(reason.slice(0, 260))
  }
  try {
    formatting.value = true
    const worker = language === 'python3'
      ? new Worker(new URL('../workers/formatPython.ts', import.meta.url), { type: 'module' })
      : new Worker(new URL('../workers/formatCpp.ts', import.meta.url), { type: 'module' })
    formatter = worker
    worker.onmessage = ({ data }) => {
      if (formatter !== worker) return
      stopFormat()
      if (target !== key.value || lang.value !== language || source !== code.value) {
        ElMessage.info('内容已变化，请重新对齐')
        return
      }
      if (data.error || typeof data.code !== 'string' || !data.code.trim()) {
        fail(data.error || '无法对齐，已保留原代码')
        return
      }
      if (data.code === source) ElMessage.info('代码已对齐')
      else editor.value?.applyFormat(data.code)
    }
    worker.onerror = () => { if (worker === formatter) fail('格式化工具加载失败，请重试') }
    formatTimer = setTimeout(() => fail('格式化超时，已保留原代码'), 15000)
    worker.postMessage({ source, lang: language, prefs: { ...(userStore.prefs.codeFormat ?? defaultCodeFormat) } })
  } catch {
    fail('当前浏览器无法启动格式化工具')
  }
}

const leftPct = ref(46)
// v3 wb-title：题号 mono 前缀与题名分色（'#1003 三个数的和' → mono #1003 + 藏蓝题名）
const titleId = computed(() => `#${props.problem.id}`)
const titleText = computed(() => props.title.replace(/^#\d+\s*/, ''))
const divider = ref<HTMLElement>()
const acOn = computed(() => autocompleteOn())
const codeFont = computed(() => userStore.prefs.codeFont || 'Consolas')
const codeFontSize = computed(() => userStore.prefs.codeFontSize || 14)

// 自测只用于符合条件的标准输入输出题，面板在编辑器下方。
const selfTestOpen = ref(false)
const selfTestEligible = computed(() => props.problem.challenge?.eligible ?? false)
// 一键填充样例的数据源：题面 ```inputN/```outputN 围栏解析（utils/md）
const ioSamples = computed(() => parseIOSamples(props.problem.description ?? ''))

// 软键盘可能仅压缩可见视口。保留用户拖动值，由 CSS 在显示时限制高度。
watch(workbench, (el, _, cleanup) => {
  const vv = window.visualViewport
  if (!el) return
  const measure = () => { narrow.value = el.clientWidth <= 768 }
  const widthObserver = new ResizeObserver(measure)
  widthObserver.observe(el)
  measure()
  cleanup(() => widthObserver.disconnect())
  if (!vv) return
  function resize() {
    if (vv && el) {
      el.style.height = vv.height + 'px'
      el.style.top = vv.offsetTop + 'px'
    }
  }
  resize()
  vv.addEventListener('resize', resize)
  vv.addEventListener('scroll', resize)
  cleanup(() => {
    vv.removeEventListener('resize', resize)
    vv.removeEventListener('scroll', resize)
  })
})

watch(() => props.modelValue, (open) => {
  document.documentElement.style.overflow = open ? 'hidden' : ''
  if (!open) {
    stopFormat()
    selfTestOpen.value = false
  }
  tab.value = 'statement'
  manualHeight.value = undefined
})
watch(key, () => {
  stopFormat()
  selfTestOpen.value = false
  tab.value = 'statement'
  manualHeight.value = undefined
})
watch(narrow, () => { tab.value = 'statement' })

function adjustTest(px: number) {
  if (right.value) manualHeight.value = Math.min(right.value.clientHeight * 0.7, Math.max(120, px))
}
function resizeTest(e: PointerEvent) {
  const handle = e.currentTarget as HTMLElement
  if (!handle.hasPointerCapture(e.pointerId) || !right.value) return
  adjustTest(right.value.getBoundingClientRect().bottom - e.clientY)
}
function nudgeTest(e: KeyboardEvent, amount: number) {
  const box = (e.currentTarget as HTMLElement).parentElement
  if (box) adjustTest(box.clientHeight + amount)
}

function doSubmit() {
  if (props.disabled) return
  if (!code.value.trim()) {
    ElMessage.warning('代码不能为空')
    return
  }
  emit('submit', lang.value, code.value)
}

// ---- 拖动分栏：以容器百分比记录左栏宽度，夹在 15%~85%；监听走 useListener（v0.64 病根②收口） ----
// v0.65 合帧：mousemove 只记坐标，rAF 内一次 gBCR 读 + leftPct 写（逐事件强制布局读根除）
let dragging = false
let containerEl: HTMLElement | null = null
let dragStops: (() => void)[] = []
let dragRaf = 0
let dragPendX = 0

function onDragStart(e: MouseEvent) {
  dragging = true
  containerEl = divider.value?.parentElement ?? null
  dragStops = [
    useListener(document, 'mousemove', onDragMove),
    useListener(document, 'mouseup', onDragEnd),
  ]
  e.preventDefault()
}

function onDragMove(e: MouseEvent) {
  if (!dragging || !containerEl) return
  dragPendX = e.clientX
  if (!dragRaf) dragRaf = requestAnimationFrame(applyDragMove)
}

function applyDragMove() {
  dragRaf = 0
  if (!dragging || !containerEl) return
  const rect = containerEl.getBoundingClientRect()
  const pct = ((dragPendX - rect.left) / rect.width) * 100
  leftPct.value = Math.min(85, Math.max(15, pct))
}

function onDragEnd() {
  if (dragRaf) {
    cancelAnimationFrame(dragRaf)
    dragRaf = 0
  }
  dragging = false
  dragStops.forEach((s) => s())
  dragStops = []
}

// 全屏退出只走「退出全屏」按钮（v0.76.1 用户拍板）：不再监听 Esc——编辑器里写代码
// 时 Esc 误触（如清输入框/关候选）直接把整个全屏工作台拍没，代码上下文全丢
onBeforeUnmount(() => {
  onDragEnd()
  stopFormat()
  // 全屏开着时卸载（如切路由）：滚动锁兜底恢复，避免底层页面被永久锁死
  document.documentElement.style.overflow = ''
})
</script>

<template>
  <teleport to="body">
    <div v-if="modelValue" ref="workbench" class="workbench" :class="{ narrow, 'show-code': tab === 'code' }">
      <header class="wb-header">
        <span class="wb-title"><span class="mono wb-no">{{ titleId }}</span> {{ titleText }}</span>
        <div v-if="narrow" class="wb-tabs">
          <button :aria-pressed="tab === 'statement'" @click="tab = 'statement'">题面</button>
          <button :aria-pressed="tab === 'code'" @click="tab = 'code'">代码</button>
        </div>
        <div v-show="!narrow || tab === 'code'" class="wb-actions">
          <el-select class="wb-lang" :model-value="lang" aria-label="编程语言" @change="changeLang">
            <el-option v-for="o in allowedLangs" :key="o.value" :value="o.value" :label="o.label" />
          </el-select>
          <el-button :loading="formatting" :disabled="!code.trim()" @click="alignCode">自动对齐</el-button>
          <EditorSettings :python="lang === 'python3'" />
          <template v-if="!narrow">
            <el-button v-if="selfTestEligible" :type="selfTestOpen ? 'primary' : 'default'" @click="selfTestOpen = !selfTestOpen">
              {{ selfTestOpen ? '收起自测' : '自测' }}
            </el-button>
            <el-button type="primary" :disabled="disabled" :loading="submitting" @click="doSubmit">提交</el-button>
          </template>
        </div>
        <el-button class="wb-exit" @click="emit('update:modelValue', false)">{{ narrow ? '退出' : '退出全屏' }}</el-button>
      </header>
      <div v-if="disabledReason" class="wb-disabled">{{ disabledReason }}</div>
      <div class="wb-body">
        <section v-show="!narrow || tab === 'statement'" class="wb-left" :style="{ width: narrow ? '100%' : leftPct + '%' }">
          <ProblemStatement :problem="problem" :file-io="fileIo" :hide-favorite="hideFavorite" @favorite="(id, v) => emit('favorite', id, v)" />
        </section>
        <div v-if="!narrow" ref="divider" class="wb-divider" @mousedown="onDragStart" title="拖动调整分栏" />
        <section v-show="!narrow || tab === 'code'" class="wb-right">
          <div ref="right" class="wb-right-col">
            <CodeEditor
              :key="key" ref="editor"
              v-model="code"
              class="wb-editor"
              :language="lang"
              :autocomplete="acOn"
              :font-size="codeFontSize"
              :font-family="codeFont"
              :wrap="userStore.prefs.codeWrap"
              :tab-indent="true"
              height="100%"
              placeholder="在此编写或粘贴你的代码"
            />
            <div
              v-if="selfTestEligible" v-show="selfTestOpen"
              class="wb-selftest"
              :style="manualHeight == null ? undefined : { height: manualHeight + 'px', maxHeight: '70%' }"
            >
              <div
                class="test-divider" role="separator" tabindex="0" aria-orientation="horizontal"
                aria-label="调整自测面板高度" title="上下拖动调整高度，双击恢复自动高度"
                @pointerdown="($event.currentTarget as HTMLElement).setPointerCapture($event.pointerId)"
                @pointermove="resizeTest" @dblclick="manualHeight = undefined"
                @keydown.up.prevent="nudgeTest($event, 20)" @keydown.down.prevent="nudgeTest($event, -20)"
                @keydown.enter.prevent="manualHeight = undefined"
              />
              <SelfTestPanel
                :key="key" class="test-scroll"
                :problem-id="problem.id" :language="lang" :code="code" :samples="ioSamples"
              />
            </div>
          </div>
          <div v-if="narrow" class="wb-mobile-actions">
            <el-button v-if="selfTestEligible" @click="selfTestOpen = !selfTestOpen">{{ selfTestOpen ? '收起自测' : '自测' }}</el-button>
            <el-button type="primary" :disabled="disabled" :loading="submitting" @click="doSubmit">提交</el-button>
          </div>
        </section>
      </div>
    </div>
  </teleport>
</template>

<style scoped>
.workbench {
  position: fixed;
  inset: 0;
  z-index: 2000;
  background: var(--soj-bg-bottom);
  display: flex;
  flex-direction: column;
}

/* v3 wb-header：56 定高毛玻璃（bg-top .9 + blur12） */
.wb-header {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-14);
  height: 56px;
  padding: 0 var(--soj-sp-20);
  background: color-mix(in srgb, var(--soj-bg-top) 90%, transparent);
  -webkit-backdrop-filter: blur(12px);
  backdrop-filter: blur(12px);
  border-bottom: 1px solid var(--soj-line);
  flex: none;
}

.wb-title {
  font-weight: var(--soj-fw-heavy);
  color: var(--soj-heading);
  font-size: var(--soj-fs-body);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wb-title .wb-no {
  color: var(--soj-blue);
}

.wb-lang { width: 130px; }
.wb-actions {
  margin-left: auto;
  display: flex;
  gap: var(--soj-sp-8);
  flex: none;
}

/* 顶部语言选择和操作按钮等高。 */
.wb-actions .el-button, .wb-exit {
  height: 40px;
  margin-left: 0;
}

.wb-disabled {
  padding: var(--soj-sp-8) var(--soj-sp-20);
  background: var(--el-color-warning-light-9);
  color: var(--el-color-warning);
  flex: none;
}

.wb-body {
  flex: 1;
  display: flex;
  min-height: 0;
}

.wb-left {
  overflow: auto;
  padding: var(--soj-sp-20) var(--soj-sp-24);
  overflow-wrap: anywhere;
  min-width: 0;
}

.wb-divider {
  flex: none;
  width: 6px;
  cursor: col-resize;
  background: var(--el-fill-color);
  transition: background 0.2s;
}

.wb-divider:hover {
  background: var(--el-color-primary-light-5);
}

.wb-right {
  flex: 1;
  min-width: 0;
  display: flex;
}

.wb-right-col {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-height: 0;
}
.wb-editor {
  flex: 1;
  min-height: 0;
}
.wb-selftest {
  display: flex;
  flex-direction: column;
  flex: none;
  max-height: min(40vh, 70%);
}
.test-scroll {
  flex: 1 1 auto;
  overflow: auto;
  overscroll-behavior: contain;
  min-height: 0;
}
.test-divider {
  cursor: row-resize;
  flex: 0 0 12px;
  display: grid;
  place-items: center;
  touch-action: none;
}
.test-divider::before {
  content: '';
  width: 48px;
  height: 4px;
  border-radius: var(--soj-radius-pill);
  background: var(--soj-line-2);
}
.test-divider:hover::before { background: var(--soj-blue); }
.wb-tabs {
  display: flex;
  padding: var(--soj-sp-2);
  background: var(--soj-surface-3);
  border-radius: var(--el-border-radius-base);
}
.wb-tabs button {
  background: transparent;
  border: 0;
  color: var(--soj-ink-2);
  font: inherit;
  font-size: var(--soj-fs-14);
  padding: var(--soj-sp-8) var(--soj-sp-12);
  white-space: nowrap;
  border-radius: var(--el-border-radius-base);
}
.wb-tabs [aria-pressed=true] { background: var(--soj-blue); color: var(--soj-white); }
.wb-mobile-actions {
  display: flex;
  justify-content: flex-end;
  gap: var(--soj-sp-8);
  padding: var(--soj-sp-6) 0 max(var(--soj-sp-6), env(safe-area-inset-bottom));
}
.narrow .wb-header {
  height: auto;
  flex-wrap: wrap;
  gap: var(--soj-sp-6) var(--soj-sp-8);
  padding: var(--soj-sp-6) var(--soj-sp-10);
}
.narrow .wb-title { flex: 1; min-width: 0; }
.narrow .wb-actions { order: 4; width: 100%; }
.narrow .wb-actions .el-button { padding-inline: var(--soj-sp-12); }
.narrow .wb-exit { padding-inline: var(--soj-sp-12); }
.narrow .wb-lang { flex: 1; min-width: 0; }
.narrow .wb-right { display: flex; flex-direction: column; padding: var(--soj-sp-6) var(--soj-sp-8) 0; }
.narrow .wb-left { padding: var(--soj-sp-12); }
.narrow .test-divider { flex-basis: 18px; }
.wb-mobile-actions .el-button { flex: 1; margin: 0; height: 40px; }
@media (max-height: 420px) {
  .narrow.show-code .wb-header { padding-block: var(--soj-sp-4); }
  .narrow .wb-actions .el-button, .wb-mobile-actions .el-button { height: 32px; }
  .narrow .wb-mobile-actions { padding-block: var(--soj-sp-2); }
}
</style>
