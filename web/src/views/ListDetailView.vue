<script setup lang="ts">
import ListPager from '@/components/ListPager.vue'
// 章节与小节按需展开，进度、目录和练习入口基于同一份题单数据。
import { BookOpen, CalendarDays, ChevronDown, ChevronRight, Layers } from 'lucide-vue-next'
import { listCrumbs } from '@/utils/crumbs'
import StudyHeader from '@/components/study/StudyHeader.vue'
import StudyProgress from '@/components/study/StudyProgress.vue'
import StudyToolbar from '@/components/study/StudyToolbar.vue'
import { useListener, useMediaQuery } from '@/composables/useWindowListener'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { onBeforeRouteLeave } from 'vue-router'

import MdView from '@/components/MdView.vue'
import PageCrumbs from '@/components/PageCrumbs.vue'
import PageShell from '@/components/PageShell.vue'
import ProblemTable from '@/components/problem/ProblemTable.vue'
import RailCard from '@/components/RailCard.vue'
import DiffChart from '@/components/DiffChart.vue'
import UserNameLevel from '@/components/UserNameLevel.vue'
import { listApi, problemApi } from '@/api'
import { useListQuery } from '@/composables/useListQuery'
import { useUserStore } from '@/stores/user'
import type { ListChapter, ListDetail, ListProblemEntry, ListRankResult } from '@/types'
import { fmtDay } from '@/utils/format'
import { listProblems, listSearch, problemPath } from '@/utils/study'
import { outlineTitle } from '@/utils/listDraft'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

const detail = ref<ListDetail | null>(null)
const loading = ref(true)
const tab = ref('problems')
const filters = [{ value: 'problems', label: '题目' }, { value: 'rank', label: '排名' }]
const compact = useMediaQuery('(max-width: 700px), (min-width: 993px) and (max-width: 1039px)')
// 排名、题单内搜索各自记录页码。
const lq = useListQuery()
const expanded = ref<Record<string, boolean>>({})
const query = ref(lq.str('kw'))
const keyword = computed(() => query.value.trim().toLowerCase())
const pageSize = 30
const searchPage = ref(lq.num('page'))
const searchBox = ref<HTMLElement>()
const problems = computed(() => listProblems(detail.value?.chapters ?? []))
const results = computed(() => keyword.value ? problems.value.filter(row =>
  ('p' + row.id).includes(keyword.value) || row.title.toLowerCase().includes(keyword.value)) : [])
const currentPage = computed(() => Math.min(searchPage.value, Math.max(1, Math.ceil(results.value.length / pageSize))))
const searchRows = computed(() => results.value.slice((currentPage.value - 1) * pageSize, currentPage.value * pageSize))

function changePage(page: number) {
  searchPage.value = page
  searchBox.value?.scrollIntoView({ block: 'start' })
}

watch(keyword, () => { searchPage.value = 1 })

async function load() {
  loading.value = true
  try {
    detail.value = await listApi.detail(Number(route.params.id))
    // v0.82 恢复展开快照（sessionStorage 会话级）：从题单点题离开后浏览器返回，
    // 章节/小节保持离开时的展开样子；新会话/新标签页无快照，回落默认静默
    let savedY = 0
    try {
      const saved = sessionStorage.getItem(expandKey())
      expanded.value = saved ? JSON.parse(saved) ?? {} : {}
      savedY = Number(sessionStorage.getItem(scrollKey()) || 0)
    } catch {
      expanded.value = {}
    }
    // v0.82.1 恢复滚动位置（与展开快照同款会话级）：nextTick 后内容仍在分帧长高
    //（el-table 行渲染+展开树插入），双 rAF 等布局稳定再滚；Chrome scroll anchoring
    // 会在内容长高时按锚点调整滚动（ego 实锤快照 2000 被冲成 31268），chapters 子树禁锚
    await nextTick()
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        if (savedY > 0) window.scrollTo(0, savedY)
      }),
    )
  } finally {
    loading.value = false
  }
}

// v0.82 展开快照按题单 id 隔离
function expandKey(): string {
  return `soj-list-expand:${route.params.id}`
}

// v0.82.1 滚动位置快照（同会话级同题单隔离）：点题离开时记录视口位置，返回恢复
function scrollKey(): string {
  return `soj-list-scroll:${route.params.id}${keyword.value && tab.value === 'problems' ? ':search' : ''}`
}

