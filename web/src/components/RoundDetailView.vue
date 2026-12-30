<script setup lang="ts">
// 考试与比赛共用详情布局。状态、可见题目和成绩权限以服务端返回为准。
import { computed, onMounted, ref } from 'vue'
import { useRoundClock } from '@/composables/useRoundClock'
import { answerProgress, roundBoundary, roundTimePercent, durationMinutes, scopedProblemPath } from '@/utils/study'
import RoundCountdown from '@/components/study/RoundCountdown.vue'
import { contestDisplay } from '@/utils/contestDisplay'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

import { contestApi, examApi, type RoundKind } from '@/api'
import { downloadFile } from '@/api/download'
import { judgeQueueApi } from '@/api/judgeQueue'
import AiSummaryDialog from '@/components/AiSummaryDialog.vue'
import EditRoundDialog from '@/components/EditRoundDialog.vue'
import RoundTime from '@/components/study/RoundTime.vue'
import AnswerProgress from '@/components/study/AnswerProgress.vue'
import { roundCrumbs } from '@/utils/crumbs'
import StudyHeader from '@/components/study/StudyHeader.vue'
import { BookOpen, FileCode2 } from 'lucide-vue-next'
import MdView from '@/components/MdView.vue'
import PageShell from '@/components/PageShell.vue'
import ProblemTable from '@/components/problem/ProblemTable.vue'
import RailCard from '@/components/RailCard.vue'
import { buildRoundBoard } from '@/components/score/adapters'
import ScoreBoardDialog from '@/components/score/ScoreBoardDialog.vue'
import ScoreSummaryCard from '@/components/score/ScoreSummaryCard.vue'
import type { ScoreBoardView } from '@/components/score/types'
import UserSubmissionsDialog from '@/components/score/UserSubmissionsDialog.vue'
import { useTagTreeStore } from '@/stores/tagtree'
import { useSiteStore } from '@/stores/site'
import { useUserStore } from '@/stores/user'
import { fmtDate } from '@/utils/format'
import type { ContestDetail, LeaderRow, Submission } from '@/types'
import { defineAsyncComponent } from 'vue'
// 讨论弹窗按需加载（加载优化批）：不点开不下载讨论 chunk
const DiscussDialog = defineAsyncComponent(() => import('@/components/discuss/DiscussDialog.vue'))

const props = defineProps<{ kind: RoundKind }>()

const route = useRoute()
const router = useRouter()
const site = useSiteStore()
const userStore = useUserStore()
const tagStore = useTagTreeStore()

const api = computed(() => (props.kind === 'exam' ? examApi : contestApi))
const name = computed(() => (props.kind === 'exam' ? '考试' : '比赛'))
const round = ref<ContestDetail | null>(null)
const loading = ref(true)
const leaders = ref<LeaderRow[]>([])
const leadersLoading = ref(false)
const myUid = ref<number | null>(null)
const showScoreBoard = ref(false)
const showDiscuss = ref(false)

// 榜单单元格点看用户提交明细：组织者本人 ∨「查看用户提交明细」∨「查看比赛/考试成绩表详情」
const canInspectSubs = computed(
  () =>
    !!round.value?.is_organizer ||
    userStore.can('submission.view.user') ||
    userStore.can('contest.score.detail'),
)
const scoreBoard = computed<ScoreBoardView | null>(() => {
  if (!round.value) return null
  return buildRoundBoard(props.kind, round.value, leaders.value, canInspectSubs.value)
})
const scoreTitle = computed(() => (round.value ? `成绩表 · ${round.value.title}` : '成绩表'))
const showUserSubs = ref(false)
const userSubsLoading = ref(false)
const userSubs = ref<Submission[]>([])
const userSubsTitle = ref('')

let inspection = 0
async function openUserSubs(uid: number, uname: string, pid: number, ptitle: string) {
  const request = ++inspection
  userSubs.value = []
  showUserSubs.value = true
  userSubsLoading.value = true
  userSubsTitle.value = `${uname} · ${ptitle}`
  try {
    const r = await api.value.userSubmissions(Number(route.params.id), pid, uid)
    if (request === inspection) userSubs.value = r.list
  } finally {
    if (request === inspection) userSubsLoading.value = false
  }
}

function inspectCell(payload: { uid: number; name: string; pid: number; title: string }) {
  openUserSubs(payload.uid, payload.name, payload.pid, payload.title)
}

