<script setup lang="ts">
// 比赛/考试做题页共享组件（v0.5.4 ① 合并，原 ContestProblemView/ExamProblemView 94→97% 同构）。
// 差异仅三处：文案（比赛/考试）、详情页路由前缀（/contests|/exams）、加载失败回退
// （比赛回赛事页、考试回班级列表）——全部由 kind 派生。
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import { contestApi, examApi, problemApi, type RoundKind } from '@/api'
import { usePolling } from '@/composables/usePolling'
import { pushActive, useTopic } from '@/composables/useEventStream'
import { useImmersiveMode } from '@/composables/useImmersiveMode'
import CodeWorkbench from '@/components/CodeWorkbench.vue'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import AllCodesDialog from '@/components/problem/AllCodesDialog.vue'
import ProblemStatement from '@/components/problem/ProblemStatement.vue'
import ProblemHeadCard from '@/components/problem/cards/ProblemHeadCard.vue'
import ProblemMaintainCard from '@/components/problem/cards/ProblemMaintainCard.vue'
import ProblemVideoDialog from '@/components/problem/cards/ProblemVideoDialog.vue'
import MySubmissionsDialog from '@/components/problem/MySubmissionsDialog.vue'
import SubmissionDetailDialog from '@/components/SubmissionDetailDialog.vue'
import MySubmissionsMiniCard from '@/components/problem/cards/MySubmissionsMiniCard.vue'
import ObjectiveAnswer from '@/components/ObjectiveAnswer.vue'
import ObjectiveSolutionCard from '@/components/ObjectiveSolutionCard.vue'
import SubmitDialog from '@/components/SubmitDialog.vue'
import { fmtDate, isQueueStatus } from '@/utils/format'
import { useUserStore } from '@/stores/user'
import type {
  ContestDetail, ContestMySubmission, ObjectiveAnswer as ObjAnswer, ProblemDetail, Submission, SubPushEvent,
} from '@/types'

const props = defineProps<{ kind: RoundKind }>()

const route = useRoute()
const router = useRouter()
// 题面专注模式（v0.79）：真值时独立头/右栏让位
const { focused: stmtFocus } = useImmersiveMode()
const userStore = useUserStore()

const api = computed(() => (props.kind === 'exam' ? examApi : contestApi))
const name = computed(() => (props.kind === 'exam' ? '考试' : '比赛'))
const roundBase = computed(() => `/${props.kind}s`)
// 统一头面包屑段（v0.77）：考试两段（班级可点回班级）/比赛一段（不挂班级）；末段=
// 当前题目名；「返回xx」按钮随旧头退役（拍板②）
const crumbItems = computed(() => {
  const items: { label: string; to?: string }[] = []
  if (props.kind === 'exam' && round.value?.class_id && round.value.class_name) {
    items.push({ label: round.value.class_name, to: `/classes/${round.value.class_id}` })
  }
  if (round.value) items.push({ label: round.value.title, to: `${roundBase.value}/${round.value.id}` })
  if (problem.value) items.push({ label: problem.value.title })
  return items
})

const round = ref<ContestDetail | null>(null)
const problem = ref<ProblemDetail | null>(null)
const loading = ref(true)
const mine = ref<ContestMySubmission[]>([])
const revealed = ref(false)

const showSubmit = ref(false)
const showWorkbench = ref(false)
// 递交即弹窗（v0.98）：非隐藏场次跟随本次提交状态全程（Pending → 编译中… →
// 判题中 k/N 逐点 → 终态回落明细表）
const showSubmitDetail = ref(false)
const submitDetailId = ref<number | null>(null)
const showOthers = ref(false)
function setFavorite(id: number, value: boolean) {
  if (problem.value?.id === id) problem.value.favorite = value
}
const showMine = ref(false)
const initialSubmission = ref<Submission>()
function openMine(row?: Submission) {
  initialSubmission.value = row
  showMine.value = true
}
const submitting = ref(false)
// 所有代码入口：题库全量可见人群（admin/root）在赛事做题页也可查看，普通参与者维持无此入口
const canViewOthers = computed(() => userStore.can('problem.view.all'))

const roundId = computed(() => Number(route.params.id))
const pid = computed(() => Number(route.params.pid))
const running = computed(() => round.value?.status === 'running')
// 榜单入口（用户拍板）：比赛/考试结束后全员可见本题全部提交（原「所有代码」仅 admin
// 恒显且赛时也开——赛时不下开防作弊，admin 赛时看代码走管理面）
const ended = computed(() => round.value?.status === 'ended')
const statusText = computed(() => {
  switch (round.value?.status) {
    case 'running': return '进行中'
    case 'scheduled': return '未开始'
    default: return '已结束'
  }
})

// 加载失败回退：比赛回赛事页；考试回班级列表（考试路由不在主导航）
function fallbackRoute(): string {
  return props.kind === 'exam' ? '/classes' : `${roundBase.value}/${roundId.value}`
}

