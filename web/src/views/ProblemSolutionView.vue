<script setup lang="ts">
// 文字题解独立页（v0.104.4 去弹窗化，替代 SolutionsDialog）：路由 /problems/:id/solution，
// 题目详情页与比赛 / 考试做题页「答案解析」卡的「文字题解」钮跳入。
// 置顶优先 10 条/页；发表 / 编辑就地内联（编辑器嵌在列表位，不再套二层弹窗）；
// 置顶 / 删他人需 solution.manage（列表接口下发 can_manage）。
// 点赞（v0.104.4）：每条题解左票栏「计数 + 拇指」，只有赞、没有踩；再点一次取消。
// 门槛沿用接口、前端不做判定：详情响应的 can_view_solutions 为假即渲染锁态卡（不发
// 列表请求，免一条 403 弹窗）；题目不可见 / 赛事锁题同题目详情页口径重定向。
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { LoaderCircle, Pin, SquarePen, ThumbsUp, Trash2 } from 'lucide-vue-next'

import { problemApi } from '@/api'
import MdEditor from '@/components/MdEditor.vue'
import MdView from '@/components/MdView.vue'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import UserAvatar from '@/components/UserAvatar.vue'
import UserNameLevel from '@/components/UserNameLevel.vue'
import ProblemMaintainCard from '@/components/problem/cards/ProblemMaintainCard.vue'
import ProblemVideoDialog from '@/components/problem/cards/ProblemVideoDialog.vue'
import { useUserStore } from '@/stores/user'
import { fmtDate } from '@/utils/format'
import { roundProblemRoute } from '@/utils/problemLock'
import type { ProblemLockInfo } from '@/utils/problemLock'
import type { ProblemDetail, SolutionItem } from '@/types'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const pid = computed(() => Number(route.params.id))

const problem = ref<ProblemDetail | null>(null)
const loading = ref(true)

const PAGE_SIZE = 10
const solutions = ref<SolutionItem[]>([])
const total = ref(0)
const page = ref(1)
const canManage = ref(false)
const mineId = ref(0) // 当前用户在该题已发布的题解 ID（0 = 未发布；每人每题一篇）
const listLoading = ref(false)

// 编辑态：'new' = 列表顶部发表；数字 = 就地编辑该 id；null = 无
const editing = ref<number | 'new' | null>(null)
const draft = ref('')
const saving = ref(false)
const editLoadingId = ref(0) // 正在取回 md 的那篇（先取回再切编辑态，编辑器不闪空）

const showVideo = ref(false)
const mainEl = ref<HTMLElement>()

const canView = computed(() => !!problem.value?.can_view_solutions)

// 锁态文案：解锁价 > 0 才提玉解锁（玉经济体关闭 / 难度系数为 0 时无此入口）
const lockedText = computed(() =>
  (problem.value?.solution_unlock_price ?? 0) > 0
    ? '该题拿到满分后才能查看题解；未达标的同学可在题目页花玉解锁，首次通过后免费'
    : '该题拿到满分后才能查看题解',
)

function authorName(s: SolutionItem) {
  return s.nickname || `用户${s.uid}`
}

async function load() {
  const id = pid.value
  loading.value = true
  problem.value = null
  editing.value = null
  solutions.value = []
  try {
    const p = await problemApi.detail(id)
    // 竞态守卫：慢响应落地时路由已换题则丢弃
    if (id !== pid.value) return
    const redirect = roundProblemRoute(id, p)
    if (redirect) {
      router.replace(redirect)
      return
    }
    problem.value = p
    if (p.can_view_solutions) await loadSolutions(1)
  } catch (err) {
    if (id !== pid.value) return
    // 隐藏期 404 带锁信息（failData）：引导进赛事做题页；其余（不存在 / 无权可见）回题库
    const lock = (err as Error & { data?: ProblemLockInfo })?.data
    router.replace(roundProblemRoute(id, lock) || '/problems')
  } finally {
    if (id === pid.value) loading.value = false
  }
}

