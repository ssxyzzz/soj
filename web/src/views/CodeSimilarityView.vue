<script setup lang="ts">
// 查重页（v0.104.12）。范围随入口变化，进度和结果各自有明确的失败与重试入口。
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'

import { simApi } from '@/api'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import SimNotice from '@/components/similarity/SimNotice.vue'
import SimResults from '@/components/similarity/SimResults.vue'
import { pushActive, useTopic } from '@/composables/useEventStream'
import { usePolling } from '@/composables/usePolling'
import type { SimResult, SimScopeInfo, SimScopeQuery, SimStatus, TaskPushEvent } from '@/types'

const route = useRoute()

// ---- 范围（只认作业 / 场次两种；其它参数形态一律当没带） ----
const scope = computed<SimScopeQuery | null>(() => {
  const kind = route.query.kind
  const id = Number(route.query.id)
  if (!Number.isInteger(id) || id <= 0) return null
  if (kind === 'assignment') return { kind, id }
  if (kind === 'round' && (route.query.round === 'contest' || route.query.round === 'exam')) {
    return { kind, round: route.query.round, id }
  }
  return null
})
const kindName = computed(() =>
  scope.value?.kind === 'assignment' ? '作业' : scope.value?.round === 'exam' ? '考试' : '比赛',
)
const scopePath = computed(() => {
  if (!scope.value) return ''
  return scope.value.kind === 'assignment'
    ? `/assignments/${scope.value.id}`
    : `/${scope.value.round}s/${scope.value.id}`
})

type PageState = SimStatus['state'] | 'loading' | 'reading' | 'expired' | 'resultError' | 'statusError'
const labels: Record<PageState, string> = {
  loading: '读取范围中',
  idle: '未扫描',
  running: '扫描中',
  reading: '读取结果中',
  done: '扫描完成',
  failed: '扫描失败',
  cancelled: '已取消',
  expired: '结果已过期',
  resultError: '结果读取失败',
  statusError: '进度读取失败',
}

const state = ref<PageState>('loading')
const scopeInfo = ref<SimScopeInfo | null>(null)
const scopeError = ref('')
const task = ref<SimStatus | null>(null)
const result = ref<SimResult | null>(null)
const starting = ref(false)
const cancelling = ref(false)
const threshold = ref(0.5)
const running = computed(() => state.value === 'running')
const busy = computed(() => starting.value || state.value === 'loading' || state.value === 'reading')
const ready = computed(() => !!scopeInfo.value && !scopeError.value)
const counts = computed(() => result.value?.stats ?? scopeInfo.value)
const changed = computed(() => {
  const info = scopeInfo.value
  const stats = result.value?.stats
  return (
    info?.cached && stats &&
    (info.students !== stats.students || info.problems !== stats.problems || info.submissions !== stats.submissions)
  )
})
const pct = computed(() => {
  const s = task.value
  return s?.total ? Math.min(100, Math.round(((s.done ?? 0) / s.total) * 100)) : 0
})
const noSubmissions = computed(() => !scopeInfo.value?.submissions && state.value === 'idle')

// 同一路由切换作业时，丢弃上一范围仍在途的请求。一次只读一份快照或结果。
let generation = 0
let checking = false
let pollFails = 0
let lastCheck = 0

async function loadResult(min = threshold.value) {
  if (!scope.value || state.value === 'reading') return
  const id = generation
  threshold.value = min
  state.value = 'reading'
  try {
    const data = await simApi.result(scope.value, min)
    if (id !== generation) return
    result.value = data
    state.value = 'done'
  } catch (e) {
    if (id !== generation) return
    result.value = null
    const code = (e as { response?: { status?: number } }).response?.status
    state.value = code === 404 ? 'expired' : 'resultError'
  }
}