// 赛事优先级（v0.7.3）：考试题被主题库比赛收录（隐藏期覆盖赛前/赛中/赛后）时，
// 一律引导进比赛做题页——行内切题/watch 重载都会经过 load()，统一在这里拦截
function contestSupersede(): string {
  if (props.kind !== 'exam') return ''
  const p = problem.value
  if (p?.locked && p.lock_kind === 'contest' && p.contest_id) {
    return `/contests/${p.contest_id}/problems/${p.id || pid.value}`
  }
  return ''
}

let loadVersion = 0
async function load() {
  const version = ++loadVersion
  const current = pid.value
  loading.value = true
  showMine.value = false
  revealed.value = false
  mine.value = []
  try {
    // v0.65 三连改并行：round/problem 互不依赖（覆盖/结束判断都在两者到位后做），
    // loadMine 只依赖路由参数——三请求并发，高延迟链路整页遮罩省 2×RTT
    const [rd, p] = await Promise.all([
      api.value.detail(roundId.value),
      problemApi.detail(pid.value),
      loadMine(), // 自带 try/catch 不外抛，失败仅清列表
    ])
    if (version !== loadVersion || pid.value !== current) return
    round.value = rd
    problem.value = p
    const toContest = contestSupersede()
    if (toContest) {
      router.replace(toContest)
      return
    }
    // 考试彻底结束（已发布，锁已解除）：题目交还题库，学生入口回题库题目页
    // （被比赛覆盖的情形已在上面先进比赛）；组织者留在考试上下文看本场明细
    if (props.kind === 'exam' && round.value?.published && !round.value.is_organizer) {
      router.replace(`/problems/${pid.value}`)
      return
    }
  } catch (err) {
    // 隐藏期 404 也带锁信息（failData）：被比赛覆盖时同样引导进比赛，而不是弹回
    if (version !== loadVersion || pid.value !== current) return
    const lock = (err as Error & { data?: { locked?: boolean; lock_kind?: string; contest_id?: number } })?.data
    if (props.kind === 'exam' && lock?.locked && lock.lock_kind === 'contest' && lock.contest_id) {
      router.replace(`/contests/${lock.contest_id}/problems/${pid.value}`)
      return
    }
    router.replace(fallbackRoute())
  } finally {
    if (version === loadVersion) loading.value = false
  }
}

let mineVersion = 0
async function loadMine() {
  const version = ++mineVersion
  const current = pid.value
  try {
    const r = await api.value.mySubmissions(roundId.value)
    if (version !== mineVersion || pid.value !== current) return
    mine.value = r.list.filter((s) => s.pid === current)
    revealed.value = r.revealed
  } catch {
    if (version === mineVersion) {
      mine.value = []
      revealed.value = false
    }
  }
}

function goProblem(targetPid: number) {
  if (targetPid === pid.value) return
  router.push(`${roundBase.value}/${roundId.value}/problems/${targetPid}`)
}

// 递交入口（提交/在线编程）只属于进行中的比赛；参赛者在未开始/已结束的场次
// 不再看到无效按钮（admin/root 保留，与题库详情页布局一致）
const showSubmitWays = computed(() => running.value || canViewOthers.value)

// 客观题（v0.9）：提交走作答弹窗，在线编程不适用，不受 has_cases 约束
const isObjective = computed(() => problem.value?.type === 'objective')
const isFunction = computed(() => problem.value?.type === 'function')
const funcTemplate = computed(() => problem.value?.function?.template_code || '')
const isInteractive = computed(() => problem.value?.type === 'interactive')
const noCases = computed(() => !isObjective.value && problem.value?.has_cases === false)

// 批量重测已收编 ProblemMaintainCard（v0.90 统一批③）；我的提交弹窗（含点行看代码的
// 拆形逻辑）收敛进 MySubmissionsDialog 赛时模式

// 视频讲解弹窗（揭榜后的答案解析卡内入口）；文字题解是独立页 /problems/:pid/solution
//（v0.104.4），卡内跳转
const showVideo = ref(false)

// 客观题提交（v0.9）
async function handleObjectiveSubmit(answers: ObjAnswer[]) {
  submitting.value = true
  try {
    const r = await api.value.submitObjective(roundId.value, pid.value, answers)
    ElMessage.success('已提交')
    showSubmit.value = false
    await loadMine()
    if (revealed.value) pollRevealed(r.id)
  } finally {
    submitting.value = false
  }
}