async function loadSolutions(p = 1) {
  listLoading.value = true
  try {
    const r = await problemApi.solutions(pid.value, p, PAGE_SIZE)
    solutions.value = r.list
    total.value = r.total
    canManage.value = r.can_manage
    mineId.value = r.mine_id ?? 0
    page.value = p
  } catch (err) {
    // 403 = 门槛未过（详情放行后状态翻转的极少见情形）：转锁态卡，不留一张空列表
    if ((err as { response?: { status?: number } })?.response?.status === 403 && problem.value) {
      problem.value.can_view_solutions = false
    }
  } finally {
    listLoading.value = false
  }
}

function startCreate() {
  editing.value = 'new'
  draft.value = ''
}

function cancelEdit() {
  editing.value = null
  draft.value = ''
}

// 就地编辑：列表不带 md 正文，先取回单条详情，到手再切编辑态
async function startEdit(s: SolutionItem) {
  if (editLoadingId.value) return
  const id = pid.value
  editLoadingId.value = s.id
  try {
    const d = await problemApi.getSolution(id, s.id)
    // 取回期间换了题或另开了编辑器：丢弃这次响应
    if (id !== pid.value || editing.value !== null) return
    editing.value = s.id
    draft.value = d.content ?? ''
  } catch {
    // 拦截器已提示；停留查看态
  } finally {
    editLoadingId.value = 0
  }
}

// 题解篇幅长，换页后视口多半停在页面底部：把列表头带回视野（顶栏 sticky，留出其高度）
function scrollToListTop() {
  mainEl.value?.scrollIntoView({ block: 'start' })
}

async function changePage(p: number) {
  await loadSolutions(p)
  scrollToListTop()
}

async function save() {
  const sid = editing.value
  if (sid === null) return
  if (!draft.value.trim()) {
    ElMessage.warning('题解内容不能为空')
    return
  }
  saving.value = true
  try {
    if (sid === 'new') {
      await problemApi.postSolution(pid.value, draft.value)
      ElMessage.success('题解已发布')
      editing.value = null
      // 新题解排在未置顶组最前：回第一页即可看到
      await loadSolutions(1)
    } else {
      await problemApi.updateSolution(pid.value, sid, draft.value)
      ElMessage.success('题解已更新')
      editing.value = null
      await loadSolutions(page.value)
    }
  } catch {
    // 拦截器已提示；留在编辑态，草稿不丢
  } finally {
    saving.value = false
  }
}

