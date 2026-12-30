<script setup lang="ts">
// 挑战模式（v0.23）：限时手速 PK 全屏页。
//   - 计时权威在服务端：deadline 由 start/resume 下发，本地倒计时纯展示；
//   - 编辑器空白起跑：不恢复在线编程草稿；自动保存仅限本会话（刷新恢复 running 会话用）；
//   - 防复制粘贴只拦不罚：paste/拖放/右键/选中文本四件套，undo/redo 放开；
//   - 打字流水：每秒相对快照（增删字符数）随递交上传，仅作服务端事后审计留存；
//   - 自测可用且计时照走（策略张力）。
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { playPerfect } from '@/utils/gameSounds'

import PageCrumbs from '@/components/PageCrumbs.vue'
import { useProblemContext } from '@/composables/useProblemContext'
import CodeEditor from '@/components/CodeEditor.vue'
import ProblemStatement from '@/components/problem/ProblemStatement.vue'
import SelfTestPanel from '@/components/SelfTestPanel.vue'
import { challengeApi, problemApi, raceApi, submissionApi } from '@/api'
import { usePolling } from '@/composables/usePolling'
import { pushActive, useTopic } from '@/composables/useEventStream'
import { isQueueStatus } from '@/utils/format'
import { autocompleteOn } from '@/utils/code'
import { parseIOSamples } from '@/utils/md'
import { useIslandTheme } from '@/utils/theme'
import type { ClassRaceView, ProblemDetail, RacePushEvent, SubPushEvent } from '@/types'

const route = useRoute()
const router = useRouter()
const pid = Number(route.params.id)
const context = useProblemContext()

// 恒白岛（v0.102）：挑战 / 课堂 PK 作答页不参与深色，根节点自带 data-theme（取站点色相、恒为明色），
// 页内的卡片 / 题面 / 编辑器 / 自测面板随之保持浅色
const islandTheme = useIslandTheme()

// ---------- 页面状态机：loading / idle / countdown / running / success / fail ----------
type Phase = 'loading' | 'idle' | 'countdown' | 'running' | 'success' | 'fail'
const phase = ref<Phase>('loading')
const problem = ref<ProblemDetail | null>(null)
const challengeSec = ref(0)
const challengeId = ref(0)
const startMs = ref(0)
const deadlineMs = ref(0)
const nowTick = ref(Date.now())
const lastFailMsg = ref('')

// ---------- 编辑器 ----------
const language = ref('cpp')
const code = ref('')
// 自动补全与提交弹窗/在线编程同口径（utils/code.ts：等级 ≥ 门槛且用户已显式开启，
// 默认关）——挑战模式此前漏接闸门恒开，v0.57 补账。
const acOn = computed(() => autocompleteOn())

// ---------- 递交与轮询 ----------
const submitting = ref(false)
const judging = ref(false)

// ---------- 自测（共用 SelfTestPanel；挑战中可用且计时照走） ----------
const selfTestOpen = ref(false)
// 一键填充样例的数据源：题面 ```inputN/```outputN 围栏解析（utils/md）
const ioSamples = computed(() => parseIOSamples(problem.value?.description ?? ''))

// ---------- 课堂 PK（v0.42）：?race= 场次横幅——上榜线（race 截止）+ 即时名次 ----------
// 参赛链路与普通挑战完全同构（提交自动挂 raceId），这里只做展示层：名次 5s 轮询，
// 剩余时间锚在服务端下发的 remaining_ms 上（与主倒计时的时钟偏移处理同款）。
const raceInfo = ref<ClassRaceView | null>(null)
let raceAnchorAt = 0
// v0.65 轮询归一：usePolling（后台标签暂停、作用域卸载自清——原裸 setInterval 后台空转）；
// v0.98 双通道：SSE race 事件为主（本场次更新/结算即拉），5s 轮询兜底（pushActive 空转）
const racePoll = usePolling(
  async () => {
    if (pushActive.value) return // 推送在线：轮询拍空转让位
    if (!raceInfo.value || raceInfo.value.status !== 'running') return false
    try {
      raceInfo.value = await raceApi.byID(raceInfo.value.id)
      raceAnchorAt = Date.now()
    } catch {
      /* 网络抖动保旧值，续拍 */
    }
  },
  5000,
)

async function refreshRace() {
  if (!raceInfo.value) return
  try {
    raceInfo.value = await raceApi.byID(raceInfo.value.id)
    raceAnchorAt = Date.now()
  } catch {
    /* 网络抖动保旧值 */
  }
}