async function checkStatus() {
  if (!scope.value || checking) return
  const id = generation
  checking = true
  lastCheck = Date.now()
  try {
    const s = await simApi.status(scope.value)
    if (id !== generation) return
    task.value = s
    pollFails = 0
    if (s.state === 'running') {
      if (!running.value) poll.restart()
      state.value = 'running'
      return
    }
    poll.stop()
    cancelling.value = false
    if (s.state === 'done') {
      // 接到新任务的结果后，入页时的实时摘要已过时，不再拿它判断旧缓存。
      if (running.value && scopeInfo.value) scopeInfo.value.cached = false
      await loadResult()
    } else {
      state.value = s.state === 'idle' && (running.value || scopeInfo.value?.cached) ? 'expired' : s.state
    }
  } catch {
    if (id !== generation || (running.value && ++pollFails < 5)) return
    poll.stop()
    state.value = 'statusError'
    cancelling.value = false
  } finally {
    if (id === generation) checking = false
  }
}

// SSE 触发快照，推送在线且刚读过状态时让位。漏掉终态信号仍有轮询兜底。
const poll = usePolling(async () => {
  if (pushActive.value && Date.now() - lastCheck < 4000) return
  await checkStatus()
}, 2000, { background: true })

useTopic('task', (raw) => {
  const ev = raw as unknown as TaskPushEvent
  if (ev.job !== 'similarity' || !running.value) return
  if (ev.state !== 'running' || Date.now() - lastCheck >= 500) void checkStatus()
})

async function init() {
  const id = ++generation
  poll.stop()
  checking = false
  starting.value = false
  cancelling.value = false
  scopeInfo.value = null
  result.value = null
  task.value = null
  state.value = 'loading'
  threshold.value = 0.5
  scopeError.value = ''
  if (!scope.value) return
  try {
    const info = await simApi.scope(scope.value)
    if (id !== generation) return
    scopeInfo.value = info
    await checkStatus()
  } catch (e) {
    const err = e as { response?: { data?: { message?: string } } }
    if (id === generation) scopeError.value = err.response?.data?.message || '读取扫描范围失败'
  }
}

watch(scope, (_, __, onCleanup) => {
  onCleanup(() => {
    generation++
    poll.stop()
  })
  void init()
}, { immediate: true })

async function startScan() {
  if (!scope.value || busy.value || running.value || noSubmissions.value) return
  const id = generation
  starting.value = true
  try {
    await simApi.scan(scope.value, 0.3)
    if (id !== generation) return
    result.value = null
    task.value = null
    pollFails = 0
    state.value = 'running'
    poll.restart()
    // 微型作业可能在 POST 返回之前就已发出完成事件。
    await checkStatus()
  } catch {
    // 启动请求的 403 / 409 由拦截器提示，保留原结果。
  } finally {
    if (id === generation) starting.value = false
  }
}

async function cancelScan() {
  if (!scope.value || cancelling.value || !running.value) return
  const id = generation
  cancelling.value = true
  try {
    await simApi.cancel(scope.value)
    if (id === generation && running.value) await checkStatus()
  } catch {
    if (id === generation) cancelling.value = false
  }
}
</script>