onBeforeRouteLeave(() => {
  try { sessionStorage.setItem(scrollKey(), String(window.scrollY)) } catch { /* 禁用存储时仍可离开 */ }
})

// 展开/收起/全部展开/目录直达任一变更即写快照（深度 watch，与渲染同源零漏记）
watch(expanded, v => {
  try { sessionStorage.setItem(expandKey(), JSON.stringify(v)) } catch { /* 保留内存中的展开状态 */ }
}, { deep: true })

onMounted(() => {
  tab.value = lq.str('tab') === 'rank' ? 'rank' : 'problems'
  rankPage.value = lq.num('rp')
  // v0.82.1 接管滚动恢复：浏览器原生 history.scrollRestoration=auto 在 SPA 重挂载场景
  // 会拿陈旧历史位置异步覆盖（ego 实锤快照 2000 被冲成 31268），本页滚动全由快照管
  history.scrollRestoration = 'manual'
  load()
})
onBeforeUnmount(() => {
  history.scrollRestoration = 'auto' // 离开本页还原浏览器默认行为，不影响其他页面
})
watch(() => route.params.id, load)

const solvedByDiff = computed(() => {
  const out = Array<number>(10).fill(0)
  for (const e of problems.value) {
    if (e.status === 'Accepted' && e.difficulty >= 1 && e.difficulty <= 10) out[e.difficulty - 1]++
  }
  return out
})

// 收藏星（v0.89 铺开）：toggle 后按返回态回写——同题可重复挂载于多章/节，全树同步该题星态；
// 不乐观更新，失败拦截器统一 toast 星标保持原态；在途锁防连点双翻转
const favBusy = ref(false)
async function onToggleFavorite(row: { id: number }) {
  if (favBusy.value) return
  favBusy.value = true
  try {
    const res = await problemApi.toggleFavorite(row.id)
    for (const ch of detail.value?.chapters ?? []) {
      for (const e of ch.problems) if (e.id === row.id) e.favorite = res.favorited
      for (const sec of ch.sections) for (const e of sec.problems) if (e.id === row.id) e.favorite = res.favorited
    }
  } catch {
    /* 失败已 toast，星标保持原态 */
  } finally {
    favBusy.value = false
  }
}

// 整行点击跳题（对齐题库/作业交互）：锁题冻结行组件内已挡（不可点）
function problemHref(row: { id: number }) {
  const search = listSearch({ kw: query.value, page: currentPage.value })
  return problemPath(row.id, { kind: 'list', id: Number(route.params.id) }, undefined, search)
}

function onRowToProblem(row: { id: number }) {
  router.push(problemHref(row))
}

const chapters = computed(() => {
  const count = (entries: ListProblemEntry[]) => entries.reduce((n, p) => n + Number(p.status === 'Accepted'), 0)
  return (detail.value?.chapters ?? []).map(ch => {
    const sections = ch.sections.map(sec => ({ ...sec, solved: count(sec.problems) }))
    return {
      ...ch, sections,
      solved: count(ch.problems) + sections.reduce((n, sec) => n + sec.solved, 0),
      total: ch.problems.length + sections.reduce((n, sec) => n + sec.problems.length, 0),
    }
  })
})

function toggle(key: string) {
  expanded.value[key] = !expanded.value[key]
}
// 全部展开/收起：章节与小节一起
function expandAll(v: boolean) {
  const next: Record<string, boolean> = {}
  for (const ch of detail.value?.chapters ?? []) {
    next[`ch:${ch.no}`] = v
    for (const s of ch.sections) next[`sec:${ch.no}:${s.no}`] = v
  }
  expanded.value = next
}
const allExpanded = computed(() => {
  const chs = detail.value?.chapters ?? []
  return (
    chs.length > 0 &&
    chs.every(
      (c) => expanded.value[`ch:${c.no}`] && c.sections.every((s) => expanded.value[`sec:${c.no}:${s.no}`]),
    )
  )
})

const anyExpanded = computed(() => Object.values(expanded.value).some(Boolean))
const tocOpen = ref<Record<string, boolean>>({})
const currentChapter = ref('')
const outline = ref<HTMLElement>()