useTopic('race', (raw) => {
  const ev = raw as unknown as RacePushEvent
  if (raceInfo.value && ev.race_id === raceInfo.value.id) void refreshRace()
})

watch(pushActive, (on) => {
  if (!on && raceInfo.value?.status === 'running') racePoll.restart()
})

function startRacePoll() {
  racePoll.restart()
}

const raceRemainMs = computed(() => {
  const r = raceInfo.value
  if (!r || r.status !== 'running') return 0
  const base = r.remaining_ms ?? Math.max(0, r.deadline_at - Date.now())
  // nowTick 每 250ms 同步 Date.now()（真实时钟），与 raceAnchorAt 同基可直减
  return raceAnchorAt ? Math.max(0, base - (nowTick.value - raceAnchorAt)) : base
})
const raceRemainText = computed(() => {
  const total = Math.ceil(raceRemainMs.value / 1000)
  return `${String(Math.floor(total / 60)).padStart(2, '0')}:${String(total % 60).padStart(2, '0')}`
})

async function loadRace() {
  if (context.origin.value?.kind === 'pk') return
  const rid = Number(route.query.race)
  if (!rid) return
  try {
    raceInfo.value = await raceApi.byID(rid)
    raceAnchorAt = Date.now()
    startRacePoll()
  } catch {
    /* 非成员/场次不存在：横幅不显示，挑战照常 */
  }
}

function stopRacePoll() {
  racePoll.stop()
}

const LANGS = [
  { value: 'cpp', label: 'C++ 14' },
  { value: 'c', label: 'C (gcc)' },
  { value: 'python3', label: 'Python 3' },
]

// ---------- 倒计时 ----------
const remainingMs = computed(() => Math.max(0, deadlineMs.value - nowTick.value))
const remainText = computed(() => {
  const total = Math.ceil(remainingMs.value / 1000)
  const m = Math.floor(total / 60)
  const s = total % 60
  return `${m}:${s < 10 ? '0' : ''}${s}`
})
const urgent = computed(() => remainingMs.value <= 10_000 && phase.value === 'running')

let tickTimer: number | null = null
function startTick() {
  stopTick()
  tickTimer = window.setInterval(() => {
    nowTick.value = Date.now()
    if (phase.value === 'running' && remainingMs.value <= 0) {
      // 本地先落败者相（服务端懒清扫为权威终态）
      finishFail('时间到！手速再快一点，下次挑战一定行。')
    }
  }, 250)
}
function stopTick() {
  if (tickTimer != null) {
    window.clearInterval(tickTimer)
    tickTimer = null
  }
}

// ---------- 打字流水（审计） ----------
const changelog = ref<{ ti: number; dc: string }[]>([])
let lastSnap = ''
let snapTimer: number | null = null
function startSnapshots() {
  stopSnapshots()
  lastSnap = code.value
  changelog.value = []
  snapTimer = window.setInterval(() => {
    if (phase.value !== 'running') return
    const cur = code.value
    if (cur === lastSnap) return
    // 公共前缀/后长度 → 单步增删字符数（紧凑审计口径：总量守恒可对账）
    let pre = 0
    const maxPre = Math.min(cur.length, lastSnap.length)
    while (pre < maxPre && cur[pre] === lastSnap[pre]) pre++
    let suf = 0
    const maxSuf = Math.min(cur.length, lastSnap.length) - pre
    while (suf < maxSuf && cur[cur.length - 1 - suf] === lastSnap[lastSnap.length - 1 - suf]) suf++
    const added = cur.length - pre - suf
    const removed = lastSnap.length - pre - suf
    changelog.value.push({ ti: Date.now() - startMs.value, dc: `+${added}/-${removed}` })
    lastSnap = cur
  }, 1000)
}
function stopSnapshots() {
  if (snapTimer != null) {
    window.clearInterval(snapTimer)
    snapTimer = null
  }
}

// ---------- 自动保存（仅本会话） ----------
const draftKey = computed(() => `soj-challenge-${pid}`)
let saveTimer: number | null = null
watch(code, () => {
  if (phase.value !== 'running') return
  if (saveTimer != null) window.clearTimeout(saveTimer)
  saveTimer = window.setTimeout(() => {
    try {
      localStorage.setItem(draftKey.value, code.value)
    } catch {
      /* 隐私模式等写入失败静默 */
    }
  }, 800)
})
function restoreDraft() {
  try {
    const d = localStorage.getItem(draftKey.value)
    if (d) code.value = d
  } catch {
    /* ignore */
  }
}
function clearDraft() {
  try {
    localStorage.removeItem(draftKey.value)
  } catch {
    /* ignore */
  }
}

