<script setup lang="ts">
import ListPager from '@/components/ListPager.vue'
import { computed, onMounted, ref, watch } from 'vue'
import { scopedProblemPath } from '@/utils/study'
import { useRoute } from 'vue-router'
import { ArrowDown } from '@element-plus/icons-vue'

import { submissionApi, userApi } from '@/api'
import { usePagedList } from '@/composables/usePagedList'
import { useListQuery } from '@/composables/useListQuery'
import { usePolling } from '@/composables/usePolling'
import { pushActive, useTopic } from '@/composables/useEventStream'
import PageShell from '@/components/PageShell.vue'
import SubmissionDetailDialog from '@/components/SubmissionDetailDialog.vue'
import SubStatus from '@/components/SubStatus.vue'
import { fmtMem, fmtRel, fmtSec, isQueueStatus, statusDescFor, statusMap } from '@/utils/format'
import type { LookupUser, Submission, SubPushEvent } from '@/types'

const route = useRoute()
const pageSize = 20

// 状态悬停说明（v0.63 原生 title 化）：含义 + 常见原因拼两行；取消成绩行改口径
//（v0.97.29 statusDescFor）并附可选原因
function statusTitle(row: Partial<Submission>): string | undefined {
  const d = statusDescFor(row)
  if (!d) return undefined
  if (row.score_cancelled) {
    return row.score_cancelled_reason ? `${d.meaning}\n取消原因：${row.score_cancelled_reason}` : d.meaning
  }
  return d.cause ? `${d.meaning}\n常见原因：${d.cause}` : d.meaning
}

// URL 即状态（v0.39）：挂载从 query 复原筛选与页码，变更回写（reload 包装——各筛选
// 处理器零改动）；query 仅作复原源，绝不 watch 回读触发请求
const lq = useListQuery()
function qsync() {
  lq.sync({
    page: page.value > 1 ? page.value : undefined,
    kw: kw.value.trim() || undefined,
    status: statusFilter.value || undefined,
    lang: langFilter.value || undefined,
    uid: userFilter.value || undefined,
    mine: mineOnly.value ? 1 : undefined,
  })
}
function reload() {
  qsync()
  baseReload()
}
// v0.29 收敛：分页三件套与筛选重置样板进 usePagedList，5s 轮询进 usePolling
//（后台标签页自动暂停，不再空转刷新）
const { list, total, page, loading, load, reload: baseReload } = usePagedList<Submission>((p) =>
  submissionApi.list({
    page: p,
    page_size: pageSize,
    ...(kw.value.trim() ? { kw: kw.value.trim() } : {}),
    ...(statusFilter.value ? { status: statusFilter.value } : {}),
    ...(langFilter.value ? { language: langFilter.value } : {}),
    ...(userFilter.value ? { user_id: userFilter.value } : {}),
    ...(mineOnly.value ? { mine: 1 } : {}), // 后端判 "1"；曾传 boolean 序列化 "true" 失配，开关从未真正过滤
  }),
  { pageSize },
)

// v3 筛选 chips（后端 v0.19 扩参）：关键词 / 状态 / 语言 / 选手 / 仅看自己
const kw = ref('')
const statusFilter = ref('')
const langFilter = ref('')
const mineOnly = ref(false)
const statusOpen = ref(false)
const langOpen = ref(false)

// 选手筛选（2026-10-25 用户需求「选定账号查找」）：远程模糊搜账号，选中按 user_id 过滤
const userFilter = ref<number | undefined>()
const userOptions = ref<LookupUser[]>([])
const userSearching = ref(false)

async function searchUsers(q: string) {
  if (!q.trim()) return // 保留已有候选，防已选中项失参后显示成 uid 数字
  userSearching.value = true
  try {
    userOptions.value = await userApi.lookup(q.trim())
  } catch {
    userOptions.value = []
  } finally {
    userSearching.value = false
  }
}

// 与「仅看自己」互斥：语义都是限定提交者，后端 mine 会覆盖 user_id
function onUserFilterChange() {
  if (userFilter.value) mineOnly.value = false
  reload()
}

// 状态候选（判题终态 + 队列态，取全站状态表）
const statusOptions = computed(() =>
  Object.entries(statusMap).map(([value, v]) => ({ value, label: (v as { label: string }).label })),
)

// 语言候选：从当前页数据归纳（后端无语言字典接口；常见语言固定补齐）
const langOptions = computed(() => {
  const seen = new Set(list.value.map((s) => s.language))
  for (const l of ['cpp', 'c', 'python3']) seen.add(l)
  return [...seen]
})

const activeCount = computed(
  () =>
    (kw.value ? 1 : 0) +
    (statusFilter.value ? 1 : 0) +
    (langFilter.value ? 1 : 0) +
    (userFilter.value ? 1 : 0) +
    (mineOnly.value ? 1 : 0),
)

function resetFilters() {
  kw.value = ''
  statusFilter.value = ''
  langFilter.value = ''
  userFilter.value = undefined
  mineOnly.value = false
  reload()
}

