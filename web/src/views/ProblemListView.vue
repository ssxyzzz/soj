<script setup lang="ts">
import ListPager from '@/components/ListPager.vue'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useListener } from '@/composables/useWindowListener'
import { useMetaTreeStore } from '@/stores/metaTree'
import { ArrowDown, CircleClose } from '@element-plus/icons-vue'

import { authApi, problemApi, rankApi } from '@/api'
import { downloadFile } from '@/api/download'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import ProblemTable, { type ProblemTableRow } from '@/components/problem/ProblemTable.vue'
import TagFilter from '@/components/problem/TagFilter.vue'
import TierBadge from '@/components/TierBadge.vue'
import { useLevelsStore } from '@/stores/levels'
import { useTagTreeStore } from '@/stores/tagtree'
import { useListQuery } from '@/composables/useListQuery'
import { useUserStore } from '@/stores/user'
import type { ProblemListItem } from '@/types'

const router = useRouter()

const userStore = useUserStore()
const tagStore = useTagTreeStore()
const levels = useLevelsStore()
levels.ensure() // 难度档名（TierBadge 徽章与难度筛选胶囊展示）
const difficultyNotes = computed(() => {
  const notes = levels.cfg?.difficulty_notes ?? []
  return notes
    .map((n, i) => ({ tier: i + 1, name: levels.difficultyNameOf(i + 1), note: n.trim() }))
    .filter((x) => x.note)
}) // 逐档难度说明（后台难度等级页签编辑；空档不显示）

const list = ref<ProblemListItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = 50
const loading = ref(false)
const keyword = ref('')
const tagSel = ref<number[]>([])
const diffSel = ref<number[]>([])
const metaStore = useMetaTreeStore()
const metaSel = ref<number[]>([])
// 状态筛选（v0.47）：重复题/隐藏题精确过滤，仅「题库全量可见」视角可见（学生端这两类本就不可见）
const canStateFilter = computed(() => userStore.can('problem.view.all'))
const stateSel = ref<'' | 'duplicate' | 'hidden'>('')
const stateOpts = [
  { v: 'duplicate', label: '重复题' },
  { v: 'hidden', label: '隐藏题' },
] as const

type Panel = 'diff' | 'tags' | 'meta' | 'state'
const panel = ref<Panel>()
const filters = ref<HTMLElement>()
const buttons = computed<{ id: Panel; name: string; count: number }[]>(() => [
  { id: 'diff', name: '难度', count: diffSel.value.length },
  { id: 'tags', name: '知识点', count: tagSel.value.length },
  { id: 'meta', name: '标签', count: metaSel.value.length },
  ...(canStateFilter.value ? [{ id: 'state' as const, name: '状态', count: Number(!!stateSel.value) }] : []),
])
const hasFilters = computed(() => buttons.value.some(b => b.count))
function closeOutside(e: Event) {
  if (!filters.value?.contains(e.target as Node)) panel.value = undefined
}
useListener(document, 'pointerdown', closeOutside, true)
useListener(document, 'focusin', closeOutside)
function dismiss() {
  if (!panel.value) return
  filters.value?.querySelector<HTMLElement>('[aria-expanded="true"]')?.focus()
  panel.value = undefined
}
useListener<KeyboardEvent>(document, 'keydown', e => {
  if (e.key === 'Escape' && !e.isComposing) dismiss()
})
function setState(state: typeof stateSel.value) {
  stateSel.value = state === stateSel.value ? '' : state
  search()
}