// ---------- 流程 ----------
onMounted(async () => {
  try {
    const [p, st] = await Promise.all([context.read(pid), challengeApi.status(pid), loadRace()])
    if (!p) return
    if (context.parent.value?.race) {
      raceInfo.value = context.parent.value.race
      raceAnchorAt = Date.now()
      startRacePoll()
    }
    problem.value = p
    challengeSec.value = p.challenge?.sec ?? 0
    const active = st.active as { id?: number; remaining_ms?: number; deadline_at?: number }
    if (active && active.id && (active.remaining_ms ?? 0) > 0) {
      // 恢复进行中的会话：跳过开场倒数，恢复草稿与流水起点
      challengeId.value = active.id
      deadlineMs.value = Date.now() + (active.remaining_ms ?? 0)
      startMs.value = Date.now() - (challengeSec.value * 1000 - (active.remaining_ms ?? 0))
      restoreDraft()
      phase.value = 'running'
      startTick()
      startSnapshots()
      ElMessage.warning('你有正在进行的挑战，已恢复倒计时')
    } else {
      phase.value = 'idle'
      if (st.last && (st.last.status === 'timeout' || st.last.status === 'quit')) {
        lastFailMsg.value = st.last.status === 'timeout' ? '上一次挑战超时未通过' : '上一次挑战已退出'
      }
    }
  } catch {
    ElMessage.error('题目加载失败')
    router.replace(context.path(pid))
  }
  startTick()
})

const countdownNum = ref(0)
let cdTimer: number | null = null
// v0.27 卸载守卫：3-2-1 倒计时窗口内离页时，beginChallenge 的续段不得在已卸载组件上
// 启动快照 interval（曾致永无人清理的 1s 定时器钉住整份组件闭包）
let alive = true

onBeforeUnmount(() => {
  alive = false
  stopTick()
  stopSnapshots()
  stopRacePoll()
  if (saveTimer != null) window.clearTimeout(saveTimer)
  if (cdTimer != null) {
    window.clearInterval(cdTimer)
    cdTimer = null
  }
})

async function beginChallenge() {
  let startedAt = 0
  try {
    const r = await challengeApi.start(pid)
    challengeId.value = r.id
    challengeSec.value = r.sec
    // 服务端权威时刻：started_at 已含 3s 前摇、deadline_at = started_at + 时长
    startedAt = r.started_at
    deadlineMs.value = r.deadline_at
  } catch {
    return // 拦截器已 toast
  }
  // 3-2-1-GO 全屏倒数（与后端 challengePrerollMS 对齐，GO 落地才可写）
  phase.value = 'countdown'
  code.value = ''
  clearDraft()
  countdownNum.value = 3
  let n = 3
  await new Promise<void>((resolve) => {
    cdTimer = window.setInterval(() => {
      n -= 1
      countdownNum.value = n
      if (n <= 0) {
        if (cdTimer != null) window.clearInterval(cdTimer)
        cdTimer = null
        resolve()
      }
    }, 1000)
  })
  if (!alive) return // 倒计时中被卸载：会话留给服务端懒清扫（timeout/quit 口径）
  startMs.value = startedAt
  phase.value = 'running'
  startSnapshots()
  ElMessage.success('挑战开始！')
}

function finishFail(msg: string) {
  if (phase.value !== 'running') return
  phase.value = 'fail'
  lastFailMsg.value = msg
  stopSnapshots()
  clearDraft()
  // 不主动 quit：服务端懒清扫会把到期会话落为 timeout（DNF 口径），新开挑战时旧会话才会被顶为 quit
}

async function quitChallenge() {
  try {
    await ElMessageBox.confirm('确定退出本次挑战吗？当前会话将作废，不进榜单。', '退出挑战', {
      confirmButtonText: '退出',
      cancelButtonText: '继续挑战',
      type: 'warning',
    })
  } catch {
    return
  }
  stopTick()
  stopSnapshots()
  clearDraft()
  await challengeApi.quit(pid).catch(() => {})
  router.push(context.path(pid))
}

const crumbs = computed(() => problem.value ? context.crumbs(problem.value, '挑战模式') : [])