// 状态标签点击 → 该评测记录的代码与测试点明细（本页需「查看全部提交」权限，代码可见）
const showDetail = ref(false)
const detailId = ref<number | null>(null)

function openDetail(id: number) {
  detailId.value = id
  showDetail.value = true
}

function search() {
  reload()
}

function pickStatus(v: string) {
  statusFilter.value = statusFilter.value === v ? '' : v
  statusOpen.value = false
  reload()
}

function pickLang(v: string) {
  langFilter.value = langFilter.value === v ? '' : v
  langOpen.value = false
  reload()
}

function toggleMine() {
  mineOnly.value = !mineOnly.value
  // 与选手筛选互斥（语义都是限定提交者，后端 mine 覆盖 user_id）
  if (mineOnly.value) userFilter.value = undefined
  reload()
}

function onPageChange(p: number) {
  page.value = p
  qsync()
  load()
}

// 页面打开期间自动刷新判题状态（v0.98 双通道）：SSE 提交事件为主（sub 终态 +
// suball 全站流，1s 节流静默 load(true)）、5 秒轮询兜底（pushActive 时空转，断连
// 自动恢复）。v0.37 静默刷新口径不变：不置 loading——原每拍整表 v-loading 遮罩
// 闪一次是「列表老在转圈」体感的直接来源；首载与翻页仍带遮罩。
const poll = usePolling(
  () => {
    if (pushActive.value) return // 推送在线：轮询拍空转让位
    load(true)
  },
  5000,
)

let listRefreshTimer: ReturnType<typeof setTimeout> | null = null
function scheduleListRefresh() {
  if (listRefreshTimer != null) return
  listRefreshTimer = setTimeout(() => {
    listRefreshTimer = null
    load(true)
  }, 1000)
}

useTopic('sub', (raw) => {
  const ev = raw as unknown as SubPushEvent
  // 自己的提交终态/入队都值得刷一拍（队列态行内状态变化）；progress 高频忽略
  if (ev.kind === 'status') scheduleListRefresh()
})
useTopic('suball', () => scheduleListRefresh()) // 特权者：全站提交流（服务端按权限过滤下发）

watch(pushActive, (on) => {
  if (!on) poll.start() // 推送断连：恢复真实轮询
  else poll.stop()
})

onMounted(() => {
  page.value = lq.num('page')
  kw.value = lq.str('kw')
  statusFilter.value = lq.str('status')
  langFilter.value = lq.str('lang')
  userFilter.value = lq.ids('uid')[0]
  mineOnly.value = route.query.mine === '1'
  load()
  if (!pushActive.value) poll.start()
})
</script>