// ---- 多题打包导出（v0.18.1）：problem.data.download 权限者可见 ----
// 勾选跨翻页/跨筛选保留（存 id 集合）；表格翻页后当前页勾选态由 selectableRows 同步回显
const canExport = computed(() => userStore.can('problem.data.download'))
const selected = ref<Set<number>>(new Set())
const exporting = ref(false)
// 选择模式：点「打包导出」进入（左侧勾选框出现），导出完成或点「完成选择」退出
const picking = ref(false)
// reserve-selection：el-table 跨页保留勾选，selection-change 回调给全量已选行
function onSelChange(rows: ProblemTableRow[]) {
  selected.value = new Set(rows.map((r) => r.id))
}
// 导出（v0.64 直链化）：签发短签直链即返回，下载进度交浏览器原生下载器
async function exportSelected() {
  if (!selected.value.size || exporting.value) return
  exporting.value = true
  try {
    const ids = [...selected.value].sort((a, b) => a - b).join(',')
    await downloadFile(`/problems/export?ids=${ids}`, `soj-packages-${selected.value.size}.zip`)
    selected.value = new Set()
    picking.value = false
  } finally {
    exporting.value = false
  }
}

// 键入、翻页与条件变更共用同一条查询链，失效请求不能提前移除新请求的加载提示。
let activeRequest: AbortController | undefined
let searchTimer: ReturnType<typeof setTimeout> | undefined
const composing = ref(false)

function cancelPending() {
  clearTimeout(searchTimer)
  activeRequest?.abort()
  activeRequest = undefined
  loading.value = false
}

async function load() {
  cancelPending()
  const request = new AbortController()
  activeRequest = request
  loading.value = true
  try {
    const r = await problemApi.list(
      page.value, pageSize, keyword.value.trim() || undefined, tagSel.value,
      diffSel.value.length ? diffSel.value : undefined,
      metaSel.value.length ? metaSel.value : undefined,
      stateSel.value || undefined, request.signal,
    )
    if (request.signal.aborted) return
    list.value = r.list
    total.value = r.total
  } catch {
    // 请求层统一提示失败，主动取消静默退出。
  } finally {
    if (activeRequest === request) {
      activeRequest = undefined
      loading.value = false
    }
  }
}

function search() {
  page.value = 1
  qsync()
  void load()
}

function typeKeyword(e: Event) {
  if (composing.value || (e as InputEvent).isComposing) return
  const value = (e.target as HTMLInputElement).value
  if (value === keyword.value && e.type !== 'compositionend') return
  keyword.value = value
  cancelPending()
  if (!value.trim()) search()
  else searchTimer = setTimeout(search, 400)
}

function submitKeyword(e: KeyboardEvent) {
  if (!composing.value && !e.isComposing && e.keyCode !== 229) search()
}

// 收藏星标（v0.86）：toggle 后按返回态回写行（不乐观更新，失败拦截器统一 toast 不翻星）；
// 全局在途锁防连点双翻转
const favBusy = ref(false)
async function onToggleFavorite(row: ProblemTableRow) {
  if (favBusy.value) return
  favBusy.value = true
  try {
    const res = await problemApi.toggleFavorite(row.id)
    row.favorite = res.favorited
  } catch {
    /* 失败已 toast，星标保持原态 */
  } finally {
    favBusy.value = false
  }
}

function resetSearch() {
  keyword.value = ''
  search()
}

function clearFilters() {
  tagSel.value = []
  diffSel.value = []
  metaSel.value = []
  stateSel.value = ''
  search()
}

function onTagChange(ids: number[]) {
  tagSel.value = ids
  search()
}

function onDiffChange(ids: number[]) {
  diffSel.value = ids
  search()
}

// 难度胶囊面板（2026-10-25：el-select 换十档胶囊一字排开）单点切换
function toggleDiff(d: number) {
  onDiffChange(diffSel.value.includes(d) ? diffSel.value.filter((x) => x !== d) : [...diffSel.value, d])
}

// 题表标签列（2026-10-25）：「知识点/标签」列头点击换向——知识点=知识树 tags，标签=标签树 meta_tags
const tagCol = ref<'knowledge' | 'meta'>('knowledge')
function toggleTagCol() {
  tagCol.value = tagCol.value === 'knowledge' ? 'meta' : 'knowledge'
}

function onMetaChange(ids: number[]) {
  metaSel.value = ids
  search()
}

