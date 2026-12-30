<script setup lang="ts">
// 题目详情（v3-full 重制；v0.90 统一批③卡组收敛）：面包屑（作业分支走 ProblemHeadCard
// 统一头）+ 画布题面（ProblemStatement）+ 宽副列卡组（题目维护/提交本题/我的提交 mini
// 行卡/答案解析/互助/评测须知——维护卡与 mini 卡为共享组件）；客观题作答区在主列，
// 弹窗链路（我的提交/所有代码/在线编程/粘贴提交 SubmitDialog）保留；文字题解是
// 独立页面，答案解析卡内跳转并保留题目来源。
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

import { problemApi, submissionApi } from '@/api'
import { usePolling } from '@/composables/usePolling'
import { pushActive, useTopic } from '@/composables/useEventStream'
import { useImmersiveMode } from '@/composables/useImmersiveMode'
import CodeWorkbench from '@/components/CodeWorkbench.vue'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import SubmitDialog from '@/components/SubmitDialog.vue'
import AiTutorPanel from '@/components/AiTutorPanel.vue'
import ObjectiveAnswer from '@/components/ObjectiveAnswer.vue'
import ObjectiveSolutionCard from '@/components/ObjectiveSolutionCard.vue'
import MySubmissionsDialog from '@/components/problem/MySubmissionsDialog.vue'
import SubmissionDetailDialog from '@/components/SubmissionDetailDialog.vue'
import AllCodesDialog from '@/components/problem/AllCodesDialog.vue'
import ProblemStatement from '@/components/problem/ProblemStatement.vue'
import { useProblemContext } from '@/composables/useProblemContext'
import PageCrumbs from '@/components/PageCrumbs.vue'
import ProblemHeadCard from '@/components/problem/cards/ProblemHeadCard.vue'
import RoundScheduleBadge from '@/components/study/RoundScheduleBadge.vue'
import ProblemMaintainCard from '@/components/problem/cards/ProblemMaintainCard.vue'
import ProblemVideoDialog from '@/components/problem/cards/ProblemVideoDialog.vue'
import MySubmissionsMiniCard from '@/components/problem/cards/MySubmissionsMiniCard.vue'
import { defineAsyncComponent } from 'vue'
// 讨论弹窗按需加载（加载优化批）：不点开不下载对应 chunk，题面首开闭包瘦身；
// 首次打开多一次懒加载往返
const DiscussDialog = defineAsyncComponent(() => import('@/components/discuss/DiscussDialog.vue'))
import { useSiteStore } from '@/stores/site'
import { useUserStore } from '@/stores/user'
import { useGameFeastStore } from '@/stores/gameFeast'
import { isQueueStatus, statusStyle } from '@/utils/format'
import { settleCasePlayback } from '@/utils/casePlayback'
import { roundProblemRoute } from '@/utils/problemLock'
import type { ContestDetail, ObjectiveAnswer as ObjAnswer, ProblemDetail, Submission, SubPushEvent } from '@/types'

// 已发布的考试题使用普通练习模式，保留所在考试的路径和切题入口。
const props = defineProps<{ review?: { round: ContestDetail; problem: ProblemDetail } }>()
const context = useProblemContext()
const route = useRoute()
const router = useRouter()
const site = useSiteStore()
// 题面专注模式（v0.79）：真值时右栏/独立头/面包屑让位，题面铺满
const { focused: stmtFocus } = useImmersiveMode()
const userStore = useUserStore()
const feast = useGameFeastStore()

const problem = ref<ProblemDetail | null>(null)
const loading = ref(true)

// 右列弹窗：在线编程 / 榜单 / 视频讲解 / 我的提交（提交走副列内嵌编辑器）
const showWorkbench = ref(false)
const submitting = ref(false)
function setFavorite(id: number, value: boolean) {
  if (problem.value?.id === id) problem.value.favorite = value
}
const showMine = ref(false)
const initialSubmission = ref<Submission>()
function openMine(row?: Submission) {
  initialSubmission.value = row
  showMine.value = true
}
const showOthers = ref(false)
const showVideo = ref(false)
const showDiscuss = ref(false)
const mineDialogRef = ref<InstanceType<typeof MySubmissionsDialog>>()
// 递交即弹窗（v0.98）：本次提交的状态全程跟随（Pending → 编译中… → 判题中
// k/N 逐点 → 终态回落明细表）
const showSubmitDetail = ref(false)
const submitDetailId = ref<number | null>(null)

