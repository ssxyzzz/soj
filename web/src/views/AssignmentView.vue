<script setup lang="ts">
// 标题展示说明，个人成绩与班级成绩表按查看权限分别呈现。
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

import { assignmentApi, problemApi } from '@/api'
import { downloadFile } from '@/api/download'
import AiSummaryDialog from '@/components/AiSummaryDialog.vue'
import MdEditor from '@/components/MdEditor.vue'
import { BookOpen, CalendarDays } from 'lucide-vue-next'
import { assignmentCrumbs } from '@/utils/crumbs'
import StudyHeader from '@/components/study/StudyHeader.vue'
import AnswerProgress from '@/components/study/AnswerProgress.vue'
import { assignmentProblemRoute, answerProgress } from '@/utils/study'
import ProblemPicker from '@/components/ProblemPicker.vue'
import CopyFromListButton from '@/components/CopyFromListButton.vue'
import FoldNotice from '@/components/FoldNotice.vue'
import { fmtDay } from '@/utils/format'
import PageShell from '@/components/PageShell.vue'
import ProblemTable from '@/components/problem/ProblemTable.vue'
import RailCard from '@/components/RailCard.vue'
import { buildAssignmentBoard } from '@/components/score/adapters'
import ScoreBoardDialog from '@/components/score/ScoreBoardDialog.vue'
import ScoreSummaryCard from '@/components/score/ScoreSummaryCard.vue'
import type { ScoreBoardView } from '@/components/score/types'
import UserSubmissionsDialog from '@/components/score/UserSubmissionsDialog.vue'
import { useTagTreeStore } from '@/stores/tagtree'
import { useUserStore } from '@/stores/user'
import { MAX_CONTENT_BYTES, contentBytes } from '@/utils/md'
import type { AssignmentDetail, PickedProblem, ProgressRow, Submission } from '@/types'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const tagStore = useTagTreeStore()

const assignment = ref<AssignmentDetail | null>(null)
const loading = ref(true)
const progress = ref<ProgressRow[]>([])
const progressLoading = ref(false)

// 右列管理卡：调整题目弹窗（题库选题 + 拖动排序 + 快速删除，一次保存）
const showAdjust = ref(false)
const savingOrder = ref(false)
const editList = ref<PickedProblem[]>([])

// 从题单复制（v0.18.3 拍板 7）：拍平合并进已选（按题号去重），隐藏题提示跳过数量
function mergeFromList(items: { id: number; title: string }[], skippedHidden: number) {
  const have = new Set(editList.value.map((p) => p.id))
  let added = 0
  for (const it of items) {
    if (!have.has(it.id)) {
      editList.value.push({ id: it.id, title: it.title })
      added++
    }
  }
  ElMessage.success(`已复制 ${added} 题${skippedHidden ? `，跳过隐藏/重复 ${skippedHidden} 题` : ''}`)
}

// 编辑作业（v0.7.4：名称 + 说明 + 删作业收进同一弹窗，「编辑说明」入口取消）
const showEdit = ref(false)
const savingEdit = ref(false)
const editTitle = ref('')
const editIntro = ref('')

const myUid = ref<number | null>(null)
const showScoreBoard = ref(false)

// 完成情况单元格点看用户提交明细：老师（作业可管理）∨「查看用户提交明细」权限位
const canInspectSubs = computed(
  () => !!assignment.value?.manageable || userStore.can('submission.view.user'),
)

// 排名列：老师（可管理）∨「查看班级作业成绩表」权限位（全班视角）时展示；
// 行数（全班 / 只自己）由服务端按同一权限判定下发，这里只对齐排名列显隐
const showRank = computed(
  () => !!assignment.value?.manageable || userStore.can('assignment.score.view'),
)

const scoreBoard = computed<ScoreBoardView | null>(() => {
  if (!assignment.value) return null
  return buildAssignmentBoard(assignment.value, progress.value, canInspectSubs.value, showRank.value)
})
const scoreTitle = computed(() => (assignment.value ? `成绩表 · ${assignment.value.title}` : '成绩表'))

const problemTotal = computed(() => assignment.value?.problems?.length ?? 0)

const personal = computed(() => answerProgress(assignment.value?.problems ?? []))

async function load() {
  if (progressLoading.value) return
  const id = Number(route.params.id)
  progressLoading.value = true
  try {
    const [detail, rows] = await Promise.all([
      assignmentApi.detail(id),
      userStore.token ? assignmentApi.progress(id).catch(() => []) : [],
    ])
    if (Number(route.params.id) !== id) return
    assignment.value = detail
    progress.value = rows
  } catch {
    if (!assignment.value) router.replace('/classes')
  } finally {
    loading.value = false
    progressLoading.value = false
  }
}