// 常用标签 chips：一级节点前 9 个，点击 = 切换该标签筛选（v3 副列「常用标签」卡）
const hotTags = computed(() => tagStore.nodes.slice(0, 9))
function toggleHotTag(id: number) {
  onTagChange(tagSel.value.includes(id) ? tagSel.value.filter((t) => t !== id) : [...tagSel.value, id])
}

// ---- 我的做题统计（v3 副列 kv 四格 + 七天 spark）：/me/problem-stats + 排名榜定位 ----
const myStats = ref<Awaited<ReturnType<typeof authApi.myProblemStats>> | null>(null)
const myRank = ref<number | null>(null)

async function loadMyStats() {
  if (!userStore.token) return
  try {
    const [st, rank] = await Promise.all([authApi.myProblemStats(), rankApi.top()])
    myStats.value = st
    // 后端已按排行榜默认序（等级 → 经验 → 解题数 → uid，与个人主页「全站排名」同口径）
    // 算好观察者名次（含榜外），这里只要一个数字，不必拉整表 find
    myRank.value = rank.me?.rank ?? null
  } catch {
    myStats.value = null
  }
}

const week = computed(() => {
  const values = myStats.value?.recent7 ?? []
  const max = Math.max(1, ...values)
  const today = new Date().getDay()
  return values.map((count, i) => ({
    count, day: i === 6 ? '今天' : '日一二三四五六'[(today + i + 1) % 7],
    height: (count / max) * 100 + '%',
  }))
})
const weekTotal = computed(() => week.value.reduce((sum, d) => sum + d.count, 0))

// 目标地址（v0.39 链接化）：标题列 RouterLink 与整行点击共用同一口径
function rowHref(row: { id?: number; locked?: boolean; lock_kind?: string; contest_id?: number; exam_id?: number }) {
  if (row.locked) {
    return row.lock_kind === 'exam' && row.exam_id ? `/exams/${row.exam_id}` : `/contests/${row.contest_id}`
  }
  return `/problems/${row.id}`
}

function problemRoute(row: Parameters<typeof rowHref>[0]) {
  router.push(rowHref(row))
}

function onPageChange(p: number) {
  page.value = p
  qsync()
  load()
}

// ---- 翻页栏粘性吸底（2026-11-25）：只判「吸没吸」，吸附本身是 CSS（.table-pager） ----
// 吸附时翻页栏盖在表格行上，透明底会和行文字叠在一起，吸附态要换成浮起的胶囊底。
// 吸附 = 翻页栏自然位置的下沿落到视口下沿之外。sticky 元素自身量出来的是吸附后的位置，
// 读不到自然位置，所以紧跟在它后面放一个零高的哨兵：哨兵不吸附，它的 top 就是自然位置的下沿。
const pagerEl = ref<HTMLElement>()
const pagerEnd = ref<HTMLElement>()
const pagerStuck = ref(false)
let pagerEndIO: IntersectionObserver | null = null

function watchPagerEnd() {
  const pager = pagerEl.value
  const end = pagerEnd.value
  if (!pager || !end || typeof IntersectionObserver === 'undefined') return
  // 吸附时翻页栏下沿离屏幕底还隔着 bottom 那一段（不贴边），界线取「视口下沿 - bottom」，
  // 哨兵的进出时刻才与吸附的起止对齐
  const off = parseFloat(getComputedStyle(pager).bottom) || 0
  pagerEndIO = new IntersectionObserver(
    (entries) => {
      // 哨兵在线下方 = 吸附；线上方（含已滚出屏幕顶）= 自然位置
      pagerStuck.value = !entries[entries.length - 1].isIntersecting
    },
    // 观察范围 = 界线上方那一整段（上沿拉到足够远，盖过任何页高）：哨兵只在跨过界线时
    // 进出观察范围。只观察视口本身的话，哨兵一步从视口下方跳到视口上方（End 键 / 拖滚动条
    // 到底 / 窗口骤改大小）两头都在视口外，不产生回调，吸附态会滞留
    { rootMargin: `100000px 0px -${off}px 0px` },
  )
  pagerEndIO.observe(end)
}