const showEditRound = ref(false)
const editMode = ref<'full' | 'problems'>('full')

function openEdit(mode: 'full' | 'problems') {
  editMode.value = mode
  showEditRound.value = true
}

const changeAt = computed(() => roundBoundary(round.value))
const now = useRoundClock(() => changeAt.value, load)
const personal = computed(() => answerProgress(round.value?.problems ?? [], round.value?.result_hidden))
const isAnswering = computed(() => !!userStore.token && round.value?.participant && round.value.status !== 'scheduled' && personal.value.total > 0)
const myRank = computed(() => boardVisible.value ? leaders.value.find(row => row.uid === myUid.value)?.rank : null)
const timeTitle = computed(() => {
  if (round.value?.status === 'scheduled') return props.kind === 'exam' ? '距离开考' : '距离开赛'
  return round.value?.status === 'running' ? '剩余时间' : name.value + '已结束'
})

const resultHint = computed(() => {
  const r = round.value
  if (!r) return ''
  if (r.published) return '成绩已公开'
  if (r.status === 'ended') {
    return r.hidden_until && Date.parse(r.hidden_until) > now.value
      ? `成绩将于 ${fmtDate(r.hidden_until)} 公开`
      : '成绩尚未公开'
  }
  if (r.status === 'scheduled') return r.hide_during ? '答题期间只显示提交状态' : '答题期间可查看评测结果'
  return r.result_hidden ? '当前只显示提交状态，成绩暂不公开' : '当前可以查看评测结果'
})

// 同一场的题目表和成绩表使用同一路径。已公开的考试在题面内切换为练习模式。
function problemHref(row: { id: number; contest_id?: number }) {
  return scopedProblemPath(row, { kind: props.kind, id: Number(route.params.id) })
}

const boardVisible = computed(() => {
  const c = round.value
  if (!c || !userStore.token) return false
  if (props.kind === 'exam' && !c.participant) return false
  if (c.is_organizer) return true
  if (!userStore.can('contest.score.view')) return false
  if (!c.scoreboard) return false
  return c.published || (c.status === 'running' && !c.hide_during)
})

let revision = 0
async function load() {
  const current = ++revision
  leadersLoading.value = true
  const id = Number(route.params.id)
  try {
    const data = await api.value.detail(id)
    if (current !== revision || Number(route.params.id) !== id) return
    round.value = data
    if (boardVisible.value) {
      await loadLeaders()
    } else {
      leaders.value = []
      showScoreBoard.value = false
      showUserSubs.value = false
    }
  } catch {
    if (current !== revision || Number(route.params.id) !== id || round.value) return
    router.replace(props.kind === 'exam' ? '/classes' : '/contests')
  } finally {
    if (current === revision) {
      loading.value = false
      leadersLoading.value = false
    }
  }
}

async function loadLeaders() {
  if (!boardVisible.value || !round.value) return
  const data = round.value
  leadersLoading.value = true
  try {
    const rows = await api.value.leaderboard(data.id)
    if (round.value === data && boardVisible.value) leaders.value = rows
  } catch {
    if (round.value === data) leaders.value = []
  } finally {
    if (round.value === data) leadersLoading.value = false
  }
}

// 成绩导出 CSV（v0.5.6）：仅组织者可见；服务端现算榜单，列含排名/昵称/各题得分/总分
const exporting = ref(false)
async function exportCsv() {
  if (!round.value) return
  exporting.value = true
  try {
    await downloadFile(`/${props.kind}s/${round.value.id}/export`, `${round.value.title}.csv`)
  } finally {
    exporting.value = false
  }
}

// AI 生成考试总结（v0.97，组织者/root；点名表勾选 → 生成；入口按钮仅考试挂，比赛无此需求）
const showSummary = ref(false)
async function loadSummaryStudents() {
  if (!round.value) return []
  return (await api.value.rollcall(round.value.id)).list
}
async function generateSummary(style: string, uids: number[], notes: string) {
  if (!round.value) return ''
  const r = await api.value.generateSummary(round.value.id, style, uids, notes)
  return r.summary
}