// 用主列章节边界定位阅读位置。每帧最多一次二分查找，不遍历已展开的题目行。
let frame = 0
function trackChapter() {
  if (frame) return
  frame = requestAnimationFrame(() => {
    frame = 0
    const rows = outline.value?.children
    if (!rows?.length || tab.value !== 'problems') {
      currentChapter.value = ''
      return
    }
    let lo = 0
    let hi = rows.length
    const line = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--soj-sticky-top')) || 84
    while (lo < hi) {
      const mid = (lo + hi) >> 1
      if (rows[mid].getBoundingClientRect().top <= line + 16) lo = mid + 1
      else hi = mid
    }
    currentChapter.value = rows[Math.max(0, lo - 1)].getAttribute('data-no') ?? ''
  })
}
useListener(window, 'scroll', trackChapter, { passive: true })
useListener(window, 'resize', trackChapter)
watch([outline, tab, expanded], trackChapter, { deep: true, flush: 'post' })
onBeforeUnmount(() => cancelAnimationFrame(frame))

const secTotal = computed(() => detail.value?.chapters.reduce((n, c) => n + c.sections.length, 0) ?? 0)

// 目录跳转目标闪蓝提示（v0.70）：rAF 时 v-if 懒挂载已完成，挂 .flash 类
// （::before 覆盖层 700ms 后摘类、0.9s 淡出），滚过去一眼能找到落点
function flashTarget(id: string) {
  requestAnimationFrame(() => {
    const target = document.getElementById(id)
    const el = target?.querySelector<HTMLElement>('.chead') ?? target
    if (!el) return
    el.focus({ preventScroll: true })
    el.scrollIntoView({ behavior: 'smooth', block: 'start' })
    el.classList.add('flash')
    window.setTimeout(() => el.classList.remove('flash'), 700)
  })
}

function jumpTo(ch: ListChapter) {
  expanded.value[`ch:${ch.no}`] = true
  currentChapter.value = ch.no
  tab.value = 'problems'
  query.value = ''
  flashTarget(`chap-${ch.no}`)
}

function jumpToSec(ch: ListChapter, sec: ListChapter['sections'][number]) {
  expanded.value[`ch:${ch.no}`] = true
  expanded.value[`sec:${ch.no}:${sec.no}`] = true
  tocOpen.value[ch.no] = true
  currentChapter.value = ch.no
  tab.value = 'problems'
  query.value = ''
  flashTarget(`sec-${ch.no}-${sec.no}`)
}

// ---- 排名 Tab ----
const rank = ref<ListRankResult | null>(null)
const rankLoading = ref(false)
const rankPage = ref(1)
const rankTotal = ref(0)

async function loadRank() {
  rankLoading.value = true
  try {
    const r = await listApi.rank(Number(route.params.id), rankPage.value)
    rank.value = r
    rankTotal.value = r.total
  } finally {
    rankLoading.value = false
  }
}
watch([tab, keyword, searchPage, rankPage], () => {
  const ranking = tab.value === 'rank'
  lq.sync({
    tab: ranking ? 'rank' : undefined,
    rp: ranking && rankPage.value > 1 ? rankPage.value : undefined,
    kw: ranking ? undefined : query.value.trim(),
    page: !ranking && keyword.value && searchPage.value > 1 ? searchPage.value : undefined,
  })
})
watch(tab, t => {
  if (t === 'rank' && !rank.value) loadRank()
})
function onRankPage(p: number) {
  rankPage.value = p
  loadRank()
}

const pctOf = (n: number) => (detail.value?.total ? Math.round((n / detail.value.total) * 100) : 0)
</script>