async function handleSubmit(lang: string, code: string) {
  submitting.value = true
  try {
    const r = await api.value.submit(roundId.value, pid.value, lang, code)
    ElMessage.success('已提交')
    showSubmit.value = false
    await loadMine()
    // 赛时不轮询结果（不出分）；已公开时轮询刷新
    if (revealed.value) pollRevealed(r.id)
    // 递交即弹窗（v0.98）：非隐藏场次跟随本次提交全程（隐藏场次状态本就遮蔽，
    // 服务端也不发事件——不弹）
    if (revealed.value) {
      submitDetailId.value = r.id
      showSubmitDetail.value = true
    }
  } finally {
    submitting.value = false
  }
}

// 赛后已揭榜提交等待（v0.37 迁 usePolling；v0.98 双通道）：SSE sub 事件为主
//（揭榜翻 published 与终态都出事件，隐藏期服务端已抑制——前端零泄露）、1.5s 轮询
// 兜底（pushActive 时空转，断连自动恢复）；拉取失败或连续 5 拍未找到该 sid 即停
// （列表里已经看不到它，无需再刷）；10 分钟硬上限兜底。
let revealedSid = 0
let pollMisses = 0
const revealedPoll = usePolling(
  async () => {
    if (pushActive.value) return // 推送在线：轮询拍空转让位
    if (!revealedSid) return false
    let loaded = false
    try {
      await loadMine()
      loaded = true
    } catch {
      /* 拦截器已提示；连续失败走 miss 计数停轮 */
    }
    const s = loaded ? mine.value.find((x) => x.id === revealedSid) : undefined
    if (s && s.status && !isQueueStatus(s.status)) return false
    if (!s) {
      if (++pollMisses >= 5) return false
    } else {
      pollMisses = 0
    }
    return true
  },
  1500,
  { maxDurationMs: 10 * 60_000 },
)

// SSE sub 订阅：自己的提交信号即拉一拍 mine（sid 可能不在事件里匹配上——场次
// 提交的 status 事件即可触发揭榜重拉，进度类高频忽略）
useTopic('sub', (raw) => {
  const ev = raw as unknown as SubPushEvent
  if (ev.kind !== 'status') return
  if (revealedSid) void loadMine().catch(() => {})
})

watch(pushActive, (on) => {
  if (!on && revealedSid) revealedPoll.restart()
})

function pollRevealed(sid: number) {
  revealedSid = sid
  pollMisses = 0
  if (!pushActive.value) revealedPoll.restart()
}

onMounted(load)

// 同题不同场次也要重新取数，不能沿用上一场的公开状态或草稿。
watch([roundId, pid], () => {
  showWorkbench.value = false
  showSubmitDetail.value = false
  void load()
})
// 轮询生命周期由 usePolling 的 onScopeDispose 接管（v0.37 迁移后不再手工清理）
</script>