function backToProblem() {
  router.push(context.path(pid))
}

// ---------- 递交（走正常判题管道，带挑战会话） ----------
const verdict = ref('')
// 评测等待看护（v0.37）：judging 锁住「递交评测」按钮——判题卡 Judging 时学生被
// 锁死到时限耗尽。60s 仍未出分即解锁重交（原提交结果出来照常展示，重交会换跟踪
// 目标）；5 分钟硬停轮询，防队列僵死型无限等待。
// v0.97.31 轮询归一：迁 usePolling（同文件 racePoll v0.65 已归一，此处漏网）——
// 60s 解锁与失败即停留在拍内表达，5 分钟硬停走 maxDurationMs + onExpire；后台
// 标签自动暂停回前台补拍（切走时打不了字、倒计时权威在服务端 deadline，无回归）。
let judgeStartedAt = 0
const JUDGE_UNLOCK_MS = 60_000
const JUDGE_GIVEUP_MS = 5 * 60_000
let pollingSid = 0

async function checkChallengeVerdict(sid: number): Promise<boolean> {
  // 返回 false = 停（终态/失败），true = 继续
  try {
    const s = await submissionApi.get(sid)
    // 终态统一 isQueueStatus 口径（含 CancelRequested——自写 ['Pending','Judging']
    // 会把取消收尾期当终态，v0.29 根修分叉）
    if (!isQueueStatus(s.status)) {
      pollingSid = 0
      judging.value = false
      verdict.value = s.status
      if (s.status === 'Accepted') {
        // 挑战成功：服务端已在 AC 回写时终判（duration 以提交创建时刻起算）
        phase.value = 'success'
        stopSnapshots()
        clearDraft()
        void loadGhostAndRating()
      } else {
        ElMessage.error(`评测结果：${s.status}，倒计时继续，加油！`)
      }
      return false
    }
    if (Date.now() - judgeStartedAt > JUDGE_UNLOCK_MS && judging.value) {
      judging.value = false
      ElMessage.warning('评测等待异常偏长——已解锁重新递交；原提交出分后仍会展示')
    }
    return true
  } catch {
    pollingSid = 0
    judging.value = false
    return false
  }
}

const judgePoll = usePolling(
  async () => {
    if (pushActive.value) return // 推送在线：轮询拍空转让位（v0.98 双通道）
    const sid = pollingSid
    if (!sid) return false
    return checkChallengeVerdict(sid)
  },
  1200,
  {
    maxDurationMs: JUDGE_GIVEUP_MS,
    onExpire: () => {
      pollingSid = 0
      judging.value = false
      ElMessage.error('评测等待超时（5 分钟）——请刷新查看结果或联系老师')
    },
  },
)

// SSE sub 订阅（v0.98）：终态信号走 verdict 分支；推送断连恢复真实轮询
useTopic('sub', (raw) => {
  const ev = raw as unknown as SubPushEvent
  if (ev.sid !== pollingSid) return
  if (ev.kind === 'status' && ev.status && !isQueueStatus(ev.status)) void checkChallengeVerdict(ev.sid)
})

watch(pushActive, (on) => {
  if (!on && pollingSid) judgePoll.restart()
})

async function doSubmit() {
  if (phase.value !== 'running' || submitting.value || judging.value) return
  if (!code.value.trim()) {
    ElMessage.warning('先写下你的代码再递交')
    return
  }
  submitting.value = true
  verdict.value = ''
  try {
    const { id } = await submissionApi.create(pid, language.value, code.value, {
      challengeId: challengeId.value,
      changelog: changelog.value,
    })
    judging.value = true
    judgeStartedAt = Date.now()
    pollingSid = id
    if (!pushActive.value) judgePoll.restart()
  } catch {
    /* 拦截器已 toast */
  } finally {
    submitting.value = false
  }
}

// 用时 = 总时长 - 剩余（结果横幅展示口径）
const usedText = computed(() => {
  const total = Math.ceil((challengeSec.value * 1000 - remainingMs.value) / 1000)
  const m = Math.floor(total / 60)
  const s = Math.max(0, total % 60)
  return `${m}:${s < 10 ? '0' : ''}${s}`
})

// ---- 游戏感批（v0.41）：幽灵竞速 + S/A/B/C 评级 + 超越播报 ----
const ghost = ref<{ who: string; progress: number } | null>(null) // 全场最快纪录的推进进度 0–1
const rating = ref('')
const surpassed = ref('') // 超越播报文案（结算后 toast）
const ghostBestMs = ref(0)