<template>
  <div v-loading="loading">
    <template v-if="detail">
      <PageShell aside-id="study-tools" :hide-aside="!detail.manageable && !chapters.length">
        <StudyHeader
          kind="list" :seed="detail.id" :title="detail.title" :crumbs="listCrumbs(detail.id, detail.title)"
          :rail-label="detail.manageable ? '题单管理' : chapters.length ? '章节目录' : ''"
        >
          <template #badges>
            <el-tag v-if="detail.hidden" size="small" type="warning">已隐藏</el-tag>
          </template>
          <template #meta>
            <span><Layers />{{ detail.chapters.length }} 章<template v-if="secTotal"> · {{ secTotal }} 节</template></span>
            <span><BookOpen />{{ detail.total }} 题</span>
            <time :datetime="detail.created_at"><CalendarDays />{{ fmtDay(detail.created_at) }} 创建</time>
          </template>
          <MdView v-if="detail.intro" :html="detail.intro_html ?? ''" />
          <StudyProgress v-if="detail.total" :solved="detail.solved" :total="detail.total" />
        </StudyHeader>

        <StudyToolbar
          v-model="tab" v-model:query="query" :filters="filters" label="题单内容"
          :placeholder="tab === 'problems' && detail.total ? '搜索题号或题名' : undefined"
          :matches="results.length"
        >
          <div v-if="tab === 'problems' && chapters.length && !keyword" class="button-row bulk">
            <el-button size="small" link type="primary" :disabled="allExpanded" @click="expandAll(true)">全部展开</el-button>
            <el-button size="small" link type="primary" :disabled="!anyExpanded" @click="expandAll(false)">全部收起</el-button>
          </div>
        </StudyToolbar>

        <div v-show="tab === 'problems'">
          <el-empty
            v-if="!detail.chapters.length"
            description="这个题单还没有章节"
            :image-size="70"
          />
          <div v-else-if="keyword" ref="searchBox" class="card search-results">
            <ProblemTable
              v-if="searchRows.length" :rows="searchRows" favorite clickable locked-frozen
              :title-to="problemHref"
              @row-click="onRowToProblem" @toggle-favorite="onToggleFavorite"
            />
            <el-empty v-else description="题单中没有符合条件的题目" :image-size="64">
              <PageCrumbs :items="[{ label: '章节目录', select: () => query = '' }, { label: '搜索结果' }]" />
            </el-empty>
            <div v-if="results.length > pageSize" class="pager">
              <ListPager :current-page="currentPage" :total="results.length" :page-size="pageSize" @current-change="changePage" />
            </div>
          </div>
          <div v-else ref="outline" class="chapters">
            <div v-for="ch in chapters" :id="`chap-${ch.no}`" :key="ch.no" class="chapter card" :data-no="ch.no">
              <button type="button" class="chead" :aria-expanded="!!expanded[`ch:${ch.no}`]" :class="{ open: expanded[`ch:${ch.no}`] }" @click="toggle(`ch:${ch.no}`)">
                <span class="cno mono">{{ ch.no }}</span>
                <span class="ctitle">
                  {{ outlineTitle(ch.no, ch.title) }}<span v-if="ch.sections.length" class="sub-count">{{ ch.sections.length }} 节</span>
                  <small v-if="ch.desc" class="cdesc">{{ ch.desc }}</small>
                </span>
                <StudyProgress class="count-progress" compact :solved="ch.solved" :total="ch.total" />
                <ChevronDown :size="18" class="chevron" aria-hidden="true" />
              </button>
              <!-- v-if 懒挂载（v0.62 挂载冻结根治批）：折叠章不建组件树（原 v-show 全量
                   挂载，大题单 300~600 题 = 同量 FitTags/表格一次建完） -->
              <div v-if="expanded[`ch:${ch.no}`]" class="cbody">
                <!-- 章直挂题（v0.89 统一 ProblemTable + 收藏铺开：对齐题库六列含通过率与收藏星，
                     整行可点跳题；锁题行冻结） -->
                <div v-if="ch.problems.length" class="sec-table">
                  <ProblemTable
                    :rows="ch.problems"
                    class="ptable"
                    favorite
                    clickable
                    locked-frozen
                    :title-to="problemHref"
                    @row-click="onRowToProblem"
                    @toggle-favorite="onToggleFavorite"
                  />
                </div>

                <!-- 小节：独立折叠条 + 各自表格（表头在小节内） -->
                <div v-for="sec in ch.sections" :key="sec.no" class="sec-block">
                  <button
                    :id="`sec-${ch.no}-${sec.no}`"
                    type="button"
                    class="sbar"
                    :aria-expanded="!!expanded[`sec:${ch.no}:${sec.no}`]"
                    :class="{ open: expanded[`sec:${ch.no}:${sec.no}`] }"
                    @click="toggle(`sec:${ch.no}:${sec.no}`)"
                  >
                    <span class="cno mono">{{ sec.no }}</span>
                    <span class="stitle">
                      {{ outlineTitle(sec.no, sec.title) }}
                      <small v-if="sec.desc" class="cdesc">{{ sec.desc }}</small>
                    </span>
                    <StudyProgress class="count-progress" compact :solved="sec.solved" :total="sec.problems.length" />
                    <ChevronDown :size="16" class="chevron" aria-hidden="true" />
                  </button>
                  <!-- v-if 懒挂载（v0.62）：同章节折叠体口径，折叠小节不建表格 -->
                  <div v-if="expanded[`sec:${ch.no}:${sec.no}`]" class="sec-table">
                    <ProblemTable
                      v-if="sec.problems.length"
                      :rows="sec.problems"
                      class="ptable"
                      favorite
                      clickable
                      locked-frozen
                      :title-to="problemHref"
                      @row-click="onRowToProblem"
                      @toggle-favorite="onToggleFavorite"
                    />
                    <p v-else class="hint sempty">本节暂无题目</p>
                  </div>
                </div>

                <p v-if="!ch.problems.length && !ch.sections.length" class="hint cempty">本章暂无内容</p>
              </div>
            </div>
          </div>
        </div>

        <div v-show="tab === 'rank'" v-loading="rankLoading" class="rank-wrap card">
          <div class="rank-me">
            <template v-if="rank?.me">
              我的排名 <b class="mono">#{{ rank.me.rank }}</b>
              <span>已通过 {{ rank.me.solved }}/{{ detail.total }}</span>
            </template>
            <template v-else>通过题目后即可参与排名</template>
            <span class="mono dim">{{ rankTotal }} 人参与排名</span>
          </div>
          <el-table :data="rank?.items ?? []" stripe :row-class-name="({ row }: { row: { uid: number } }) => row.uid === userStore.uid ? 'me-row' : ''">
            <el-table-column label="名次" :width="compact ? 56 : 88">
              <template #default="{ row }">
                <span v-if="row.rank >= 1 && row.rank <= 3" role="img" :aria-label="`第 ${row.rank} 名`">{{ ['🥇','🥈','🥉'][row.rank - 1] }}</span>
                <b v-else class="mono">{{ row.rank }}</b>
              </template>
            </el-table-column>
            <el-table-column label="选手" :min-width="compact ? 150 : 220">
              <template #default="{ row }">
                <UserNameLevel :name="row.nickname || row.username" :level="row.level" :uid="row.uid" :me="row.uid === userStore.uid" />
                <div v-if="compact" class="rank-mobile">{{ row.solved }} 题 · {{ pctOf(row.solved) }}%</div>
              </template>
            </el-table-column>
            <el-table-column v-if="!compact" label="解题数" width="100">
              <template #default="{ row }">
                <span class="mono">{{ row.solved }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!compact" label="完成度" min-width="180">
              <template #default="{ row }">
                <div class="rpct">
                  <div class="rpct-bar"><div class="rpct-in" :style="{ width: `${pctOf(row.solved)}%` }" /></div>
                  <span class="mono dim">{{ pctOf(row.solved) }}%</span>
                </div>
              </template>
            </el-table-column>
          </el-table>
          <div v-if="rankTotal > (rank?.page_size ?? 100)" class="pager">
            <ListPager
              with-total
              :total="rankTotal"
              :page-size="rank?.page_size ?? 100"
              :current-page="rankPage"
              @current-change="onRankPage"
            />
          </div>
        </div>

        <template #aside>
          <!-- 副列原则（web-design.md）：管理卡第一——编辑等权限入口（删除入口在编辑器） -->
          <RailCard v-if="detail.manageable" title="题单管理" class="aside-card">
            <el-button type="primary" class="rail-action" @click="router.push(`/lists/${detail.id}/edit`)">编辑题单</el-button>
            <p v-if="detail.hidden" class="study-rail-note">该题单已隐藏，学生暂时不可见。</p>
          </RailCard>

          <RailCard v-if="detail.total" title="难度分布" class="aside-card">
            <DiffChart :total="detail.difficulties" :solved="solvedByDiff" :height="86" />
            <p class="chart-tip">柱高表示题数，底部实色表示已通过。</p>
          </RailCard>

          <RailCard v-if="chapters.length" title="章节目录" class="aside-card toc-card">
            <template #actions><span class="toc-count">{{ chapters.length }} 章 · {{ secTotal }} 节</span></template>
            <div class="toc">
              <div v-for="ch in chapters" :key="ch.no" class="toc-group">
                <div class="toc-chap" :class="{ active: currentChapter === ch.no }">
                  <button class="toc-row" :aria-current="currentChapter === ch.no ? 'location' : undefined" @click="jumpTo(ch)">
                    <span class="toc-index mono">{{ ch.no.padStart(2, '0') }}</span>
                    <span class="toc-title">{{ outlineTitle(ch.no, ch.title) }}</span>
                  </button>
                  <button
                    v-if="ch.sections.length" class="toc-chevron" :aria-expanded="!!tocOpen[ch.no]"
                    :aria-label="`${tocOpen[ch.no] ? '收起' : '展开'}第 ${ch.no} 章小节`"
                    @click="tocOpen[ch.no] = !tocOpen[ch.no]"
                  >
<ChevronRight :size="16" aria-hidden="true" />
</button>
                </div>
                <div v-if="tocOpen[ch.no]" class="toc-sub">
                  <button v-for="sec in ch.sections" :key="sec.no" class="toc-row sub" @click="jumpToSec(ch, sec)">
                    <span class="cno mono">{{ sec.no }}</span>
                    <span class="toc-title">{{ outlineTitle(sec.no, sec.title) }}</span>
                  </button>
                </div>
              </div>
            </div>
          </RailCard>
        </template>
      </PageShell>
    </template>
    <el-empty v-else-if="!loading" description="题单不存在" :image-size="90">
      <PageCrumbs :items="[{ label: '题单', to: '/lists' }, { label: '题单不存在' }]" />
    </el-empty>
  </div>
</template>

<style scoped>
.bulk { display: flex; align-items: center; gap: var(--soj-sp-12); white-space: nowrap; }

.search-results {
  padding: var(--soj-sp-16);
  scroll-margin-top: var(--soj-sticky-top);
}

.chapters {
  overflow-anchor: none;
  container-type: inline-size;
  display: grid;
  gap: var(--soj-sp-14);
  grid-template-columns: minmax(0, 1fr);
}

.chapter { overflow: hidden; }
.chead, .sbar { scroll-margin-top: var(--soj-sticky-top); }
.sec-block { border-top: 1px solid var(--soj-line); }

.chead, .sbar {
  position: relative;
  display: grid;
  width: 100%;
  grid-template-columns: auto minmax(0, 1fr) minmax(160px, 24%) auto;
  gap: var(--soj-sp-14);
  align-items: center;
  padding: var(--soj-sp-16) var(--soj-sp-20);
  background: var(--soj-card);
  border: none;
  color: var(--soj-heading);
  cursor: pointer;
  text-align: left;
  font: inherit;
}

.sbar {
  padding-left: var(--soj-sp-48);
  padding-block: var(--soj-sp-12);
  font-size: var(--soj-fs-14);
}

.chead:hover, .sbar:hover { background: var(--soj-surface-2); }

.chead.open, .sbar.open {
  background: var(--soj-blue-soft);
  box-shadow: inset 3px 0 var(--soj-blue);
}

.chead:focus-visible, .sbar:focus-visible {
  outline: 2px solid var(--soj-blue);
  outline-offset: -2px;
}

.chevron { color: var(--soj-ink-3); transition: transform .16s; }
.open > .chevron { transform: rotate(180deg); color: var(--soj-blue); }

.cno {
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  font-variant-numeric: tabular-nums;
}

.chead .cno {
  display: grid;
  place-items: center;
  min-width: 34px;
  min-height: 34px;
  border-radius: var(--el-border-radius-base);
  color: var(--soj-blue);
  background: var(--soj-blue-soft);
  font-weight: var(--soj-fw-bold);
}

.chead.open .cno { background: var(--soj-blue); color: var(--soj-white); }
.ctitle, .stitle { overflow-wrap: anywhere; line-height: 1.6; font-weight: var(--soj-fw-emphasis); }
.ctitle { font-size: var(--soj-fs-section); font-weight: var(--soj-fw-bold); }
.cdesc { display: block; }
.sub-count {
  margin-left: var(--soj-sp-10);
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-regular);
  color: var(--soj-ink-3);
  white-space: nowrap;
}