// 赛事隐藏期自动重定向（v0.7.3 优先级模型）：比赛收录的题一律进比赛做题页，
// 其次考试——覆盖赛前/赛中/赛后未发布全程，admin/root 同规则（编辑入口在赛事做题页）。
// 判定收在 utils/problemLock（文字题解页同用）；锁信息两个来源：详情 200 响应体
// （running/特权视角）、隐藏期 404 的 failData。

const peerIds = computed(() => context.parent.value?.peers)
function goProblem(pid: number) {
  if (pid !== problem.value?.id) router.push(context.path(pid))
}

const submitDisabled = computed(
  () =>
    !userStore.token ||
    // 客观题无测试数据概念（题干即全部），不受 has_cases 约束
    (problem.value?.type !== 'objective' && problem.value?.has_cases === false),
)

let loadVersion = 0
async function load(review?: typeof props.review) {
  const version = ++loadVersion
  const pid = Number(route.params.id)
  const url = route.path
  const current = () => version === loadVersion && route.path === url
  loading.value = true
  try {
    const p = await context.read(pid, review)
    if (!p || !current()) return
    const redirect = roundProblemRoute(p.id, p)
    if (redirect && redirect !== url) {
      router.replace(redirect)
      return
    }
    problem.value = p
    loadRecentMine()
  } catch (err) {
    if (!current()) return
    const lock = (err as Error & { data?: { locked?: boolean } }).data
    router.replace(roundProblemRoute(pid, lock) || (context.origin.value?.kind === 'list' ? '/lists' : '/problems'))
  } finally {
    if (current()) loading.value = false
  }
}

// 浏览器前进、后退和作业切题都可能复用组件；同题切换来源也要清理旧的题面状态。
watch(() => route.path, () => {
  if (props.review || !['problem-detail', 'assignment-problem', 'list-problem', 'pk-problem'].includes(String(route.name))) return
  stopPolling()
  problem.value = null
  recentMine.value = []
  aiEnabled.value = false
  showWorkbench.value = showSubmitDetail.value = showMine.value = showDiscuss.value = false
  showOthers.value = showRailSubmit.value = showVideo.value = false
  void load()
})

const submitDisabledReason = computed(() => {
  // 客观题无测试数据概念（题干即全部），不受 has_cases 约束
  if (problem.value?.type !== 'objective' && problem.value?.has_cases === false) {
    return '本题暂无数据，无法评测。请联系管理员上传数据'
  }
  if (!userStore.token) return '请先登录'
  return ''
})

// 玉解锁题解（v0.33-②）：登录 ∧ 不可免费看 ∧ 未解锁 → 显示「N 玉解锁」按钮
const canUnlockSolutions = computed(
  () =>
    !!userStore.token &&
    !!problem.value &&
    !problem.value.can_view_solutions &&
    !problem.value.solution_unlocked &&
    (problem.value.solution_unlock_price ?? 0) > 0,
)
const unlocking = ref(false)
// AI 助教是否启用（AiTutorPanel 拉状态后回报；决定「答案解析」卡是否为 AI 单独出现）
const aiEnabled = ref(false)
const hasAnswer = computed(() => !!(problem.value?.solution_video_url || problem.value?.can_view_solutions || canUnlockSolutions.value))
async function unlockSolutions() {
  const p = problem.value
  if (!p) return
  try {
    await ElMessageBox.confirm(
      `花 ${p.solution_unlock_price} 玉解锁本题全部文字题解？解锁即时生效、永久可见（首次通过后本就免费）。`,
      '解锁题解',
      { type: 'warning', confirmButtonText: `解锁（${p.solution_unlock_price} 玉）`, cancelButtonText: '再想想' },
    )
  } catch {
    return
  }
  unlocking.value = true
  try {
    const r = await problemApi.unlockSolutions(p.id)
    userStore.setJade(r.balance, userStore.jadeCurrency || '玉') // 顶栏余额即时刷新
    ElMessage.success('题解已解锁')
    await load() // 重拉详情：can_view_solutions 翻真
  } catch {
    // 拦截器统一提示（余额不足等）
  } finally {
    unlocking.value = false
  }
}

// 客观题（v0.9）：提交走主列作答区，在线编程不适用；函数题（v0.9.1）：模板预填 + 语言锁 C++
const isObjective = computed(() => problem.value?.type === 'objective')
const isFunction = computed(() => problem.value?.type === 'function')
const funcTemplate = computed(() => problem.value?.function?.template_code || '')
const isInteractive = computed(() => problem.value?.type === 'interactive')