// 成绩导出 CSV（v0.5.6）：服务端按成员清单现算进度；文件名以服务端 Content-Disposition 为准
const exporting = ref(false)
async function exportCsv() {
  if (!assignment.value) return
  exporting.value = true
  try {
    await downloadFile(`/assignments/${assignment.value.id}/export`, `${assignment.value.title}.csv`)
  } finally {
    exporting.value = false
  }
}

// AI 生成作业总结（v0.97，班级管理员）：点名表勾选 → 弹窗复制即走，不落库
const showSummary = ref(false)
async function loadSummaryStudents() {
  if (!assignment.value) return []
  return (await assignmentApi.rollcall(assignment.value.id)).list
}
async function generateSummary(style: string, uids: number[], notes: string) {
  if (!assignment.value) return ''
  const r = await assignmentApi.generateSummary(assignment.value.id, style, uids, notes)
  return r.summary
}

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
    if (!assignment.value) return
    const r = await assignmentApi.userSubmissions(assignment.value.id, pid, uid)
    if (request === inspection) userSubs.value = r.list
  } finally {
    if (request === inspection) userSubsLoading.value = false
  }
}

function inspectCell(payload: { uid: number; name: string; pid: number; title: string }) {
  openUserSubs(payload.uid, payload.name, payload.pid, payload.title)
}

// 收藏星（v0.89 铺开）：toggle 后按返回态回写行；不乐观更新，失败拦截器统一 toast；
// 在途锁防连点双翻转（与题库/题单同款范式）
const favBusy = ref(false)
async function onToggleFavorite(row: { id: number }) {
  if (favBusy.value) return
  favBusy.value = true
  try {
    const res = await problemApi.toggleFavorite(row.id)
    const target = assignment.value?.problems.find((p) => p.id === row.id)
    if (target) target.favorite = res.favorited
  } catch {
    /* 失败已 toast，星标保持原态 */
  } finally {
    favBusy.value = false
  }
}

function problemHref(row: { id: number; contest_id?: number; exam_id?: number }) {
  return assignmentProblemRoute(Number(route.params.id), row)
}

// ---- 编辑作业 / 删作业 ----
function openEdit() {
  if (!assignment.value) return
  editTitle.value = assignment.value.title
  editIntro.value = assignment.value.intro || ''
  showEdit.value = true
}

async function saveEdit() {
  if (!assignment.value) return
  if (!editTitle.value.trim()) {
    ElMessage.warning('作业名称不能为空')
    return
  }
  if (contentBytes(editIntro.value) > MAX_CONTENT_BYTES) {
    ElMessage.error('作业说明过长（上限 256KB）')
    return
  }
  savingEdit.value = true
  try {
    await assignmentApi.update(assignment.value.id, {
      title: editTitle.value.trim(),
      intro: editIntro.value,
    })
    ElMessage.success('作业已保存')
    showEdit.value = false
    await load()
  } finally {
    savingEdit.value = false
  }
}

// ---- 调整题目弹窗（v0.7.3 起用统一选题器 ProblemPicker） ----
function openAdjust() {
  if (!assignment.value) return
  const source = assignment.value.edit_problems ?? assignment.value.problems
  editList.value = source.map((p) => ({ id: p.id, title: p.title }))
  showAdjust.value = true
}

async function saveOrder() {
  if (!assignment.value) return
  savingOrder.value = true
  try {
    await assignmentApi.setProblems(assignment.value.id, editList.value.map((p) => p.id))
    ElMessage.success('题目清单已保存')
    showAdjust.value = false
    await load()
  } finally {
    savingOrder.value = false
  }
}

async function removeAssignment() {
  if (!assignment.value) return
  try {
    await ElMessageBox.confirm(
      `确定删除此次作业「${assignment.value.title}」吗？删除后不可恢复！`,
      '⚠️ 危险操作：确认删除',
      { type: 'error', confirmButtonText: '确认删除', cancelButtonText: '取消', confirmButtonType: 'danger' },
    )
  } catch {
    return
  }
  await assignmentApi.remove(assignment.value.id)
  ElMessage.success('作业已删除')
  showEdit.value = false
  router.push(`/classes/${assignment.value.class_id}`)
}

onMounted(() => {
  tagStore.ensure() // 标签名映射异步就绪，题目表标签列响应式跟随
  if (userStore.token) {
    myUid.value = userStore.uid // uid 已随登录持久化（v0.37 去掉白拉的 /me）
  }
  load()
})
</script>