// ---- URL 即状态（v0.39）：挂载从 query 复原现场，变更 qsync 回写（不 watch 回读） ----
const lq = useListQuery()

function qsync() {
  lq.sync({
    page: page.value > 1 ? page.value : undefined,
    kw: keyword.value.trim() || undefined,
    tag: tagSel.value.length ? tagSel.value.join(',') : undefined,
    diff: diffSel.value.length ? diffSel.value.join(',') : undefined,
    meta: metaSel.value.length ? metaSel.value.join(',') : undefined,
    state: stateSel.value || undefined,
  })
}

onMounted(() => {
  page.value = lq.num('page')
  keyword.value = lq.str('kw') // 含 v0.19 首页 hero ?kw= 联动（同源收敛）
  tagSel.value = lq.ids('tag')
  diffSel.value = lq.ids('diff')
  metaSel.value = lq.ids('meta')
  const st = lq.str('state')
  stateSel.value = canStateFilter.value && (st === 'duplicate' || st === 'hidden') ? st : ''
  void metaStore.ensure()
  load()
  loadMyStats()
  tagStore.ensure() // 标签树异步就绪后筛选区自动出现（v-if 响应 store）
  watchPagerEnd()
})

onBeforeUnmount(() => {
  cancelPending()
  pagerEndIO?.disconnect()
})
</script>