// 挑战模式（v0.23）：题目资格（stdio 传统题）+ 有数据 + 非锁题；入口走独立全屏页
// 等级权益闸（v0.40）：Lv.3 解锁挑战（教职工豁免，userStore.canChallenge）
const challengeReady = computed(
  () =>
    !!problem.value?.challenge?.eligible &&
    problem.value?.has_cases !== false &&
    !problem.value?.locked &&
    userStore.canChallenge,
)

function openChallenge() {
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    router.push({ path: '/login', query: { redirect: route.fullPath } })
    return
  }
  if (!challengeReady.value) {
    if (userStore.token && !userStore.canChallenge) {
      ElMessage.warning('Lv.3 解锁挑战模式——先去做题攒经验升级吧')
      return
    }
    ElMessage.warning(
      problem.value?.locked
        ? '该题处于比赛/考试锁定期，暂不可挑战'
        : '本题暂不支持挑战（仅限标准输入输出的传统题）',
    )
    return
  }
  router.push(context.path(problem.value!.id, 'challenge'))
}

// ---- 副列「提交本题」弹窗通道（v0.90 统一批③：手写粘贴弹窗退役，统一 SubmitDialog，
// 与赛事做题页同一实现；语言锁/函数题模板/字号字体偏好由组件内处理） ----
const showRailSubmit = ref(false)

function openWorkbenchEntry() {
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    router.push({ path: '/login', query: { redirect: route.fullPath } })
    return
  }
  showWorkbench.value = true
}

function openRailSubmit() {
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    router.push({ path: '/login', query: { redirect: route.fullPath } })
    return
  }
  showRailSubmit.value = true
}

function openOthers() {
  // 榜单弹窗（v0.23 Tab 化）：挑战榜登录即可见，用时/内存榜 AC 门槛在弹窗内提示
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    router.push({ path: '/login', query: { redirect: route.fullPath } })
    return
  }
  showOthers.value = true
}

async function handleSubmit(lang: string, code: string) {
  if (!problem.value) return
  submitting.value = true
  try {
    const r = await submissionApi.create(problem.value.id, lang, code)
    ElMessage.success(`已提交 #${r.id}，正在判题`)
    showRailSubmit.value = false
    mineDialogRef.value?.refresh(1)
    loadRecentMine()
    startPolling(r.id)
    // 递交即弹窗（v0.98）：跟随本次提交全程——Pending → Judging → 编译中… →
    // 判题中 k/N 逐点亮起 → 终态回落明细表（弹窗自动接管跟踪，见 SubmissionDetailDialog）
    submitDetailId.value = r.id
    showSubmitDetail.value = true
  } catch {
    // 错误提示已由 axios 拦截器统一弹出
  } finally {
    submitting.value = false
  }
}

// 客观题提交（v0.9）：作答即判，提交后刷新题面（满分后解析/答案随之出现）
async function handleObjectiveSubmit(answers: ObjAnswer[]) {
  if (!problem.value) return
  submitting.value = true
  try {
    const r = await submissionApi.createObjective(problem.value.id, answers)
    ElMessage.success(`已提交 #${r.id}`)
    mineDialogRef.value?.refresh(1)
    startPolling(r.id)
    await load() // 行卡随 load() 内的 loadRecentMine 一并刷新
  } catch {
    // 错误提示已由 axios 拦截器统一弹出
  } finally {
    submitting.value = false
  }
}

// ---- 副列「我的提交」mini 行卡：近 3 条 + 查看全部 ----
const recentMine = ref<Submission[]>([])

async function loadRecentMine() {
  if (!problem.value || !userStore.token) return
  const pid = problem.value.id
  try {
    const r = await problemApi.mySubmissions(pid, 1, 3)
    // 快速切题竞态守卫：响应落地时已换题则丢弃，旧题提交不残留在新题行卡
    if (problem.value?.id !== pid) return
    recentMine.value = r.list.slice(0, 3)
  } catch {
    if (problem.value?.id === pid) recentMine.value = []
  }
}