async function removeSolution(s: SolutionItem) {
  try {
    await ElMessageBox.confirm('确定删除这条题解？删除后不可恢复。', '删除题解', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  await problemApi.deleteSolution(pid.value, s.id)
  ElMessage.success('题解已删除')
  // 删掉本页最后一条且不在首页时退回上一页，免得停在空页
  const fallback = solutions.value.length === 1 && page.value > 1
  await loadSolutions(fallback ? page.value - 1 : page.value)
  if (fallback) scrollToListTop()
}

async function togglePin(s: SolutionItem) {
  await problemApi.pinSolution(pid.value, s.id, !s.pinned)
  // 置顶后该篇排到全列表最前：回第一页让它留在视野里
  const toFirst = !s.pinned && page.value !== 1
  await loadSolutions(s.pinned ? page.value : 1)
  if (toFirst) scrollToListTop()
}

// 点赞 / 取消（幂等 toggle）：同一篇在途期间不重复发；先按预期翻转、响应回来以服务端为准，
// 请求失败回滚（拦截器已提示）
const likeBusy = new Set<number>()
async function toggleLike(s: SolutionItem) {
  if (likeBusy.has(s.id)) return
  likeBusy.add(s.id)
  s.liked = !s.liked
  s.like_count += s.liked ? 1 : -1
  try {
    const r = await problemApi.likeSolution(pid.value, s.id)
    s.liked = r.liked
    s.like_count = r.like_count
  } catch {
    s.liked = !s.liked
    s.like_count += s.liked ? 1 : -1
  } finally {
    likeBusy.delete(s.id)
  }
}

// 同组件实例复用（仅 :id 段变化，如历史记录前进后退切到另一题的题解页）：换题即重载；
// immediate 兼管首屏进入
watch(
  pid,
  (nv, ov) => {
    if (nv !== ov) load()
  },
  { immediate: true },
)
</script>

<template>
  <div v-loading="loading">
    <PageShell v-if="problem">
      <div ref="mainEl" class="sol-main">
        <div class="page-head">
          <div class="kicker">SOLUTION</div>
          <h1 class="page-title">
            文字题解
            <small>P{{ problem.id }} · {{ problem.title }}</small>
          </h1>
        </div>

        <!-- 未达门槛（非满分 / 非老师 / 未玉解锁）直达：锁态卡，不发列表请求 -->
        <el-card v-if="!canView" class="sol-card">
          <el-empty :image-size="80" :description="lockedText">
            <el-button type="primary" @click="router.push(`/problems/${problem.id}`)">返回题目</el-button>
          </el-empty>
        </el-card>

        <el-card v-else class="sol-card">
          <template #header>
            <div class="head">
              <span>题解（{{ total }}）</span>
              <el-button v-if="!mineId && editing !== 'new'" type="primary" @click="startCreate">发表题解</el-button>
            </div>
          </template>

          <div v-loading="listLoading" class="sol-body">
            <!-- 发表：编辑器内联在列表顶部；左票栏留空位，正文左缘与下方各篇对齐 -->
            <div v-if="editing === 'new'" class="sol-item editing">
              <div class="sol-vote" aria-hidden="true"></div>
              <div class="sol-content">
                <div class="sol-meta">
                  <span class="author">发表题解</span>
                </div>
                <MdEditor v-model="draft" variant="compact" height="420px" />
                <div class="edit-foot">
                  <el-button @click="cancelEdit">取消</el-button>
                  <el-button type="primary" :loading="saving" @click="save">发布</el-button>
                </div>
              </div>
            </div>

            <!-- 每条两栏：左票栏（计数 + 拇指）｜ 右内容（作者行 + 正文 / 编辑器） -->
            <div v-for="s in solutions" :key="s.id" class="sol-item" :class="{ editing: editing === s.id }">
              <div class="sol-vote">
                <button
                  type="button"
                  class="like-btn"
                  :class="{ on: s.liked }"
                  :aria-pressed="s.liked"
                  :aria-label="`${s.liked ? '取消点赞' : '点赞'}（${s.like_count}）`"
                  :title="s.liked ? '取消点赞' : '点赞'"
                  @click="toggleLike(s)"
                >
                  <span class="like-count">{{ s.like_count }}</span>
                  <ThumbsUp :size="18" :stroke-width="1.8" />
                </button>
              </div>

              <div class="sol-content">
                <div class="sol-meta">
                  <UserAvatar class="sol-av" :src="s.avatar_url" :name="authorName(s)" />
                  <UserNameLevel
                    class="sol-author"
                    :name="authorName(s)"
                    :level="s.level"
                    :uid="s.uid"
                    :me="s.uid === userStore.uid"
                  />
                  <span class="dim">
                    {{ fmtDate(s.created_at) }}
                    <template v-if="s.updated_at !== s.created_at"> · 已编辑</template>
                  </span>
                  <!-- 置顶标记跟在时间之后（2026-12-07 用户拍板） -->
                  <el-tag v-if="s.pinned" size="small" type="warning">置顶</el-tag>
                  <span v-if="editing !== s.id" class="sol-actions">
                    <button
                      v-if="canManage"
                      type="button"
                      class="act-btn"
                      :title="s.pinned ? '取消置顶' : '置顶'"
                      :aria-label="s.pinned ? '取消置顶' : '置顶'"
                      @click="togglePin(s)"
                    >
                      <Pin :size="15" :stroke-width="1.8" />
                    </button>
                    <button
                      v-if="s.uid === userStore.uid"
                      type="button"
                      class="act-btn"
                      :disabled="editLoadingId === s.id"
                      title="编辑"
                      aria-label="编辑"
                      @click="startEdit(s)"
                    >
                      <LoaderCircle v-if="editLoadingId === s.id" :size="15" class="spin" />
                      <SquarePen v-else :size="15" :stroke-width="1.8" />
                    </button>
                    <button
                      v-if="s.uid === userStore.uid || canManage"
                      type="button"
                      class="act-btn danger"
                      title="删除"
                      aria-label="删除"
                      @click="removeSolution(s)"
                    >
                      <Trash2 :size="15" :stroke-width="1.8" />
                    </button>
                  </span>
                </div>
                <template v-if="editing === s.id">
                  <MdEditor v-model="draft" variant="compact" height="420px" />
                  <div class="edit-foot">
                    <el-button @click="cancelEdit">取消</el-button>
                    <el-button type="primary" :loading="saving" @click="save">保存修改</el-button>
                  </div>
                </template>
                <MdView v-else :html="s.content_html ?? ''" />
              </div>
            </div>

            <!-- 空态只留提示文字；发表入口在卡头（未发布过才出） -->
            <el-empty
              v-if="!listLoading && !solutions.length && editing !== 'new'"
              :image-size="48"
              :description="total ? '本页没有题解' : '还没有题解，快来发第一篇'"
            />
          </div>

          <div v-if="total > PAGE_SIZE" class="pager">
            <el-pagination
              background
              layout="prev, pager, next"
              :total="total"
              :page-size="PAGE_SIZE"
              :current-page="page"
              @current-change="changePage"
            />
          </div>
        </el-card>
      </div>

      <template #aside>
        <ProblemMaintainCard v-if="problem.can_edit_statement" :problem-id="problem.id" />

        <!-- 答案解析：视频讲解与文字题解并列（与题目页同一对入口），回到题目做题 -->
        <RailCard ov="解析" title="答案解析" class="aside-card">
          <div class="entry-actions">
            <el-button v-if="problem.solution_video_url" @click="showVideo = true">视频讲解</el-button>
            <el-button @click="router.push(`/problems/${problem.id}`)">返回题目</el-button>
          </div>
        </RailCard>

        <RailCard ov="说明" title="题解须知" class="aside-card">
          <div class="tips">
            <p>每人每题限一篇题解，可随时编辑自己发布的那篇。</p>
            <p>觉得题解有帮助就点左边的赞，作者会收到通知；再点一次取消。</p>
            <p>本题拿到满分（或老师）才能查看和发表题解；未达标的同学可在题目页花玉解锁，首次通过后免费。</p>
            <p>置顶由持「题解管理」权限的老师操作。</p>
          </div>
        </RailCard>
      </template>
    </PageShell>

    <!-- 视频讲解弹窗（与题目页同一实现） -->
    <ProblemVideoDialog v-model="showVideo" :url="problem?.solution_video_url" />
  </div>
</template>

<style scoped>
/* 换页/置顶回首页时滚到这里：留出 sticky 顶栏与主区上边距 */
.sol-main {
  scroll-margin-top: var(--soj-sticky-top);
}

/* 列表加载遮罩的最小落点：空列表时也有处可转 */
.sol-body {
  min-height: 120px;
}

/* 每条题解两栏：左票栏定宽，右内容占满；minmax(0) 让长代码块在列内滚动、不撑破卡片 */
.sol-item {
  display: grid;
  grid-template-columns: 56px minmax(0, 1fr);
  padding: var(--soj-sp-14) 0;
}

.sol-item + .sol-item {
  border-top: 1px solid var(--soj-line);
}

/* 左票栏：居中贴内容列顶线 */
.sol-vote {
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding-top: var(--soj-sp-2);
}

/* 点赞钮：计数在上、拇指在下；悬停浮主色，已赞 = 主色实心（同题库收藏星标的做法） */
.like-btn {
  display: inline-flex;
  flex-direction: column;
  align-items: center;
  gap: var(--soj-sp-2);
  min-width: 44px;
  padding: var(--soj-sp-6) var(--soj-sp-8);
  border: none;
  border-radius: var(--el-border-radius-base);
  background: transparent;
  color: var(--soj-ink-3);
  font-family: inherit;
  line-height: 1;
  cursor: pointer;
  transition:
    color 0.15s,
    background-color 0.15s;
}

.like-btn:hover,
.like-btn.on {
  color: var(--el-color-primary);
}

.like-btn:hover {
  background: color-mix(in srgb, var(--el-color-primary) 10%, transparent);
}

.like-btn.on svg {
  fill: currentColor;
}

.like-btn:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.like-count {
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-emphasis);
  font-variant-numeric: tabular-nums;
}

/* 右内容列：左侧 hairline 即票栏与正文的界 */
.sol-content {
  min-width: 0;
  padding-left: var(--soj-sp-16);
  border-left: 1px solid var(--soj-line);
}

.sol-meta {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  flex-wrap: wrap;
  margin-bottom: var(--soj-sp-16);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
}

/* 正文以标题开头时，作者行到标题留 24：作者行的下间距与开头标题的上间距会合并（取较大值），
   只靠作者行的 16 分不出标题归属下文；段落开头仍是 16。只认显示态的正文（.sol-content 的
   直接子元素），发表 / 编辑态里编辑器的预览不在此列 */
.sol-content > :deep(.md-view .md-view-body > :is(h1, h2, h3, h4, h5, h6):first-child) {
  margin-top: var(--soj-sp-24);
}

.sol-meta .author {
  font-size: var(--soj-fs-body);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-ink);
}