<template>
  <PageShell class="similarity" :hide-aside="!ready">
    <template #standalone>
      <div class="page-head">
        <div class="kicker">CODE SIMILARITY</div>
        <h1 class="page-title">
          代码查重
          <small v-if="scopeInfo" class="scope-name">
            <router-link :to="scopePath" :aria-label="`返回${kindName}「${scopeInfo.title}」`">
              {{ kindName }} · {{ scopeInfo.title }}
            </router-link>
          </small>
        </h1>
      </div>
    </template>

    <el-card v-if="!scope" shadow="never">
      <SimNotice title="请选择扫描范围">
        从作业、比赛或考试详情页的管理卡进入代码查重。
        <template #action>
          <router-link to="/classes">查看班级</router-link>
          <router-link to="/contests" class="ml8">查看比赛</router-link>
        </template>
      </SimNotice>
    </el-card>
    <el-card v-else-if="scopeError" shadow="never">
      <SimNotice error title="无法读取扫描范围">
        {{ scopeError }}
        <template #action><el-button link type="primary" @click="init">重试</el-button></template>
      </SimNotice>
    </el-card>

    <el-card v-else shadow="never" class="result-card">
      <template #header>
        <div class="head">
          <span>扫描范围</span>
          <span class="scan-state" :class="state" role="status">{{ labels[state] }}</span>
        </div>
      </template>
      <template v-if="counts">
        <div class="metrics">
          <div><b>{{ counts.students }}</b>提交学生</div>
          <div><b>{{ counts.problems }}</b>涉及题目</div>
          <div><b>{{ counts.submissions }}</b>提交次数</div>
          <div v-if="result"><b>{{ result.stats.comparable }}</b>可比代码</div>
        </div>
        <p v-if="changed" class="snapshot-note dim">显示的是上次扫描时的数据，当前范围已有变化，请重新扫描。</p>
      </template>

      <SimResults
        v-if="result"
        :scope="scope"
        :result="result"
        :loading="state === 'reading'"
        @filter="loadResult"
      />
      <el-skeleton v-else-if="state === 'loading' || state === 'reading'" :rows="2" animated />
      <div v-else-if="running" class="progress-row">
        <div class="head">
          <span>{{ task?.phase === 'scan' ? '正在分析代码' : '正在读取提交' }}</span>
          <span v-if="task?.total" class="dim">{{ task.done }} / {{ task.total }}</span>
        </div>
        <el-progress :percentage="pct" :stroke-width="8" :indeterminate="!task?.total" :show-text="!!task?.total" />
      </div>
      <SimNotice v-else-if="state === 'statusError'" error title="无法获取扫描进度">
        扫描可能仍在进行，请重新获取进度。
        <template #action><el-button link type="primary" @click="init">重新获取进度</el-button></template>
      </SimNotice>
      <SimNotice v-else-if="state === 'resultError'" error title="无法读取本次结果">
        可以直接重试读取，无需重新扫描。
        <template #action><el-button link type="primary" @click="loadResult()">重新读取结果</el-button></template>
      </SimNotice>
      <SimNotice v-else-if="state === 'expired'" title="上次扫描结果已过期">请重新扫描以查看最新结果。</SimNotice>
      <SimNotice v-else-if="state === 'failed'" error title="本次扫描失败">{{ task?.error || '请稍后重新扫描。' }}</SimNotice>
      <SimNotice v-else-if="state === 'cancelled'" title="已取消本次扫描">需要时可以重新扫描。</SimNotice>
      <SimNotice v-else-if="noSubmissions" title="暂无符合条件的提交">
        有学生提交代码并完成判题后，可刷新范围再扫描。
        <template #action><el-button link type="primary" @click="init">刷新范围</el-button></template>
      </SimNotice>
      <SimNotice v-else-if="counts?.students === 1" title="目前只有 1 名学生提交">
        暂时无法进行学生间比对。现在扫描，仍可查看这名学生的 AI 代写线索。
      </SimNotice>
      <SimNotice v-else title="准备扫描">
        每人每题选取一份代表提交，扫描后可查看相似组和 AI 代写线索。
      </SimNotice>
    </el-card>

    <template #aside>
      <RailCard ov="管理" title="查重管理" class="aside-card scan-admin">
        <div class="entry-actions">
          <el-button v-if="running" :loading="cancelling" @click="cancelScan">
            {{ cancelling ? '正在取消' : '取消扫描' }}
          </el-button>
          <el-button
            v-else
            :type="state === 'idle' || state === 'failed' || state === 'cancelled' ? 'primary' : 'default'"
            :loading="starting"
            :disabled="busy || noSubmissions || state === 'statusError'"
            @click="startScan"
          >
            {{ state === 'idle' || state === 'loading' ? '开始扫描' : '重新扫描' }}
          </el-button>
        </div>
      </RailCard>

      <RailCard ov="说明" title="扫描规则" class="aside-card rules">
        <details>
          <summary>选取哪些提交</summary>
          <p v-if="scope?.kind === 'assignment'">取本班成员在作业各题上的已公开提交。</p>
          <p v-else>取本场{{ kindName }}的提交，包含尚未公开的提交。</p>
          <p>每人每题选最早通过的一份，未通过则选最后一次。尚未判完、已取消评测或取消成绩的提交不参与。</p>
        </details>
        <details>
          <summary>哪些代码可以比对</summary>
          <p>同一道题至少需要两名学生的代码。C 和 C++ 可以互比，Python 单独比较。归一后不足 40 个词法单元的代码跳过相似度比对。</p>
        </details>
        <details>
          <summary>如何解读结果</summary>
          <p>相似度是较短代码中被相同片段覆盖的比例。比对时忽略注释和空白，并统一变量名。请结合题意与课堂模板复核。</p>
          <p>AI 代写线索仅供人工复核，系统不会自动处罚或向学生显示标记。</p>
          <p>比对在站内完成，结果最多保留 30 分钟。调整最低相似度仅筛选已有结果。</p>
        </details>
      </RailCard>
    </template>
  </PageShell>