async function loadGhostAndRating() {
  // 幽灵：本题挑战榜最快纪录（登录可见）；未上榜 = 无幽灵
  try {
    const b = await problemApi.boards(pid)
    const rows = b.challenge ?? []
    if (rows.length) {
      ghostBestMs.value = rows[0].duration_ms ?? 0
      ghost.value = { who: rows[0].nickname, progress: 0 }
    }
  } catch {
    /* 静默 */
  }
  const usedMs = challengeSec.value * 1000 - remainingMs.value
  // 评级：按用时占挑战时长的比例（≤20% S / ≤40% A / ≤65% B / 其余 C）
  const ratio = usedMs / (challengeSec.value * 1000)
  rating.value = ratio <= 0.2 ? 'S' : ratio <= 0.4 ? 'A' : ratio <= 0.65 ? 'B' : 'C'
  // 超越播报：结算拉榜，算本次名次与被超越者（简单口径：榜单上用时比我长的人数）
  try {
    const b = await problemApi.boards(pid)
    const rows = b.challenge ?? []
    const mine = rows.findIndex((x: { uid: number }) => x.uid === (Number(localStorage.getItem('soj_uid')) || -1))
    if (mine >= 0 && mine < rows.length - 1) {
      surpassed.value = `⚡ 超越了 ${rows.length - 1 - mine} 人 · 当前挑战榜 #${mine + 1}`
    } else if (mine >= 0) {
      surpassed.value = '⚡ 登顶挑战榜！'
    }
    if (surpassed.value) ElMessage({ message: surpassed.value, type: 'success', duration: 4000 })
    if (rating.value === 'S') playPerfect()
  } catch {
    /* 静默 */
  }
}

// 幽灵推进（running 相位每秒由 remainingMs 触发计算）
const ghostPct = computed(() => {
  if (!ghost.value) return 0
  const usedMs = challengeSec.value * 1000 - remainingMs.value
  return Math.min(100, Math.round((usedMs / Math.max(1, ghostBestMs.value)) * 100))
})

// 防复制粘贴四件套（只拦不罚）：绑定在编辑器包裹层捕获阶段
function swallow(e: Event) {
  e.preventDefault()
}
</script>