.sec-table { padding: var(--soj-sp-12) var(--soj-sp-16); }
.sempty, .cempty, .chart-tip, .rank-mobile {
  margin: var(--soj-sp-12) 0 0;
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-13);
}

.sempty, .cempty { text-align: center; padding: var(--soj-sp-16); margin: 0; }
.rank-mobile { margin: var(--soj-sp-4) 0 0; }

@container (max-width: 530px) {
  .chead, .sbar {
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: var(--soj-sp-4) var(--soj-sp-10);
    padding: var(--soj-sp-12) var(--soj-sp-14);
  }

  .sbar { padding-left: var(--soj-sp-24); }
  .count-progress { grid-row: 2; grid-column: 2 / 4; }
  .sec-table { padding: var(--soj-sp-6); }
}

/* 目录跳转目标闪蓝（v0.70）：::before 覆盖层淡出、不动布局；jumpTo 里挂/摘 .flash */
.chead::before,
.sbar::before {
  content: '';
  position: absolute;
  inset: 0;
  background: rgb(var(--soj-blue-hi-rgb) / 0.22);
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.9s ease-out;
}

.chead.flash::before,
.sbar.flash::before {
  opacity: 1;
  transition: none;
}

.cdesc {
  font-weight: var(--soj-fw-regular);
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-12);
}