// 判题结果等待（v0.37 迁 usePolling；v0.98 双通道）：SSE sub 终态事件为主、
// 1.2s 轮询为兜底（pushActive 时轮询拍零网络空转，断连自动恢复真实轮询）；5 分钟
// 上限——判题队列僵死时不再无限轮询，到限提示后由学生手动刷新兜底。拉取失败即停
// （拦截器已提示），终态走完成提示与副列刷新（逐点进度展示在提交详情弹窗，其色块
// 回放走完才出完成提示，v0.99.1）。
let pollingSid = 0

// 首次通过后由服务端重新判定题解权限。只更新相关字段，保留工作台、收藏及阅读位置。
async function refreshAccessAfterPass(pid: number) {
  const current = problem.value
  if (!current || current.id !== pid || current.can_view_solutions || current.type === 'objective') return
  try {
    const detail = await problemApi.detail(pid)
    if (problem.value !== current || detail.locked) return
    current.can_view_solutions = detail.can_view_solutions
    current.can_view_others = detail.can_view_others
    current.solution_unlocked = detail.solution_unlocked
    current.accepted_count = detail.accepted_count
    current.submit_count = detail.submit_count
  } catch {
    // 网络异常沿用上一次已知权限。
  }
}

async function checkSubmission(id: number): Promise<boolean> {
  // 返回 false = 停（终态/失败），true = 继续
  try {
    const s = await submissionApi.get(id)
    if (!isQueueStatus(s.status)) {
      pollingSid = 0
      mineDialogRef.value?.refresh()
      loadRecentMine()
      // 提交详情弹窗在跟这份提交时，等色块回放走完再揭晓（v0.99.1）——快题逐个点亮
      // 要 1 秒，提示与开箱特效不抢在色块亮完前剧透结果；弹窗没开立即放行
      await settleCasePlayback(id)
      if (s.status === 'Accepted') void refreshAccessAfterPass(s.problem_id)
      const st = statusStyle(s.status)
      // 游戏感批（v0.41）：AC 开箱（首 AC 带发玉数据）。错误状态只报客观结果
      // （下方状态+分数提示），不加吐槽文案（v0.97.11 用户拍板）
      if (s.status === 'Accepted' && s.game && (s.game.jade_total || s.game.combo_cur)) {
        feast.feast(s.game, s.score ?? 0, problem.value?.title ?? '')
      }
      ElMessage.success(`#${id} 判题完成：${st.label}${s.score != null ? ` · ${s.score} 分` : ''}`)
      return false
    }
    return true
  } catch {
    pollingSid = 0
    return false
  }
}

const judgePoll = usePolling(
  async () => {
    if (pushActive.value) return // 推送在线：轮询拍空转让位（断连自动恢复）
    const id = pollingSid
    if (!id) return false
    return checkSubmission(id)
  },
  1200,
  {
    maxDurationMs: 5 * 60_000,
    onExpire: () => {
      const id = pollingSid
      pollingSid = 0
      ElMessage.warning(`#${id} 判题等待超时（5 分钟）——请稍后刷新查看结果；持续异常请联系老师`)
    },
  },
)

function startPolling(id: number) {
  pollingSid = id
  if (!pushActive.value) judgePoll.restart()
}

// SSE sub 订阅：终态信号走完成分支（队列态信号忽略——终态必有一拍）
useTopic('sub', (raw) => {
  const ev = raw as unknown as SubPushEvent
  if (ev.sid !== pollingSid) return
  if (ev.kind === 'status' && ev.status && !isQueueStatus(ev.status)) void checkSubmission(ev.sid)
})

// 推送断连兜底：仍在等待 → 恢复真实轮询
watch(pushActive, (on) => {
  if (!on && pollingSid) judgePoll.restart()
})

function stopPolling() {
  pollingSid = 0
  judgePoll.stop()
}

onMounted(() => load(props.review))

onUnmounted(stopPolling)
</script>