<template>
  <div class="chal-page" :data-theme="islandTheme">
    <!-- 顶栏 -->
    <header class="chal-head">
      <div class="chal-head-left">
        <span class="chal-brand">挑战模式</span>
        <h1 class="chal-title">{{ problem?.title ?? '…' }}</h1>
        <span v-if="challengeSec" class="chal-limit">限时 {{ Math.round(challengeSec / 60) }} 分钟</span>
      </div>
      <div class="chal-head-right">
        <div class="chal-timer" :class="{ urgent }" v-if="phase === 'running' || phase === 'countdown'">
          <span class="chal-timer-icon">⏱</span>
          <span class="chal-timer-text">{{ remainText }}</span>
        </div>
        <el-select v-model="language" class="chal-lang" :disabled="phase !== 'running'">
          <el-option v-for="l in LANGS" :key="l.value" :label="l.label" :value="l.value" />
        </el-select>
        <el-button :disabled="phase !== 'running'" @click="selfTestOpen = !selfTestOpen">
          {{ selfTestOpen ? '收起自测' : '自测' }}
        </el-button>
        <el-button type="danger" plain :disabled="phase !== 'running'" @click="quitChallenge">退出挑战</el-button>
      </div>
    </header>

    <!-- 幽灵竞速（v0.41）：与全场最快纪录的用时差距条 -->
    <div v-if="phase === 'running' && ghost" class="ghost-bar" :class="{ ahead: ghostPct < 50 }">
      <span class="ghost-label">👻 {{ ghost.who }} 的纪录</span>
      <div class="ghost-track">
        <div class="ghost-fill" :style="{ width: ghostPct + '%' }" />
        <span class="ghost-you" :style="{ left: `min(${ghostPct}%, calc(100% - 34px))` }">你</span>
      </div>
      <span class="ghost-pct mono">{{ ghostPct }}%</span>
    </div>
    <!-- 课堂 PK 横幅（v0.42）：上榜线（race 截止）+ 即时名次，与主倒计时并行展示 -->
    <div v-if="raceInfo" class="race-banner" :class="{ done: raceInfo.status !== 'running' }">
      <span class="race-tag">⚔️ 课堂 PK</span>
      <template v-if="raceInfo.status === 'running'">
        <span v-if="raceInfo.my_rank > 0" class="race-rank">
          当前 #{{ raceInfo.my_rank }}<template v-if="raceInfo.board.length"> / {{ raceInfo.board.length }} 人完赛</template>
        </span>
        <span v-else class="race-rank">AC 即上榜</span>
        <span class="race-clock mono">上榜截止 {{ raceRemainText }}</span>
      </template>
      <span v-else class="race-rank">
        {{ raceInfo.status === 'settled' ? (raceInfo.my_rank > 0 ? `已结算 · 第 ${raceInfo.my_rank} 名` : '已结算') : '本场已取消' }}
      </span>
    </div>
    <!-- 主体：左题面右编辑器 -->
    <div class="chal-body" v-if="problem">
      <aside class="chal-statement">
        <ProblemStatement :problem="problem" />
      </aside>
      <main class="chal-editor-col">
        <!-- 自测面板（共用 SelfTestPanel） -->
        <SelfTestPanel
          v-if="selfTestOpen"
          class="chal-selftest"
          :problem-id="pid"
          :language="language"
          :code="code"
          :samples="ioSamples"
        />
        <!-- 编辑器：防粘贴四件套挂捕获层 -->
        <div
          class="chal-editor-wrap"
          @paste.capture="swallow"
          @dragenter.capture="swallow"
          @dragover.capture="swallow"
          @drop.capture="swallow"
          @contextmenu.capture="swallow"
          @mouseup.capture="swallow"
        >
          <CodeEditor v-model="code" :language="language" height="100%" :tab-indent="true" :autocomplete="acOn" />
        </div>
        <div class="chal-foot">
          <span class="chal-verdict" v-if="verdict">上次递交：{{ verdict }}</span>
          <TipLabel tip="挑战中禁止粘贴、拖入与选中文本；撤销/重做不受限" />
          <el-button
            type="primary"
            class="chal-submit"
            :loading="submitting || judging"
            :disabled="phase !== 'running'"
            @click="doSubmit"
          >
            {{ judging ? '评测中…' : '递交评测' }}
          </el-button>
        </div>
      </main>
    </div>

    <!-- idle 遮罩：开场说明 + 开始挑战 -->
    <div class="chal-overlay" v-if="phase === 'idle' || phase === 'loading'">
      <div class="chal-overlay-card" v-if="phase === 'idle'">
        <PageCrumbs :items="crumbs" />
        <div class="chal-kicker">CHALLENGE</div>
        <h2 class="chal-overlay-title">准备好了吗？</h2>
        <p class="chal-overlay-desc">
          点击开始后进入 <b>{{ Math.round(challengeSec / 60) }}</b> 分钟倒计时，
          在时限内 AC 即挑战成功，用时进入本题挑战榜。
        </p>
        <ul class="chal-rules">
          <li>编辑器空白起跑，禁止粘贴 / 拖入 / 选中文本</li>
          <li>撤销与重做不受限，自测可用且计时照走</li>
          <li>可反复挑战，榜单取每人最短用时</li>
        </ul>
        <p class="chal-last" v-if="lastFailMsg">{{ lastFailMsg }}</p>
        <el-button type="primary" size="large" class="chal-begin" @click="beginChallenge">
          ⚡ 开始挑战
        </el-button>
      </div>
      <div v-else class="chal-overlay-loading">加载中…</div>
    </div>

    <!-- 3-2-1-GO 倒数 -->
    <div class="chal-count" v-if="phase === 'countdown'">
      <span :key="countdownNum" class="chal-count-num">{{
        countdownNum > 0 ? countdownNum : 'GO!'
      }}</span>
    </div>

    <!-- 成功 / 失败全屏横幅 -->
    <div class="chal-overlay" v-if="phase === 'success'">
      <div class="chal-overlay-card success">
        <div class="chal-rating" :class="rating">{{ rating }}</div>
        <h2 class="chal-overlay-title">挑战成功！</h2>
        <p class="chal-overlay-desc">
          用时 <b>{{ usedText }}</b> 已计入本题挑战榜
          <template v-if="surpassed"><br />{{ surpassed }}</template>
        </p>
        <el-button type="primary" @click="backToProblem">查看挑战榜</el-button>
      </div>
    </div>
    <div class="chal-overlay" v-if="phase === 'fail'">
      <div class="chal-overlay-card fail">
        <PageCrumbs :items="crumbs" />
        <div class="chal-result-emoji">💪</div>
        <h2 class="chal-overlay-title">本次挑战未完成</h2>
        <p class="chal-overlay-desc">{{ lastFailMsg }}</p>
        <p class="chal-overlay-desc sub">别灰心，欲速则不达——理清思路，再战一次！</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.chal-page {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: flex;
  flex-direction: column;
  background: var(--soj-surface-2);
}