async function remove() {
  if (!round.value) return
  try {
    await ElMessageBox.confirm(
      `确定删除${name.value}「${round.value.title}」吗？删除后不可恢复！`,
      '⚠️ 危险操作：确认删除',
      { type: 'error', confirmButtonText: '确认删除', cancelButtonText: '取消', confirmButtonType: 'danger' },
    )
  } catch {
    return
  }
  await api.value.remove(round.value.id)
  ElMessage.success('已删除')
  // 删除后回退：比赛回赛事列表；考试回所属班级
  router.push(props.kind === 'exam' ? `/classes/${round.value.class_id}?tab=exams` : '/contests')
}

// 批量重测（v0.7.1）：本场全部已出结果的提交低优先级重排队，不挤占学生新提交
const rejudgeAllRunning = ref(false)
async function rejudgeAll() {
  const r = round.value
  if (!r || rejudgeAllRunning.value) return
  try {
    await ElMessageBox.confirm(
      `将把本场${name.value}所有已出结果的提交重新评测（低优先级，不影响学生新提交的评测顺序），确定？`,
      '批量重测',
      { type: 'warning', confirmButtonText: '批量重测', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  rejudgeAllRunning.value = true
  try {
    const res = await judgeQueueApi.rejudgeRound(props.kind, r.id)
    ElMessage.success(res.count > 0 ? `已加入重测队列：${res.count} 条` : '本场没有可重测的提交')
  } finally {
    rejudgeAllRunning.value = false
  }
}

onMounted(() => {
  tagStore.ensure() // 标签名映射异步就绪，题目表标签列响应式跟随
  if (userStore.token) {
    // uid 已随登录持久化在 store（v0.37 去掉挂载时白拉一次 /me 的往返）
    myUid.value = userStore.uid
  }
  load()
})
</script>

<template>
  <div v-loading="loading">
    <PageShell v-if="round" aside-id="study-tools">
      <StudyHeader
        :rail-label="round.is_organizer ? name + '管理' : name + '信息'"
        :kind="kind" :title="round.title"
        :crumbs="roundCrumbs(kind, round)"
      >
        <template #badges>
          <span class="contest-state" :class="round.status">
            {{ contestDisplay[round.status].label }}
          </span>
        </template>
        <template #meta>
          <span><BookOpen />{{ name }} · {{ round.problems?.length ?? round.problem_count }} 题</span>
          <RoundTime :start="round.start" :end="round.end" />
          <span v-if="round.file_io"><FileCode2 />文件 IO</span>
        </template>
        <MdView v-if="round.intro" :html="round.intro_html ?? ''" />
        <p v-if="round.status !== 'ended'" class="result-hint">
          {{ resultHint }}
        </p>
      </StudyHeader>

      <el-card>
        <template #header>
          <div class="head">
            <span>{{ name }}题目</span>
            <span v-if="isAnswering" class="submitted">已提交 {{ personal.submitted }} / {{ personal.total }} 题</span>
          </div>
        </template>
        <ProblemTable
          v-if="round.problems?.length"
          :rows="round.problems"
          sequence
          :hide-meta="round.meta_hidden"
          :show-rate="!round.result_hidden"
          :show-status="!!userStore.token"
          clickable
          :title-to="problemHref"
          @row-click="row => router.push(problemHref(row))"
        />
        <el-alert
          v-else
          :title="round.status === 'scheduled' ? `${name}开始后可查看题目` : '暂无可见题目'"
          type="info"
          :closable="false"
        />
      </el-card>

      <template #aside>
        <!-- 管理卡（v0.7.4 精简）：编辑说明与三个场景开关并入编辑弹窗，仅剩动作按钮 -->
        <RailCard v-if="round.is_organizer" :title="`${name}管理`" class="aside-card">
          <div class="entry-actions">
            <el-button type="primary" style="width: 100%" @click="openEdit('full')">编辑{{ name }}</el-button>
            <el-button style="width: 100%" @click="openEdit('problems')">调整题目</el-button>
            <el-button v-if="kind === 'exam'" style="width: 100%" @click="showSummary = true">AI 生成总结</el-button>
            <el-button style="width: 100%" :loading="rejudgeAllRunning" @click="rejudgeAll">重测本场提交</el-button>
            <!-- 代码查重（v0.104.12）：本场全部提交（含未公开），范围权限同本卡（组织者 / root） -->
            <el-button style="width: 100%" @click="router.push(`/similarity?kind=round&round=${kind}&id=${round.id}`)">代码查重</el-button>
            <el-button v-if="round.deletable" type="danger" style="width: 100%" @click="remove">删除{{ name }}</el-button>
          </div>
        </RailCard>

        <RailCard :title="timeTitle" class="aside-card time-card">
          <template #actions>
            <el-button size="small" type="primary" link :loading="leadersLoading" @click="load">刷新</el-button>
          </template>
          <RoundCountdown v-if="round.status !== 'ended'" :ms="changeAt - now" :running="round.status === 'running'" />
          <template v-if="round.status === 'running'">
            <div class="soj-pbar"><i :style="{ width: roundTimePercent(round, now) + '%' }" /></div>
            <div class="timeline">
              <span>已进行 {{ Math.floor(roundTimePercent(round, now)) }}%</span>
              <span>共 {{ durationMinutes(round.start, round.end) }} 分钟</span>
            </div>
          </template>
          <div v-else class="timeline">
            <span>开始</span><time :datetime="round.start">{{ fmtDate(round.start) }}</time>
            <span>结束</span><time :datetime="round.end">{{ fmtDate(round.end) }}</time>
          </div>
          <p v-if="round.status === 'ended'" class="study-rail-note" :class="{ published: round.published }">{{ resultHint }}</p>
          <p v-else-if="round.hidden_until" class="study-rail-note">赛后成绩隐藏至 {{ fmtDate(round.hidden_until) }}</p>
        </RailCard>
        <AnswerProgress v-if="isAnswering && personal.result" title="我的成绩" :progress="personal" :rank="myRank" />
        <ScoreSummaryCard
          v-if="boardVisible"
          class="aside-card"
          :board="scoreBoard"
          :loading="leadersLoading"
          :visible="true"
          :my-uid="myUid"
          :can-refresh="true"
          @open="showScoreBoard = true"
          @refresh="load"
        />
        <RailCard v-if="kind === 'contest' && site.discussContestEnabled" class="aside-card" title="比赛讨论">
          <p class="study-rail-note">
            {{ round.status === 'ended' ? '比赛已结束，欢迎交流解题思路。' : '比赛期间可向组织者提问，提问默认仅组织者可见。' }}
          </p>
          <el-button class="rail-action discuss-link" @click="showDiscuss = true">进入讨论区</el-button>
        </RailCard>
      </template>
    </PageShell>

    <!-- 比赛讨论弹窗（v0.24；showDiscuss 条件配合异步组件实现真延迟） -->
    <DiscussDialog
      v-if="showDiscuss && round && kind === 'contest'"
      v-model="showDiscuss"
      scope="contest"
      :scope-id="round.id"
      :title="`${round.title} · 讨论`"
    />

    <EditRoundDialog
      v-if="round"
      v-model="showEditRound"
      :kind="kind"
      :round="round"
      :mode="editMode"
      @saved="load"
    />

    <ScoreBoardDialog
      v-model="showScoreBoard"
      :board="scoreBoard"
      :title="scoreTitle"
      :loading="leadersLoading"
      :can-export="!!round?.is_organizer"
      :exporting="exporting"
      :my-uid="myUid"
      @refresh="load"
      @export="exportCsv"
      @inspect="inspectCell"
    />

    <UserSubmissionsDialog
      v-model="showUserSubs"
      :title="`提交明细 · ${userSubsTitle}`"
      :loading="userSubsLoading"
      :list="userSubs"
      :debug-source="kind === 'exam' && round?.published ? { exam_id: round.id } : undefined"
    />

    <AiSummaryDialog v-model="showSummary" :scene="name" :load-students="loadSummaryStudents" :generate="generateSummary" />
  </div>
</template>

<style scoped>
.submitted { font-size: var(--soj-fs-13); color: var(--soj-blue-deep); }
.discuss-link { margin-top: var(--soj-sp-12); }
.result-hint {
  font-size: var(--soj-fs-13);
  margin: 0;
  color: var(--soj-ink-2);
  line-height: 1.6;
}

.soj-pbar { margin-top: var(--soj-sp-10); }
.timeline {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: var(--soj-sp-8) var(--soj-sp-14);
  font-size: var(--soj-fs-14);
  color: var(--soj-ink-3);
}

.timeline > :nth-child(even) {
  text-align: right;
  color: var(--soj-ink-2);
  font-variant-numeric: tabular-nums;
}

.soj-countdown ~ .timeline, .timeline + p { margin-top: var(--soj-sp-12); }
.published { color: var(--soj-teal-deep); }
</style>