<template>
  <PageShell>
    <div class="page-head">
      <div class="kicker">SUBMISSIONS</div>
      <h1 class="page-title">
        提交记录<small>全站 {{ total }} 条 · 点击状态徽章查看逐点评测详情 · 每 5 秒自动刷新</small>
      </h1>
    </div>

    <!-- v3 filterbar：搜索胶囊 + 状态/语言/仅看自己 chips -->
    <div class="filterbar">
      <label class="soj-input compact search-pill" @keyup.enter="search">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="11" cy="11" r="7" /><path d="m20 20-3.5-3.5" /></svg>
        <input v-model="kw" placeholder="按题目或提交号搜索" />
      </label>
      <button class="soj-sel" :class="{ on: statusOpen || statusFilter }" @click="statusOpen = !statusOpen">
        状态<template v-if="statusFilter"> · {{ statusMap[statusFilter]?.label ?? statusFilter }}</template>
        <el-icon class="sel-arrow" :class="{ open: statusOpen }"><ArrowDown /></el-icon>
      </button>
      <button class="soj-sel" :class="{ on: langOpen || langFilter }" @click="langOpen = !langOpen">
        语言<template v-if="langFilter"> · {{ langFilter }}</template>
        <el-icon class="sel-arrow" :class="{ open: langOpen }"><ArrowDown /></el-icon>
      </button>
      <!-- 选手筛选（2026-10-25 用户需求「选定账号查找」）：远程模糊搜账号 -->
      <el-select
        v-model="userFilter"
        class="user-sel soj-filter-select"
        filterable
        remote
        clearable
        reserve-keyword
        placeholder="选手"
        :remote-method="searchUsers"
        :loading="userSearching"
        @change="onUserFilterChange"
      >
        <el-option v-for="u in userOptions" :key="u.id" :value="u.id" :label="u.nickname || u.username" />
      </el-select>
      <button class="soj-sel" :class="{ on: mineOnly }" @click="toggleMine">仅看自己</button>
      <el-button v-if="activeCount" link type="primary" @click="resetFilters">清空（{{ activeCount }}）</el-button>
    </div>

    <!-- 状态/语言候选行（chip 展开） -->
    <div v-if="statusOpen" class="panel-row">
      <button
        v-for="o in statusOptions"
        :key="o.value"
        class="soj-sel opt"
        :class="{ on: statusFilter === o.value }"
        @click="pickStatus(o.value)"
      >
        {{ o.label }}
      </button>
    </div>
    <div v-if="langOpen" class="panel-row">
      <button
        v-for="l in langOptions"
        :key="l"
        class="soj-sel opt"
        :class="{ on: langFilter === l }"
        @click="pickLang(l)"
      >
        {{ l }}
      </button>
    </div>

    <el-card class="tbl-card">
      <!-- v0.63：row-key 复用行组件（5s 轮询整表 data 替换不再全行重挂）；状态说明
           tooltip 原生 title 化（20 行 × el-tooltip 常驻实例省掉） -->
      <el-table stripe v-loading="loading" :data="list" row-key="id">
        <el-table-column label="状态" width="140">
          <template #default="{ row }">
            <button
              type="button"
              class="status-tag clickable"
              :title="statusTitle(row)"
              @click.stop="openDetail(row.id)"
            >
              <SubStatus :status="row.status" :score="row.score" />
            </button>
          </template>
        </el-table-column>
        <el-table-column label="提交号" width="92">
          <template #default="{ row }">
            <button type="button" class="tlink mono" @click="openDetail(row.id)">#{{ row.id }}</button>
          </template>
        </el-table-column>
        <el-table-column label="题目" min-width="220">
          <template #default="{ row }">
            <router-link class="tlink" :to="scopedProblemPath({ id: row.problem_id, contest_id: row.contest_id, exam_id: row.exam_id })">
              P{{ row.problem_id }} {{ row.problem_title }}
            </router-link>
            <el-tag v-if="row.contest_id" size="small" class="ml8">{{ row.contest_title || `比赛#${row.contest_id}` }}</el-tag>
            <el-tag v-else-if="row.exam_id" size="small" class="ml8">{{ row.exam_title || `考试#${row.exam_id}` }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="username" label="选手" width="120">
          <template #default="{ row }">
            <!-- v0.17 入口：点用户名进公开主页（tlink 与提交号/题目列同款链接形制）；
                 v0.75 昵称优先展示（与榜单页/选手筛选下拉同口径），缺省回退用户名 -->
            <router-link class="tlink" :to="`/users/${row.user_id}`">{{ row.nickname || row.username }}</router-link>
          </template>
        </el-table-column>
        <el-table-column prop="language" label="语言" width="90" />
        <el-table-column label="耗时" width="92">
          <template #default="{ row }">
            <!-- 未出结果 '—'；已判定即显示（全测试点 <1ms 时总耗时为 0，truthy 守卫会误显示 '—'，v0.96.2 修） -->
            <span class="mono">{{ isQueueStatus(row.status) ? '—' : fmtSec(row.time_ms) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="内存" width="96">
          <template #default="{ row }">
            <span class="mono">{{ row.memory_kb ? fmtMem(row.memory_kb) : '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column label="时间" width="110">
          <template #default="{ row }">
            <!-- 相对时间含中文（N 分钟前），不挂 mono——mono 栈无中文字形会落到衬线体（2026-10-25 修复⑫） -->
            <span class="dim">{{ fmtRel(row.created_at) }}</span>
          </template>
        </el-table-column>
      </el-table>
      <div class="pager">
        <ListPager
          with-total
          :total="total"
          :page-size="pageSize"
          :current-page="page"
          @current-change="onPageChange"
        />
      </div>
    </el-card>

    <SubmissionDetailDialog v-model="showDetail" :submission-id="detailId" />
  </PageShell>
</template>

<style scoped>
/* v3 filterbar：搜索胶囊 250 定宽 + chips */
.filterbar {
  display: flex;
  gap: var(--soj-sp-10);
  align-items: center;
  flex-wrap: wrap;
  margin-bottom: var(--soj-sp-16);
}

.search-pill {
  width: 250px;
}

.sel-arrow {
  font-size: var(--soj-fs-12);
  transition: transform 0.2s;
}

.sel-arrow.open {
  transform: rotate(180deg);
}

/* chip 展开的候选行 */
.panel-row {
  display: flex;
  gap: var(--soj-sp-8);
  align-items: center;
  flex-wrap: wrap;
  margin-bottom: var(--soj-sp-16);
  padding: var(--soj-sp-12) var(--soj-sp-14);
  background: var(--el-fill-color-light);
  border-radius: 14px;
}

.soj-sel.opt {
  height: 30px;
  padding: 0 var(--soj-sp-12);
}

/* 选手筛选下拉：与 chips 同高的紧凑档 */
.user-sel {
  width: 150px;
}

.status-tag.clickable {
  border: 0;
  padding: 0;
  background: none;
  font: inherit;
  cursor: pointer;
}

.pager {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--soj-sp-16);
  padding-bottom: var(--soj-sp-2);
}

@media (max-width: 600px) {
  .filterbar { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .search-pill { grid-column: 1 / -1; width: 100%; }
  .filterbar > .soj-sel { justify-content: center; padding-inline: var(--soj-sp-8); }
  .user-sel { width: 100%; }
  .pager { justify-content: center; }
}
</style>