.chal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--soj-sp-16);
  height: 60px;
  padding: 0 var(--soj-sp-20);
  background: var(--soj-white);
  border-bottom: 1px solid var(--soj-line);
  flex: none;
}
.chal-head-left {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  min-width: 0;
}
.chal-brand {
  padding: var(--soj-sp-4) var(--soj-sp-12);
  border-radius: 999px;
  background: color-mix(in srgb, var(--soj-blue) 12%, var(--soj-white));
  color: var(--soj-blue);
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-bold);
  white-space: nowrap;
}
.chal-title {
  margin: 0;
  font-size: var(--soj-fs-18);
  font-weight: var(--soj-fw-heavy);
  color: var(--soj-ink);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chal-limit {
  font-size: var(--soj-fs-13);
  color: var(--soj-mut);
  white-space: nowrap;
}
.chal-head-right {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  flex: none;
}
.chal-lang {
  width: 120px;
}
.chal-timer {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-6);
  height: 40px;
  padding: 0 var(--soj-sp-16);
  border-radius: 999px;
  background: var(--soj-blue);
  color: var(--soj-white);
  font-weight: var(--soj-fw-heavy);
}
.chal-timer.urgent {
  animation: chal-pulse 1s ease-in-out infinite;
  background: var(--soj-danger);
}
@keyframes chal-pulse {
  50% {
    opacity: 0.72;
  }
}
.chal-timer-text {
  font-variant-numeric: tabular-nums;
  font-size: var(--soj-fs-16);
}

.chal-body {
  display: flex;
  flex: 1;
  min-height: 0;
}
.chal-statement {
  width: 44%;
  min-width: 380px;
  overflow-y: auto;
  padding: var(--soj-sp-16) var(--soj-sp-20);
  background: var(--soj-white);
  border-right: 1px solid var(--soj-line);
}
.chal-editor-col {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: var(--soj-sp-12) var(--soj-sp-14) var(--soj-sp-10);
}
.chal-editor-wrap {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-radius: 12px;
  overflow: hidden;
}

.chal-selftest {
  flex: none;
  margin-bottom: var(--soj-sp-10);
  max-height: 40vh;
  overflow: auto;
}

.chal-foot {
  flex: none;
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  margin-top: var(--soj-sp-10);
}
.chal-verdict {
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-danger);
}
.chal-submit {
  min-width: 132px;
  font-weight: var(--soj-fw-heavy);
}

/* 全屏遮罩（开场 / 结果） */
.chal-overlay {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--soj-surface-2) 86%, var(--soj-heading) 14%);
  backdrop-filter: blur(3px);
}
.chal-overlay-card > .soj-crumbs { margin-bottom: var(--soj-sp-16); }

.chal-overlay-card {
  box-sizing: border-box;
  width: 460px;
  max-width: calc(100vw - 48px);
  padding: var(--soj-sp-32) var(--soj-sp-32);
  border-radius: 20px;
  background: var(--soj-white);
  box-shadow: 0 18px 50px rgb(11 31 69 / 14%);
  text-align: center;
}
.chal-kicker {
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-heavy);
  letter-spacing: 0.2em;
  color: var(--soj-blue);
}
.chal-overlay-title {
  margin: var(--soj-sp-8) 0 var(--soj-sp-12);
  font-size: var(--soj-fs-28);
  font-weight: var(--soj-fw-heavy);
  color: var(--soj-ink);
}
.chal-overlay-desc {
  margin: 0 0 var(--soj-sp-6);
  font-size: var(--soj-fs-14);
  color: var(--soj-ink-2);
}
.chal-overlay-desc.sub {
  color: var(--soj-mut);
  font-size: var(--soj-fs-13);
}
.chal-rules {
  margin: var(--soj-sp-14) 0;
  padding: var(--soj-sp-12) var(--soj-sp-16) var(--soj-sp-12) var(--soj-sp-32);
  border-radius: 10px;
  background: color-mix(in srgb, var(--soj-blue) 6%, var(--soj-white));
  text-align: left;
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-2);
}
.chal-rules li {
  margin: var(--soj-sp-4) 0;
}
.chal-last {
  font-size: var(--soj-fs-13);
  color: var(--soj-mut);
}
.chal-begin {
  width: 100%;
  height: 46px;
  font-size: var(--soj-fs-16);
  font-weight: var(--soj-fw-heavy);
  margin: var(--soj-sp-14) 0 var(--soj-sp-8);
}
.chal-result-emoji {
  font-size: 44px;
}