.rank-wrap {
  padding: var(--soj-sp-16);
  min-height: 200px;
}

.rank-me {
  padding: var(--soj-sp-12) var(--soj-sp-16);
  border-radius: var(--el-border-radius-base);
  background: var(--soj-blue-soft);
  justify-content: space-between;
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: var(--soj-sp-10);
  margin-bottom: var(--soj-sp-12);
  font-size: var(--soj-fs-14);
  color: var(--soj-heading);
}

.rank-me b {
  font-size: var(--soj-fs-18);
  color: var(--soj-blue);
}

.rank-me .dim {
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-12);
}

.rpct {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
}

.rpct-bar {
  flex: 1 1 auto;
  max-width: 180px;
  height: 6px;
  border-radius: 999px;
  background: var(--soj-surface-2);
  overflow: hidden;
}

.rpct-in {
  height: 100%;
  border-radius: 999px;
  background: linear-gradient(90deg, var(--soj-blue-hi), var(--soj-teal));
}

.rpct .dim {
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-3);
}

/* 副列需和章节列表等高，才能让目录在列内吸顶。 */
.page-shell :deep(.side-col) { align-self: stretch; }
.toc-card { position: sticky; top: var(--soj-sticky-top); }
.toc-count { font-size: var(--soj-fs-13); color: var(--soj-ink-3); }
.toc { max-height: min(420px, 60vh); overflow-y: auto; }
.toc-group + .toc-group { margin-top: var(--soj-sp-4); }
.toc-chap, .toc-row, .toc-chevron {
  display: flex;
  gap: var(--soj-sp-8);
  align-items: center;
  border-radius: var(--el-border-radius-base);
}
.toc-row, .toc-chevron {
  background: transparent;
  border: 0;
  cursor: pointer;
  font: inherit;
  text-align: left;
  padding: var(--soj-sp-8);
  color: var(--soj-heading);
  font-size: var(--soj-fs-14);
}
.toc-row { flex: 1; min-width: 0; font-weight: var(--soj-fw-emphasis); }
.toc-title { overflow-wrap: anywhere; }
.toc-index {
  display: grid;
  place-items: center;
  flex: none;
  width: 28px;
  height: 26px;
  color: var(--soj-blue-deep);
  font-size: var(--soj-fs-12);
  border-radius: var(--el-border-radius-small);
  background: var(--soj-blue-soft);
}
.toc-chap:hover, .toc-chap.active, .toc-row.sub:hover { background: var(--soj-blue-soft); }
.active .toc-row, .toc-row.sub:hover, .toc-chevron:hover { color: var(--soj-blue-deep); }
.active .toc-index { background: var(--soj-blue); color: var(--soj-white); }
.toc-chevron { color: var(--soj-ink-3); }
.toc-chevron svg { transition: transform .16s; }
.toc-chevron[aria-expanded="true"] svg { transform: rotate(90deg); }
.toc-sub {
  margin-left: var(--soj-sp-20);
  border-left: 1px solid var(--soj-line-2);
  padding-left: var(--soj-sp-8);
}
.toc-row.sub {
  width: 100%;
  color: var(--soj-ink-2);
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-regular);
}

@media (max-width: 992px) {
  .toc-card { position: static; }
}

@media (max-width: 600px) {
  .bulk { margin-left: auto; }
  .rank-wrap, .search-results { padding: var(--soj-sp-12); }
}
</style>