<template>
  <PageShell>
      <div class="page-head">
        <div class="kicker">PROBLEM SET</div>
        <h1 class="page-title">
          题库<small>共 {{ total }} 题<template v-if="myStats"> · 你已解决 {{ myStats.solved }} 题</template></small>
        </h1>
      </div>

      <div ref="filters" class="bank-filters">
        <div class="toolbar">
          <div class="soj-input search-pill">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
            <input
              :value="keyword" aria-label="搜索题库" placeholder="搜索标题、题号、知识点或标签"
              @focus="panel = undefined"
              @compositionstart="composing = true; cancelPending()"
              @compositionend="composing = false; typeKeyword($event)"
              @input="typeKeyword" @keydown.enter="submitKeyword"
            />
            <button v-if="keyword" class="clear-btn" type="button" aria-label="清空搜索" @click="resetSearch">
              <el-icon><CircleClose /></el-icon>
            </button>
          </div>
          <button
            v-for="b in buttons" :key="b.id" class="soj-sel" type="button"
            :class="{ on: panel === b.id || b.count }" :aria-expanded="panel === b.id"
            @click="panel = panel === b.id ? undefined : b.id"
          >
            {{ b.name }}<template v-if="b.count"> · {{ b.count }}</template>
            <el-icon class="sel-arrow" :class="{ open: panel === b.id }"><ArrowDown /></el-icon>
          </button>
        </div>
        <div v-if="panel" class="panel-row" role="group" :aria-label="buttons.find(b => b.id === panel)?.name">
          <div v-if="panel === 'diff'" class="diff-chips">
            <button v-for="d in 10" :key="d" type="button" :aria-pressed="diffSel.includes(d)" @click="toggleDiff(d)">
              <TierBadge :tier="d" size="md" class="diff-chip" :class="{ sel: diffSel.includes(d) }" />
            </button>
          </div>
          <TagFilter v-if="panel === 'tags'" :selected="tagSel" :show-selected="false" @change="onTagChange" />
          <TagFilter v-if="panel === 'meta'" tree="meta" :selected="metaSel" :show-selected="false" @change="onMetaChange" />
          <div v-if="panel === 'state' && canStateFilter" class="state-panel">
            <button v-for="v in stateOpts" :key="v.v" type="button" :aria-pressed="stateSel === v.v" @click="setState(v.v)">
              <el-tag :type="v.v === 'duplicate' ? 'info' : 'danger'" :effect="stateSel === v.v ? 'dark' : 'plain'">{{ v.label }}</el-tag>
            </button>
          </div>
        </div>
      </div>
      <div v-if="hasFilters" class="selected-row">
        <span class="dim">已选</span>
        <button v-for="d in diffSel" :key="d" class="chosen-diff" type="button" :aria-label="'移除' + levels.difficultyNameOf(d)" @click="toggleDiff(d)">
          <TierBadge :tier="d" /><span>×</span>
        </button>
        <button v-for="id in tagSel" :key="'t'+id" type="button" class="soj-tagchip tagwrap" :class="'lv-' + tagStore.levelOf(id)" @click="toggleHotTag(id)">{{ tagStore.nameOf(id) }} ×</button>
        <button v-for="id in metaSel" :key="'m'+id" type="button" class="soj-tagchip tagwrap" :class="'lv-' + metaStore.levelOf(id)" @click="onMetaChange(metaSel.filter(i => i !== id))">{{ metaStore.nameOf(id) }} ×</button>
        <button v-if="stateSel" class="soj-tagchip" type="button" @click="setState('')">{{ stateOpts.find(v => v.v === stateSel)?.label }} ×</button>
        <el-button type="primary" link @click="clearFilters">清空筛选</el-button>
      </div>

      <el-card class="tbl-card">
        <!-- 题目表（v0.89 统一 ProblemTable 超集蓝本回归自身）：打包导出勾选 + 收藏星 +
             知识点/标签双树切换列头 + 整行点击（锁题行引导进赛事）+ 底部翻页留在页面 -->
        <ProblemTable
          v-loading="loading"
          :rows="list"
          :selection="canExport && picking"
          favorite
          tag-switch
          :tag-tree="tagCol"
          clickable
          :title-to="rowHref"
          @row-click="problemRoute"
          @selection-change="onSelChange"
          @toggle-favorite="onToggleFavorite"
          @toggle-tag-tree="toggleTagCol"
        />
        <!-- 主列底部翻页（2026-11-25）：只留 EP 分页器本体（首页/末页按钮与页码计数行退役）；
             粘性吸底——自然位置在视口内照常显示，被长表格推到屏幕以下时钉在屏幕底部，
             吸附态（pagerStuck）换浮起的胶囊底 -->
        <div ref="pagerEl" class="table-pager" :class="{ 'is-stuck': pagerStuck }">
          <div class="table-pager-pill">
            <ListPager
              :total="total"
              :page-size="pageSize"
              :current-page="page"
              @current-change="onPageChange"
            />
          </div>
        </div>
        <!-- 哨兵：翻页栏自然位置的下沿（吸附判定用，见 watchPagerEnd） -->
        <div ref="pagerEnd" aria-hidden="true"></div>
      </el-card>

    <template #aside>
      <RailCard v-if="userStore.can('problem.create') || userStore.can('problem.import') || canExport" class="aside-card">
        <template #title>
          <TipLabel
            label="题目管理"
            tip="新增题在表单里写题面、zip 只收数据/配置；题包（含题面）批量导入走「导入题目」。打包导出：勾选跨翻页/筛选保留，导出目录 = 题号_标题，受每周限额约束"
          />
        </template>
        <div class="entry-actions">
          <el-button v-if="userStore.can('problem.create')" type="primary" style="width: 100%" @click="router.push('/problems/create')">新增题目</el-button>
          <el-button v-if="userStore.can('problem.import')" style="width: 100%" @click="router.push('/import')">导入题目</el-button>
          <!-- 打包导出（v0.18.1）：点开进入选择模式（左侧勾选框出现），导出或完成退出 -->
          <template v-if="canExport">
            <el-button v-if="!picking" style="width: 100%" @click="picking = true">打包导出</el-button>
            <template v-else>
              <el-button
                type="primary"
                style="width: 100%"
                :loading="exporting"
                :disabled="!selected.size"
                @click="exportSelected"
              >
                {{ exporting ? '正在准备导出…' : `导出已选（${selected.size}）` }}
              </el-button>
              <el-button
                style="width: 100%"
                @click="picking = false; selected = new Set()"
              >
                完成选择
              </el-button>
            </template>
          </template>
        </div>
      </RailCard>

      <!-- v3「我的 · 数据概览」：kv 四格 + 七天 spark（未登录给登录入口） -->
      <RailCard v-if="userStore.token && myStats" title="数据概览" class="aside-card">
        <div class="soj-kv">
          <div class="k">
            <b>{{ myStats.solved }}<small>/{{ myStats.total }}</small></b>
            <span>已解决</span>
          </div>
          <div class="k">
            <b>{{ myRank ? `#${myRank}` : '—' }}</b>
            <span>全站排名</span>
          </div>
          <div class="k">
            <b>{{ myStats.submissions }}</b>
            <span>提交次数</span>
          </div>
          <div class="k">
            <b>{{ myStats.ac_rate.toFixed(0) }}%</b>
            <span>AC 率</span>
          </div>
        </div>
        <div class="spark-caption">最近七天提交 <b>共 {{ weekTotal }} 次</b></div>
        <div class="spark">
          <div v-for="(d, i) in week" :key="i" :class="{ today: i === 6 }">
            <span class="spark-value">{{ d.count }}</span>
            <i :style="{ height: d.height }"></i>
            <span>{{ d.day }}</span>
          </div>
        </div>
      </RailCard>
      <RailCard v-else-if="!userStore.token" title="数据概览" class="aside-card">
        <p class="hint">登录后查看你的做题概览与七天提交分布。</p>
        <el-button type="primary" style="width: 100%" @click="router.push('/login')">去登录</el-button>
      </RailCard>

      <RailCard v-if="hotTags.length" title="常用知识点" class="aside-card">
        <span
          v-for="t in hotTags"
          :key="t.id"
          class="soj-tagchip tagwrap"
          :class="[{ on: tagSel.includes(t.id) }, `lv-${tagStore.levelOf(t.id)}`]"
          @click="toggleHotTag(t.id)"
        >{{ t.name }}</span>
      </RailCard>

      <RailCard title="难度说明" class="aside-card">
        <p class="hint">难度共十档，锚点对齐 NOI 大纲与教学进度。</p>
        <!-- 逐档难度说明（2026-10-26）：徽章 + 文案一行一档；后台「难度等级」页签逐档编辑，随 levels 配置全局同步；空档不显示 -->
        <div v-for="x in difficultyNotes" :key="x.name" class="diff-note">
          <TierBadge :tier="x.tier" kind="difficulty" />
          <span class="hint">{{ x.note }}</span>
        </div>
        <!-- 关于题库（2026-10-26 挪到难度说明之后；卡内二级标题字体同 .rail-t） -->
        <div class="about-t">关于题库</div>
        <p class="hint">隐藏题目对普通选手不可见，不计入榜单与排名。</p>
      </RailCard>
    </template>
  </PageShell>