<template>
  <div v-loading="loading">
    <template v-if="problem">
      <PageShell :hide-aside="stmtFocus">
        <ProblemHeadCard
          v-if="peerIds && !stmtFocus"
          :crumbs="context.crumbs(problem)"
          :problem-ids="peerIds"
          :current-pid="problem.id"
          @select="goProblem"
        >
          <template v-if="review" #meta>
            <RoundScheduleBadge :round="review.round" />
          </template>
        </ProblemHeadCard>
        <PageCrumbs v-else-if="!stmtFocus" class="crumbs" :items="context.crumbs(problem)" />

        <ProblemStatement :problem="problem" @favorite="setFavorite" />

        <!-- 客观题（v0.9.3）：作答区在主列题面下方（页面上直接勾选/填写，不弹窗） -->
        <ObjectiveAnswer
          v-if="isObjective && problem.questions?.length"
          :questions="problem.questions"
          :disabled="!!submitDisabledReason || !userStore.token"
          :disabled-reason="userStore.token ? submitDisabledReason : '登录后作答'"
          :submitting="submitting"
          @submit="handleObjectiveSubmit"
        />

        <!-- 参考答案与解析（v0.9.3 独立成卡、置于作答区下方）：questions_full 仅满分∨老师门槛下发 -->
        <ObjectiveSolutionCard
          v-if="isObjective && problem.questions_full?.length"
          :questions="problem.questions_full"
        />

        <template #aside>
        <ProblemMaintainCard v-if="problem.can_edit_statement" :problem-id="problem.id" />

        <!-- v3「提交本题」（2026-10-25 修复⑥）：副列不再内嵌编辑器，点「提交」进弹窗粘贴提交；
             客观题换成操作入口卡。按钮竖排全宽五连（2026-10-27 拍板：对齐比赛做题页本题操作卡，
             弃「我的提交/所有代码」两列行与 small 档） -->
        <RailCard :title="isObjective ? '本题操作' : '提交本题'" class="aside-card">
          <template v-if="!isObjective">
            <div class="entry-actions">
              <el-button type="primary" :disabled="submitDisabled" @click="openRailSubmit">提交</el-button>
              <el-button v-if="userStore.canOnline" :disabled="submitDisabled" @click="openWorkbenchEntry">在线编程</el-button>
              <el-button
                v-if="userStore.canChallenge"
                class="btn-challenge"
                :class="{ off: !challengeReady }"
                @click="openChallenge"
              >
                ⚡ 挑战模式
              </el-button>
              <el-button @click="openOthers">榜单</el-button>
            </div>
            <div v-if="submitDisabledReason" class="hint">{{ submitDisabledReason }}</div>
          </template>
          <div v-else class="entry-actions">
            <div v-if="!userStore.token" class="hint center">登录后作答</div>
          </div>
        </RailCard>

        <MySubmissionsMiniCard v-if="userStore.token" :rows="recentMine" @open="openMine" />

        <!-- AI 资格由子组件异步回报，暂时无可见内容时保留挂载但隐藏整卡。 -->
        <RailCard
          v-if="!problem.locked && (userStore.token || hasAnswer || site.discussProblemEnabled)"
          v-show="hasAnswer || site.discussProblemEnabled || aiEnabled"
          class="aside-card"
        >
          <AiTutorPanel v-if="userStore.token" :key="problem.id" :pid="problem.id" @enabled="aiEnabled = $event" />
          <div v-if="hasAnswer" :class="{ 'help-divider': aiEnabled }">
            <div class="sol-sec-h">
              <TipLabel label="答案解析" tip="文字题解满分（或老师）可见；未达标可花玉解锁，首次通过后免费，解锁即时生效、永久可见" />
            </div>
            <div class="entry-actions pill-btns">
              <el-button v-if="problem.solution_video_url" @click="showVideo = true">视频讲解</el-button>
              <el-button v-if="problem.can_view_solutions" @click="router.push(context.path(problem.id, 'solution'))">文字题解</el-button>
              <el-button v-if="canUnlockSolutions" type="primary" plain :loading="unlocking" @click="unlockSolutions">
                花 {{ problem.solution_unlock_price }} 玉解锁文字题解
              </el-button>
            </div>
          </div>
          <div v-if="site.discussProblemEnabled" class="entry-actions" :class="{ 'help-divider': hasAnswer || aiEnabled }">
            <el-button type="primary" plain @click="showDiscuss = true">讨论本题</el-button>
          </div>
        </RailCard>

        <RailCard title="评测须知" class="aside-card">
          <p class="hint">
            代码在沙箱中编译运行；判分方式以题面为准（默认全文比对，部分题采用宽容比对 / 校验器 / 客观题判分）；提交间隔受全站限速约束，请勿读写约定之外的文件。
          </p>
        </RailCard>
      </template>
    </PageShell>

    <CodeWorkbench
      v-model="showWorkbench"
      @favorite="setFavorite"
      :draft-scope="route.params.aid ? `assignment:${route.params.aid}` : 'practice'"
      :title="`#${problem.id} ${problem.title}`"
      :problem="problem"
      :submitting="submitting"
      :initial-code="isFunction ? funcTemplate : undefined"
      :lang-only="isFunction ? 'cpp' : isInteractive ? ['cpp', 'c'] : undefined"
      @submit="handleSubmit"
    />

    <!-- 题内讨论弹窗（v0.24；v-if 配合异步组件实现真延迟） -->
    <DiscussDialog
      v-if="showDiscuss"
      v-model="showDiscuss"
      scope="problem"
      :scope-id="problem.id"
      :title="`P${problem.id} ${problem.title} · 讨论`"
    />

    <!-- 视频讲解弹窗（答案解析卡入口；v0.90 收编 ProblemVideoDialog 与赛事页共用） -->
    <ProblemVideoDialog v-model="showVideo" :url="problem.solution_video_url" />

    <MySubmissionsDialog ref="mineDialogRef" v-model="showMine" :initial-row="initialSubmission" :problem-id="problem.id" />

    <!-- 递交即弹窗（v0.98）：本次提交状态全程跟随 -->
    <SubmissionDetailDialog v-model="showSubmitDetail" :submission-id="submitDetailId" />

    <AllCodesDialog v-model="showOthers" :problem-id="problem.id" :problem-title="problem.title" />

    <!-- 粘贴提交弹窗（v0.90 统一批③换血 SubmitDialog）：与赛事做题页同一实现——语言锁/
         函数题模板预填/字号字体偏好由组件处理；空代码校验与提交动作组件内 emit -->
    <SubmitDialog
      v-model="showRailSubmit"
      :title="`#${problem.id} ${problem.title}`"
      :disabled="submitDisabled"
      :disabled-reason="submitDisabledReason"
      :submitting="submitting"
      :initial-code="isFunction ? funcTemplate : undefined"
      :lang-only="isFunction ? 'cpp' : isInteractive ? ['cpp', 'c'] : undefined"
      @submit="handleSubmit"
    />