<template>
  <div v-loading="loading">
    <PageShell v-if="assignment" aside-id="study-tools">
      <StudyHeader
        :rail-label="assignment.manageable ? '管理与成绩' : userStore.token ? '完成情况' : ''"
        kind="assignment" :title="assignment.title"
        :crumbs="assignmentCrumbs(assignment)"
      >
        <template #meta>
          <span><BookOpen />作业 · {{ problemTotal }} 题</span>
          <time :datetime="assignment.created_at"><CalendarDays />{{ fmtDay(assignment.created_at) }} 发布</time>
        </template>
        <FoldNotice v-if="assignment.intro" id="work-notice" :html="assignment.intro_html ?? ''" />
      </StudyHeader>

      <el-card class="block">
        <template #header>作业题目</template>
        <ProblemTable
          v-if="problemTotal"
          :rows="assignment.problems"
          sequence
          :show-status="!!userStore.token"
          favorite
          clickable
          :title-to="problemHref"
          @row-click="row => router.push(problemHref(row))"
          @toggle-favorite="onToggleFavorite"
        />
        <el-empty v-else description="作业里还没有题目" :image-size="60" />
      </el-card>

      <template #aside>
        <!-- 管理卡（v0.7.4 精简）：编辑说明与删作业收进编辑弹窗 -->
        <RailCard v-if="assignment.manageable" title="作业管理" class="aside-card">
          <div class="entry-actions">
            <el-button type="primary" style="width: 100%" @click="openEdit">编辑作业</el-button>
            <el-button style="width: 100%" @click="openAdjust">调整题目</el-button>
            <el-button style="width: 100%" @click="showSummary = true">AI 生成总结</el-button>
            <!-- 代码查重（v0.104.12）：本班成员在作业各题上的提交，范围权限同本卡 -->
            <el-button style="width: 100%" @click="router.push(`/similarity?kind=assignment&id=${assignment.id}`)">代码查重</el-button>
          </div>
        </RailCard>

        <AnswerProgress
          v-if="userStore.token" title="完成情况" :progress="personal" :loading="progressLoading"
          :refresh="!showRank" :details="!showRank" @refresh="load" @open="showScoreBoard = true"
        />
        <ScoreSummaryCard
          v-if="userStore.token && showRank"
          class="aside-card"
          :board="scoreBoard"
          :loading="progressLoading"
          :visible="true"
          empty-text="登录后查看成绩"
          :my-uid="myUid"
          :can-refresh="true"
          @open="showScoreBoard = true"
          @refresh="load"
        />
      </template>
    </PageShell>

    <el-dialog v-model="showEdit" title="编辑作业" width="960" top="5vh">
      <el-form label-position="top" class="teaching-form">
        <el-form-item label="作业名称" required>
          <el-input v-model="editTitle" maxlength="64" />
        </el-form-item>
        <el-form-item label="作业说明">
          <MdEditor class="study-editor" v-model="editIntro" height="150px" variant="compact" />
        </el-form-item>
      </el-form>
      <template #footer>
        <div class="edit-footer">
          <el-button type="danger" @click="removeAssignment">删除作业</el-button>
          <div>
            <el-button @click="showEdit = false">取消</el-button>
            <el-button type="primary" :loading="savingEdit" @click="saveEdit">保存</el-button>
          </div>
        </div>
      </template>
    </el-dialog>

    <el-dialog v-model="showAdjust" title="调整作业题目" width="960" top="5vh">
      <ProblemPicker v-model="editList">
        <template #actions>
          <CopyFromListButton @merge="mergeFromList" />
        </template>
      </ProblemPicker>
      <template #footer>
        <el-button @click="showAdjust = false">取消</el-button>
        <el-button type="primary" :loading="savingOrder" @click="saveOrder">保存</el-button>
      </template>
    </el-dialog>

    <ScoreBoardDialog
      v-model="showScoreBoard"
      :board="scoreBoard"
      :title="scoreTitle"
      :loading="progressLoading"
      :can-export="!!assignment?.manageable"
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
      :debug-source="assignment ? { assignment_id: assignment.id } : undefined"
      empty-text="该学生在此题没有提交"
    />

    <AiSummaryDialog v-model="showSummary" scene="作业" :load-students="loadSummaryStudents" :generate="generateSummary" />
  </div>
</template>

<style scoped>
/* 编辑弹窗 footer：删作业靠左，取消/保存靠右 */
.edit-footer {
  display: flex;
  flex-wrap: wrap;
  gap: var(--soj-sp-8);
  justify-content: space-between;
  align-items: center;
  width: 100%;
}
</style>