<template>
  <div v-loading="loading">
      <!-- v0.79 题面专注模式：stmtFocus 时独立头与右栏让位，题面铺满。
           v0.80 用户拍板：统一头卡收进主列（不再 standalone 横跨全宽），副列留给功能卡；
           v0.90 收编 ProblemHeadCard（与题库/作业做题页同一实现），meta=时间段+状态、sub=OI 赛制提示 -->
      <PageShell v-if="round && problem" :hide-aside="stmtFocus">
      <ProblemHeadCard v-if="!stmtFocus" :crumbs="crumbItems" :problem-ids="(round.problems ?? []).map((p) => p.id)" :current-pid="pid" @select="goProblem">
        <template #meta>
          <span class="rtime">{{ fmtDate(round.start) }} ~ {{ fmtDate(round.end) }}</span>
          <span class="sub-status" :class="running ? 'blue' : 'gray'"><span class="dot" :class="running ? 'blue' : 'gray'"></span>{{ statusText }}</span>
        </template>
        <template v-if="!revealed" #sub>
          <span class="rtime">OI 赛制：赛时只记录提交次数，不出分</span>
        </template>
      </ProblemHeadCard>

      <ProblemStatement :problem="problem" @favorite="setFavorite" :hide-favorite="!ended || !round.published" :file-io="round.file_io" />

      <!-- 客观题（v0.9.3）：作答区内联在题面下方；仅在赛中进行中可交 -->
      <ObjectiveAnswer
        v-if="isObjective && problem.questions?.length"
        :questions="problem.questions"
        :disabled="!running"
        :disabled-reason="running ? '' : `${name}未在进行中`"
        :submitting="submitting"
        @submit="handleObjectiveSubmit"
      />

      <ObjectiveSolutionCard
        v-if="isObjective && problem.questions_full?.length"
        :questions="problem.questions_full"
      />

      <template #aside>
        <!-- 管理卡（v0.90 收编 ProblemMaintainCard，与题库/作业做题页同一实现）：编辑直达 -->
        <ProblemMaintainCard v-if="problem.can_edit_statement" :problem-id="pid" />

        <!-- 本题操作（用户拍板改造）：「我的提交」「所有代码」按钮退役——我的提交独立成
             mini 卡（题库同款卡片语言，点行开弹窗），榜单改比赛结束后全员可见（原所有代码
             仅 admin 恒显，赛时不下开防作弊） -->
        <RailCard class="aside-card">
          <template #title>
            <TipLabel
              label="本题操作"
              :tip="!revealed
                ? 'OI 赛制：赛时只记录提交次数不出分；「我的提交」卡仅显示已记录，可点开查看自己的代码'
                : undefined"
            />
          </template>
          <div class="entry-actions">
            <template v-if="showSubmitWays && !isObjective">
              <el-tooltip
                :disabled="!noCases"
                content="本题暂无数据，无法评测。请联系管理员上传数据"
                placement="top"
              >
                <el-button type="primary" style="width: 100%" :disabled="!running || noCases" @click="showSubmit = true">
                  提交
                </el-button>
              </el-tooltip>
              <el-tooltip
                v-if="!isObjective"
                :disabled="!noCases"
                content="本题暂无数据，无法评测。请联系管理员上传数据"
                placement="top"
              >
                <el-button style="width: 100%" :disabled="!running || noCases" @click="showWorkbench = true">
                  在线编程
                </el-button>
              </el-tooltip>
            </template>
            <el-tooltip
              v-if="ended"
              content="比赛结束后可查看本题的全部提交榜单"
              placement="top"
            >
              <el-button style="width: 100%" @click="showOthers = true">榜单</el-button>
            </el-tooltip>
            <div v-if="!running" class="hint center">{{ name }}未在进行中</div>
          </div>
        </RailCard>

        <!-- 我的提交 mini 卡（题库同款）：近 3 条，未揭榜状态位「已记录」，点行直达详情 -->
        <MySubmissionsMiniCard
          v-if="userStore.token"
          :rows="(mine as unknown as Submission[])"
          :masked="!revealed"
          @open="openMine"
        />

        <!-- 答案解析（v0.23）：视频讲解默认可看，文字题解满分∨老师门槛，两钮同款白底黑字；
             比赛/考试隐藏期（未揭榜）整卡不显示 -->
        <RailCard
          v-if="revealed && (problem.solution_video_url || problem.can_view_solutions)"
          title="答案解析"
          class="aside-card"
        >
          <div class="entry-actions">
            <el-button v-if="problem.solution_video_url" style="width: 100%" @click="showVideo = true">
              视频讲解
            </el-button>
            <el-button v-if="problem.can_view_solutions" style="width: 100%" @click="router.push(`/problems/${pid}/solution`)">
              文字题解
            </el-button>
          </div>
        </RailCard>
      </template>
    </PageShell>

    <template v-if="round && problem">
      <SubmitDialog
        v-if="!isObjective"
        v-model="showSubmit"
        :title="`#${problem.id} ${problem.title}`"
        :submitting="submitting"
        :initial-code="isFunction ? funcTemplate : undefined"
        :lang-only="isFunction ? 'cpp' : isInteractive ? ['cpp', 'c'] : undefined"
        @submit="handleSubmit"
      />


      <CodeWorkbench
        v-model="showWorkbench"
        @favorite="setFavorite"
        :hide-favorite="!ended || !round.published"
        :draft-scope="`${kind}:${roundId}`"
        :title="`#${problem.id} ${problem.title}`"
        :problem="problem"
        :file-io="round.file_io"
        :submitting="submitting"
        :initial-code="isFunction ? funcTemplate : undefined"
        :lang-only="isFunction ? 'cpp' : isInteractive ? ['cpp', 'c'] : undefined"
        @submit="handleSubmit"
      />

      <!-- 视频讲解弹窗（v0.90 收编 ProblemVideoDialog 与题库页共用） -->
      <ProblemVideoDialog v-model="showVideo" :url="problem.solution_video_url" />

      <AllCodesDialog v-if="problem" v-model="showOthers" :problem-id="problem.id" :problem-title="problem.title" />

      <!-- 我的提交（v0.90 收敛进 MySubmissionsDialog 赛时模式）：外部注入场内提交列表，
           隐藏期不出分（状态列「已记录」/耗时内存横杠/详情裁测试点与 AI），点行看自己代码 -->
      <MySubmissionsDialog v-model="showMine" :initial-row="initialSubmission" :problem-id="pid" :rows="mine" :revealed="revealed" />

    <!-- 递交即弹窗（v0.98）：非隐藏场次本次提交状态全程跟随 -->
    <SubmissionDetailDialog v-model="showSubmitDetail" :submission-id="submitDetailId" />
    </template>
  </div>
</template>

<style scoped>
/* v3 .rtime：--soj-fs-12 弱化说明（头卡 meta/sub 插槽内容，样式随定义方作用域） */
.rtime {
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-3);
}

.hint {
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  line-height: 1.7;
  margin: var(--soj-sp-10) 0 0;
}

.center {
  text-align: center;
}
</style>