.sol-av {
  width: 24px;
  height: 24px;
  font-size: var(--soj-fs-12);
}

/* 昵称 + 等级徽章：正文档加粗墨色（徽章形制由 UserNameLevel 自带） */
.sol-author {
  font-size: var(--soj-fs-body);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-ink);
}

.sol-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: var(--soj-sp-4);
}

/* 行内动作钮：纯图标 + 悬停浮色，悬停提示走 title */
.act-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  border: none;
  border-radius: var(--el-border-radius-small);
  background: transparent;
  color: var(--soj-ink-3);
  cursor: pointer;
  transition:
    color 0.15s,
    background-color 0.15s;
}

.act-btn:hover {
  color: var(--el-color-primary);
  background: color-mix(in srgb, var(--el-color-primary) 12%, transparent);
}

.act-btn.danger:hover {
  color: var(--soj-danger);
  background: color-mix(in srgb, var(--soj-danger) 12%, transparent);
}

.act-btn:focus-visible {
  outline: 2px solid var(--el-color-primary);
  outline-offset: 2px;
}

.act-btn:disabled {
  cursor: default;
  opacity: 0.6;
}

/* 取回正文期间的转圈（编辑钮原位） */
.spin {
  animation: solSpin 1s linear infinite;
}

@keyframes solSpin {
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .like-btn,
  .act-btn {
    transition: none;
  }

  .spin {
    animation-duration: 3s;
  }
}

/* 编辑脚注钮成组：组间距走 gap，复位 EP 相邻钮的默认左距 */
.edit-foot .el-button + .el-button {
  margin-left: 0;
}

.edit-foot {
  display: flex;
  justify-content: flex-end;
  gap: var(--soj-sp-8);
  margin-top: var(--soj-sp-10);
}

/* 手机：票栏收窄，正文列多留一行宽 */
@media (max-width: 640px) {
  .sol-item {
    grid-template-columns: 44px minmax(0, 1fr);
  }

  .sol-vote {
    justify-content: flex-start;
  }

  .like-btn {
    min-width: 36px;
    padding: var(--soj-sp-4) var(--soj-sp-6);
  }

  .sol-content {
    padding-left: var(--soj-sp-10);
  }
}
</style>