</template>

<style scoped>
/* 打包导出选择模式的勾选框放大（验收反馈：默认太小）——矢量绘制，scale 不糊；
   行勾选与表头全选一并放大 */
:deep(.el-table-column--selection .el-checkbox) {
  transform: scale(1.35);
}

/* 保持全站工具栏的间距与折行。 */

.search-pill {
  flex: 1;
  min-width: 220px;
}

.clear-btn {
  display: inline-flex;
  background: transparent;
  border: 0;
  padding: 0;
  cursor: pointer;
  color: var(--soj-ink-3);
  flex: none;
}

.clear-btn:hover {
  color: var(--soj-blue);
}

.sel-arrow {
  font-size: var(--soj-fs-12);
  transition: transform 0.2s;
}

.sel-arrow.open {
  transform: rotate(180deg);
}

.bank-filters { position: relative; }
.panel-row {
  position: absolute;
  inset: calc(100% + var(--soj-sp-6)) 0 auto;
  z-index: 40;
  padding: var(--soj-sp-14);
  background: var(--el-bg-color-overlay);
  border: 1px solid var(--soj-line-2);
  box-shadow: var(--soj-shadow-dialog);
  max-height: min(50dvh, 440px);
  overflow: auto;
  overscroll-behavior: contain;
  border-radius: var(--soj-radius-card);
}
.panel-row button:not([class]), .chosen-diff {
  padding: 0;
  background: none;
  color: var(--soj-ink-2);
  border: 0;
  cursor: pointer;
}
.selected-row, .chosen-diff {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-6);
}
.selected-row {
  font-size: var(--soj-fs-13);
  flex-wrap: wrap;
  margin-bottom: var(--soj-sp-16);
}
.selected-row .tagwrap { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }

/* 难度胶囊一字排开（TierBadge 同款胶囊，色随档位）：选中 = 底色加深 + 档位色实线描边，
   未选中即默认浅胶囊；窄屏自然折行。
   选中底走 --dc-sel（v0.102.2）：通用档未定义、回落到轴色 20% 向卡底混；传奇 / 极境由 main.css 给值——
   深色下这两档的特殊底（黑曜石 / 彩虹）选中后保留，否则会被通用公式压成深色、极境深紫字看不清。
   选中内环宽走 --dc-sel-ring（通用 1px；极境深色下 2px，浅彩虹底上 1px 看不出与未选中金边的差别） */
.diff-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-8);
}

.diff-chip {
  cursor: pointer;
  transition:
    transform 0.15s,
    box-shadow 0.15s,
    background-color 0.15s,
    border-color 0.15s;
}

.diff-chip:hover {
  transform: translateY(-1px);
}

.diff-chip.sel.diff-tag {
  background: var(--dc-sel, color-mix(in srgb, var(--dc) 20%, var(--soj-card)));
  border-color: var(--dc-sel-line, var(--dc));
  box-shadow: inset 0 0 0 var(--dc-sel-ring, 1px) var(--dc-sel-line, var(--dc));
}

/* 状态面板（v0.47）：重复题/隐藏题胶囊单选，同难度面板的点击手感 */
.state-panel {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
}

/* 仅压缩题库桌面行，窄屏重排和其他题目表仍用原间距。 */
@container problems (min-width: 824px) {
  .tbl-card :deep(.problem-table tbody td.el-table__cell) {
    padding-block: var(--soj-sp-10);
  }
}

/* 表格卡放开裁切（只题库页）：EP 的 .el-card 是 overflow:hidden、.el-card__body 是
   overflow:auto，两者都是 sticky 的滚动基准祖先——翻页栏的 sticky 会被劫持到卡内
   （卡自己不滚动 = 永不吸附），同 MainLayout 里 el-main 的 overflow:auto 同病。
   放开后基准回到视口；表头/斑马纹的圆角裁切是表格根节点自己做的，不靠卡片裁。
   全站只有题库翻页要吸底，属页面私有特例，不上收 main.css */
.tbl-card {
  overflow: visible;
}

.tbl-card :deep(.el-card__body) {
  overflow: visible;
}

/* 表格根节点隔离成独立堆叠上下文：v-loading 遮罩（z-index 2000）只在表内比，
   吸附的翻页栏浮在表格下沿之上时不被遮罩盖住——加载中照样看得见、点得中
   （同页面私有特例，不上收 main.css） */
.tbl-card :deep(.el-table) {
  isolation: isolate;
}

/* 翻页栏粘性吸底：自然位置在视口内照常显示；被长表格推到屏幕以下时钉在离屏幕底
   12px 处（不贴边）。外层只管吸附与居中（占满卡体一行宽），胶囊本体在内层。
   外层自己不接鼠标：吸附时它横跨表格下沿，放行后胶囊以外的部分照常点得到表格行 */
.table-pager {
  position: sticky;
  bottom: 12px;
  /* 高于表格（含其内 v-loading 遮罩）、低于顶栏（50）与 EP 弹层（~2000） */
  z-index: 30;
  display: flex;
  justify-content: center;
  pointer-events: none;
}