</template>
  </div>
</template>

<style scoped>
.crumbs {
  margin-bottom: var(--soj-sp-14);
}

.hint {
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  line-height: 1.7;
  margin: var(--soj-sp-10) 0 0;
}

.hint.link {
  cursor: pointer;
  color: var(--soj-blue);
  font-weight: var(--soj-fw-emphasis);
}

/* 挑战模式入口（v0.23）：暖橙渐变在评测卡五连中一眼可辨；无资格态降灰 */
.btn-challenge {
  --el-button-text-color: var(--soj-warning-deep);
  --el-button-border-color: color-mix(in srgb, var(--soj-warning) 45%, var(--soj-card));
  --el-button-bg-color: color-mix(in srgb, var(--soj-warning) 12%, var(--soj-card));
  --el-button-hover-text-color: var(--soj-warning-deep);
  --el-button-hover-border-color: var(--soj-warning);
  --el-button-hover-bg-color: color-mix(in srgb, var(--soj-warning) 22%, var(--soj-card));
  font-weight: var(--soj-fw-emphasis);
}
.btn-challenge.off {
  --el-button-text-color: var(--soj-ink-3);
  --el-button-border-color: var(--soj-line);
  --el-button-bg-color: var(--soj-surface-2);
  --el-button-hover-text-color: var(--soj-ink-3);
  --el-button-hover-border-color: var(--soj-line);
  --el-button-hover-bg-color: var(--soj-surface-2);
  filter: grayscale(1);
  cursor: not-allowed;
}

.center {
  text-align: center;
  margin-top: var(--soj-sp-8);
}

.help-divider {
  border-top: 1px solid var(--soj-line);
  margin-top: var(--soj-sp-16);
  padding-top: var(--soj-sp-16);
}

.sol-sec-h {
  font-size: var(--soj-fs-body);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
  margin-bottom: var(--soj-sp-12);
}

/* 解析组胶囊钮（2026-10-30 草案）：整宽大胶囊，与上方小玉两钮同族 */
.entry-actions.pill-btns {
  flex-direction: column;
  align-items: stretch;
  gap: var(--soj-sp-12);
}

.entry-actions.pill-btns .el-button {
  width: 100%;
  margin: 0;
  border-radius: 999px;
  font-size: var(--soj-fs-body);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
  --el-button-hover-text-color: var(--soj-heading);
  --el-button-hover-bg-color: var(--el-fill-color-blank);
  --el-button-hover-border-color: var(--soj-blue-line);
}
</style>