</template>

<style scoped>
.page-title .scope-name {
  overflow-wrap: anywhere;
}

.scope-name a {
  color: var(--soj-ink-2);
  text-decoration: none;
}

.scope-name a:hover {
  color: var(--soj-blue-deep);
  text-decoration: underline;
}

.scan-state {
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-6);
  color: var(--soj-ink-2);
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-medium);
}

.scan-state::before {
  content: '';
  width: 6px;
  height: 6px;
  background: currentColor;
  border-radius: 50%;
}

.scan-state.done {
  color: var(--soj-success-deep);
}

.scan-state.running {
  color: var(--soj-blue-deep);
}

.scan-state.failed,
.scan-state.statusError,
.scan-state.resultError {
  color: var(--soj-danger-deep);
}

.metrics {
  display: flex;
  margin: var(--soj-sp-4) 0 var(--soj-sp-20);
  text-align: center;
  color: var(--soj-ink-2);
  font-size: var(--soj-fs-13);
}

.metrics > div {
  flex: 1;
}

.metrics > div + div {
  border-left: 1px solid var(--soj-line);
}

.metrics b {
  display: block;
  font-size: var(--soj-fs-22);
  font-weight: var(--soj-fw-heavy);
  font-variant-numeric: tabular-nums;
  color: var(--soj-heading);
  line-height: 1.35;
  margin-bottom: var(--soj-sp-4);
}

.snapshot-note {
  font-size: var(--soj-fs-13);
  margin: 0 0 var(--soj-sp-12);
}

.progress-row {
  border-top: 1px solid var(--soj-line);
  padding-top: var(--soj-sp-16);
  font-size: var(--soj-fs-14);
}

.progress-row .head {
  margin-bottom: var(--soj-sp-10);
}

.scan-admin {
  order: -1;
}

.rules {
  font-size: var(--soj-fs-14);
}

.rules details + details {
  border-top: 1px solid var(--soj-line);
}

.rules summary {
  display: flex;
  align-items: center;
  justify-content: space-between;
  list-style: none;
  cursor: pointer;
  padding: var(--soj-sp-10) 0;
}

.rules summary::after {
  content: '';
  width: 6px;
  height: 6px;
  border: solid var(--soj-ink-2);
  border-width: 0 1px 1px 0;
  margin-right: var(--soj-sp-4);
  transform: rotate(-45deg);
}

.rules details[open] summary::after {
  transform: rotate(45deg);
}

.rules summary:hover {
  color: var(--soj-blue-deep);
}

.rules p {
  margin: 0 0 var(--soj-sp-10);
  line-height: 1.75;
  color: var(--soj-ink-2);
}

@media (max-width: 992px) {
  /* 仅查重页把管理操作移到结果上方，规则仍在末尾。沿用同一个按钮和焦点。 */
  .similarity :deep(.side-col) {
    display: contents;
  }

  .scan-admin {
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
  }

  /* 窄屏管理卡改成单行，标题与操作垂直居中。 */
  .scan-admin :deep(.el-card__header) {
    padding-block: 0;
    padding-right: 0;
  }

  .scan-admin :deep(.el-card__body) {
    flex: none;
    padding-block: var(--soj-sp-12);
  }

  .scan-admin :deep(.rail-ov) {
    display: none;
  }

  .rules.aside-card {
    margin-top: 0;
  }
}

@media (max-width: 480px) {
  .metrics {
    font-size: var(--soj-fs-12);
  }
}
</style>