/* 3-2-1-GO */
.chal-count {
  position: absolute;
  inset: 0;
  z-index: 20;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgb(11 31 69 / 88%);
  pointer-events: none;
}
.chal-count-num {
  font-size: 120px;
  font-weight: var(--soj-fw-heavy);
  color: var(--soj-white);
  animation: chal-count-in 1s ease-out;
}
@keyframes chal-count-in {
  0% {
    transform: scale(1.6);
    opacity: 0;
  }
  30% {
    transform: scale(1);
    opacity: 1;
  }
}
@media (prefers-reduced-motion: reduce) {
  .chal-count-num {
    animation: none;
  }
  .chal-timer.urgent {
    animation: none;
  }
}
</style>

<style scoped>
/* 结算评级（v0.41）：S/A/B/C 大字 */
.chal-rating {
  font-size: 84px;
  font-weight: var(--soj-fw-heavy);
  line-height: 1;
  animation: ratingIn 0.5s cubic-bezier(0.2, 1.6, 0.4, 1) both;
}

.chal-rating.S {
  color: var(--soj-warning);
  text-shadow: 0 0 30px rgba(245, 158, 11, 0.6);
}

.chal-rating.A { color: var(--soj-blue); }
.chal-rating.B { color: var(--soj-success-deep); }
.chal-rating.C { color: var(--el-text-color-secondary); }

@keyframes ratingIn {
  from {
    opacity: 0;
    transform: scale(2.4) rotate(-10deg);
  }
  to {
    opacity: 1;
    transform: scale(1) rotate(-3deg);
  }
}

/* 幽灵竞速条 */
.ghost-bar {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  padding: var(--soj-sp-8) var(--soj-sp-16);
  margin: 0 var(--soj-sp-20) var(--soj-sp-8);
  border-radius: 12px;
  background: var(--soj-blue-soft);
  font-size: var(--soj-fs-13);
}

/* 课堂 PK 横幅（v0.42）：与幽灵条同族蓝软底，未截止时琥珀描边提「上榜线」 */
.race-banner {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  padding: var(--soj-sp-8) var(--soj-sp-16);
  margin: 0 var(--soj-sp-20) var(--soj-sp-8);
  border-radius: 12px;
  background: var(--soj-blue-soft);
  font-size: var(--soj-fs-13);
}

.race-tag {
  font-weight: var(--soj-fw-heavy);
  color: var(--soj-heading);
}

.race-rank {
  font-weight: var(--soj-fw-bold);
  color: var(--soj-blue);
}

.race-clock {
  margin-left: auto;
  color: var(--soj-warning-deep);
  font-weight: var(--soj-fw-bold);
  font-variant-numeric: tabular-nums;
}

.race-banner.done .race-rank {
  color: var(--soj-mut);
}

@media (prefers-reduced-motion: reduce) {
  .race-banner,
  .ghost-bar {
    transition: none;
  }
}

.ghost-label {
  color: var(--el-text-color-secondary);
  white-space: nowrap;
}

.ghost-track {
  position: relative;
  flex: 1;
  height: 8px;
  border-radius: 999px;
  background: var(--el-border-color-lighter);
}

.ghost-fill {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, var(--soj-ink-3), var(--soj-mut));
  transition: width 0.6s linear;
}

.ghost-you {
  position: absolute;
  top: -4px;
  transform: translateX(-50%);
  padding: var(--soj-sp-2) var(--soj-sp-8);
  border-radius: 999px;
  background: var(--soj-blue);
  color: var(--soj-white);
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  transition: left 0.6s linear;
}

.ghost-bar.ahead .ghost-fill {
  background: linear-gradient(90deg, var(--soj-success), var(--soj-success-deep));
}

.ghost-pct {
  min-width: 44px;
  text-align: right;
  color: var(--el-text-color-secondary);
}

@media (prefers-reduced-motion: reduce) {
  .chal-rating,
  .ghost-fill,
  .ghost-you {
    animation: none;
    transition: none;
  }
}
</style>