/* 胶囊两态同尺寸（内边距常驻、描边常驻透明色），吸附切换只换底色/描边色/阴影，
   不跳版；宽度随分页器，最宽到卡体内容区 */
.table-pager-pill {
  box-sizing: border-box;
  max-width: 100%;
  margin-top: var(--soj-sp-12);
  padding: var(--soj-sp-4) var(--soj-sp-8);
  border: 1px solid transparent;
  border-radius: var(--soj-radius-pill);
  pointer-events: auto;
  transition:
    background-color 0.18s,
    border-color 0.18s,
    box-shadow 0.18s;
}

/* 吸附态：浮起的弹层胶囊（同 MdMarkBar 悬浮工具条：弹层底 + hairline + 柔影），
   盖在表格行上也读得清 */
.table-pager.is-stuck .table-pager-pill {
  background: var(--el-bg-color-overlay);
  border-color: var(--soj-line-2);
  box-shadow: 0 10px 28px color-mix(in srgb, var(--soj-shadow-ink) 14%, transparent);
}

/* 手机宽的吸底胶囊可用两侧卡内留白，页钮由 list-pager 控制。 */
@media (max-width: 520px) {
  .table-pager-pill {
    max-width: calc(100% + var(--soj-sp-32));
    margin-inline: calc(-1 * var(--soj-sp-16));
    padding: var(--soj-sp-4);
  }
}

/* v3 .hint：副列卡说明文字 */
.hint {
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  line-height: 1.7;
  margin: var(--soj-sp-10) 0 0;
}

/* 难度说明逐档行：徽章 + 文案基线对齐（徽章随首行，文案折行不拽偏徽章） */
.diff-note {
  display: flex;
  align-items: baseline;
  gap: var(--soj-sp-8);
  margin-top: var(--soj-sp-10);
}

.diff-note .hint {
  margin: 0;
}

/* 卡内二级标题「关于题库」：字体同卡片标题 .rail-t（fs-body/bold 藏蓝） */
.about-t {
  font-size: var(--soj-fs-body);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
  margin-top: var(--soj-sp-16);
}

.spark-caption {
  margin-top: var(--soj-sp-16);
  font-size: var(--soj-fs-13);
  display: flex;
  justify-content: space-between;
}
.spark {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: var(--soj-sp-4);
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-2);
  text-align: center;
  margin-top: var(--soj-sp-10);
}
.spark > div {
  display: grid;
  grid-template-rows: auto 48px auto;
  align-items: end;
  row-gap: var(--soj-sp-4);
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.spark i {
  background: rgb(var(--soj-blue-rgb) / 0.2);
  border-radius: 4px 4px 0 0;
}
.spark .today { color: var(--soj-blue-deep); font-weight: var(--soj-fw-emphasis); }
.spark .today i { background: var(--soj-blue); }

/* 常用标签 chips 换行间距（v3 tagchip margin sp-2 sp-4 sp-2 0） */
/* 常用标签：五级层级色与题库列表统一（修复⑰，--lv 由全局 .lv-N 注入）；
   .on 选中态沿用筛选 chips 口径（主蓝底白字），优先级压过层级色 */
.tagwrap {
  margin: var(--soj-sp-2) var(--soj-sp-4) var(--soj-sp-2) 0;
  color: var(--lv);
  background: var(--lv-bg);
  border-color: var(--lv-border);
}

.tagwrap:hover {
  color: var(--lv);
  background: var(--lv-bg);
  border-color: var(--lv);
}

.tagwrap.on {
  color: var(--soj-white);
  background: var(--soj-blue);
  border-color: var(--soj-blue);
}

@media (max-width: 540px) {
  .toolbar .search-pill { flex-basis: 100%; min-width: 0; }
  .toolbar > .soj-sel { flex: 1; justify-content: center; padding-inline: var(--soj-sp-8); }
}
</style>
