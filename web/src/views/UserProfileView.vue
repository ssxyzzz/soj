<script setup lang="ts">
// 本人与他人共用公开主页。资料和副列常驻，主列按页签显示，隐藏题由服务端按观察者权限剔除。
import { computed, ref, shallowReactive, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ChartColumn, ChevronRight, History, Medal, Orbit, BookX, Star, Trophy } from 'lucide-vue-next'

import ListPager from '@/components/ListPager.vue'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import ProfileHeader from '@/components/profile/ProfileHeader.vue'
import GrowthOverview from '@/components/profile/GrowthOverview.vue'
import AchievementWall from '@/components/profile/AchievementWall.vue'
import AchievementDialog from '@/components/profile/AchievementDialog.vue'
import { displayBadges } from '@/components/profile/achievements'
import KnowledgeMap from '@/components/profile/KnowledgeMap.vue'
import RecentSubmissionList from '@/components/profile/RecentSubmissionList.vue'
import TierBadge from '@/components/TierBadge.vue'
import { gameApi, userApi } from '@/api'
import { useListQuery } from '@/composables/useListQuery'
import { useTagTreeStore } from '@/stores/tagtree'
import type { Achievement, UserPage, UserPageFirstAC } from '@/types'
import { fmtDate } from '@/utils/format'

const route = useRoute()
const router = useRouter()
const uid = computed(() => Number(route.params.id))
const tree = useTagTreeStore()
const selectedBadge = ref<Achievement>()
const showRecent = ref(false)

const page = ref<UserPage | null>(null)
const loading = ref(true)
const notFound = ref(false)

watch(uid, async (id, _, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  loading.value = true
  notFound.value = false
  page.value = null
  selectedBadge.value = undefined
  showRecent.value = false
  try {
    const profile = await userApi.profile(id)
    if (!stale) page.value = profile
  } catch (e) {
    if (!stale && (e as { response?: { status?: number } })?.response?.status === 404) notFound.value = true
  } finally {
    if (!stale) loading.value = false
  }
}, { immediate: true })

// 页签数据在本次访问中复用。成就墙和资料卡共享解锁记录。
function profileTab<K extends string, T extends { list: unknown[] }>(
  value: K, label: string, empty: string, request: () => Promise<T>,
) {
  const item = shallowReactive({
    value, label, empty, load,
    data: undefined as T | undefined,
    loading: false,
    failed: false,
  })
  async function load() {
    if (item.loading || item.data) return
    item.loading = true
    item.failed = false
    try {
      item.data = await request()
    } catch {
      item.failed = true
    } finally {
      item.loading = false
    }
  }
  return item
}

// 换用户时重建页签，旧请求即使稍后返回，也只会写回旧用户的页签。
const achievementTab = computed(() => {
  const id = uid.value
  return profileTab('achievements', '成就墙', '暂无成就', () => gameApi.achievements(id))
})
const tabs = computed(() => {
  const id = uid.value
  return [
    { value: 'activity' as const, label: '难度完成图' },
    achievementTab.value,
    profileTab('starmap', '知识星图', '还没有知识点记录', async () => {
      const [progress] = await Promise.all([gameApi.starmap(id), tree.ensure()])
      if (!tree.loaded) throw new Error('读取知识树失败')
      return progress
    }),
    profileTab('favorites', '收藏夹', '还没有收藏的题目', () => gameApi.favorites(id)),
    profileTab('wrongbook', '错题本', '还没有错题', () => gameApi.wrongbook(id)),
  ] as const
})
const tabIcons = { activity: ChartColumn, achievements: Medal, starmap: Orbit, favorites: Star, wrongbook: BookX }
const badges = computed(() => displayBadges(achievementTab.value.data?.list ?? [], page.value?.display_badges))
const lq = useListQuery()
const tab = computed(() => {
  const selected = lq.str('tab')
  return tabs.value.find(t => t.value === selected) ?? tabs.value[0]
})
function selectTab(value: string) {
  lq.sync({ tab: value === 'activity' ? undefined : value })
}
watch(page, profile => {
  if (profile) void achievementTab.value.load()
})
watch([page, tab], ([profile, current]) => {
  if (profile && current.value !== 'activity') void current.load()
})

// ---- 时间范围按首次 AC 时间筛选，切换主页页签时保留图表和列表的选择 ----
const WINDOWS = [
  { key: 'all', label: '全部', ms: 0 },
  { key: 'y', label: '近1年', ms: 365 * 864e5 },
  { key: 'm', label: '近1月', ms: 30 * 864e5 },
  { key: 'w', label: '近1周', ms: 7 * 864e5 },
  { key: 'd', label: '近1天', ms: 864e5 },
] as const
type WinKey = (typeof WINDOWS)[number]['key']
const win = ref<WinKey>('all')
const winMs = computed(() => WINDOWS.find((w) => w.key === win.value)?.ms ?? 0)

const filtered = computed(() =>
  (page.value?.first_ac ?? []).filter(
    (e) => !winMs.value || Date.now() - Date.parse(e.first_ac_at) <= winMs.value,
  ),
)
const counts = computed(() => {
  const c = Array<number>(10).fill(0)
  for (const e of filtered.value) {
    if (e.difficulty >= 1 && e.difficulty <= 10) c[e.difficulty - 1]++
  }
  return c
})
// 分组（非空难度档）；柱状图与下方题目列表共用
const groups = computed(() => {
  const gs: { d: number; items: UserPageFirstAC[] }[] = []
  for (let d = 1; d <= 10; d++) {
    const items = filtered.value.filter((e) => e.difficulty === d)
    if (items.length) gs.push({ d, items })
  }
  return gs
})

// 点击柱子切换下方题目列表。时间范围内没有该档记录时选中首个非空档。
const sel = ref(0)
watch(uid, () => {
  win.value = 'all'
  sel.value = 0
})
const effSel = computed(() => (groups.value.some((g) => g.d === sel.value) ? sel.value : groups.value[0]?.d ?? 0))
const selItems = computed(() => groups.value.find((g) => g.d === effSel.value)?.items ?? [])
// 组内分页（v0.85 用户拍板，替代 v0.63 截断展开）：每页 20 条，超过一页出翻页器；
// 切档/换窗/换用户回第一页
const PAGE_SIZE = 20
const groupPage = ref(1)
const shownItems = computed(() =>
  selItems.value.slice((groupPage.value - 1) * PAGE_SIZE, groupPage.value * PAGE_SIZE),
)
watch([sel, win, () => page.value?.id], () => {
  groupPage.value = 1
})

// 柱高按真实做题数线性等比（2026-10-27 用户拍板，弃最高档归一口径）：
// 每题 1px、初始4px、240px 封顶（236 题满高；到顶后靠柱顶数字区分）；零档 4px 灰桩。
function barH(d: number): string {
  const c = counts.value[d - 1]
  if (!c) return '4px'
  return `${Math.min(c+4, 240)}px`
}

// ---- 比赛历史行状态 ----
function contestTag(ct: NonNullable<UserPage['contests']>[number]) {
  if (ct.status === 'running') return { label: '进行中', cls: 'running' }
  if (ct.status === 'scheduled') return { label: '未开始', cls: 'scheduled' }
  if (ct.result === 'published') return { label: '已公布', cls: 'ended' }
  return { label: '成绩未公布', cls: 'scheduled' }
}
</script>

<template>
  <div v-loading="loading">
    <template v-if="page">
      <PageShell>
        <template #standalone>
          <ProfileHeader :profile="page" :badges="badges" @inspect="selectedBadge = $event" />
        </template>

        <nav class="soj-seg page-seg profile-tabs" aria-label="用户主页内容">
          <button
            v-for="t in tabs" :key="t.value" type="button" :class="{ on: tab.value === t.value }"
            :aria-pressed="tab.value === t.value" @click="selectTab(t.value)"
          >
            <component :is="tabIcons[t.value]" :size="16" :stroke-width="1.7" aria-hidden="true" />{{ t.label }}
          </button>
        </nav>

        <KnowledgeMap
          v-if="tab.value === 'starmap' && tab.data && tree.nodes.length"
          :key="uid" :uid="uid" :tree="tree.nodes" :progress="tab.data.list"
        />
        <section v-else class="card profile-panel" :aria-label="tab.label">
          <template v-if="tab.value === 'activity'">
            <div class="done-head">
              <h3>已通过 {{ filtered.length }} 题</h3>
              <div class="soj-seg seg" role="group" aria-label="首次通过时间">
                <button
                  v-for="w in WINDOWS"
                  :key="w.key"
                  type="button"
                  :class="{ on: win === w.key }"
                  :aria-pressed="win === w.key"
                  @click="win = w.key"
                >
                  {{ w.label }}
                </button>
              </div>
            </div>

            <!-- 柱状图（完成数按档位色轴；柱下难度勋章；点柱子切换下方题目列表） -->
            <div class="dchart">
              <button
                v-for="d in 10"
                :key="d"
                class="dbar"
                :class="[`diff-${d}`, { sel: effSel === d, zero: !counts[d - 1] }]"
                :title="counts[d - 1] ? `D${d} · ${counts[d - 1]} 题` : `D${d} 无记录`"
                :aria-pressed="effSel === d"
                :disabled="!counts[d - 1]"
                @click="sel = d"
              >
                <span class="v mono">{{ counts[d - 1] || '' }}</span>
                <i class="bar" :style="{ height: barH(d) }" />
                <TierBadge :tier="d" kind="difficulty" size="sm" />
              </button>
            </div>

            <el-empty v-if="!effSel" description="该时间窗内还没有 AC 记录" :image-size="60" />
            <div v-else class="dlist">
              <div class="dlist-head">
                <TierBadge :tier="effSel" kind="difficulty" size="sm" />
                <span class="dcount mono">{{ selItems.length }} 题</span>
              </div>
              <div class="glist">
                <div v-for="e in shownItems" :key="e.pid" class="prow">
                  <router-link class="plink" :to="`/problems/${e.pid}`">
                    <span class="mono pid">P{{ e.pid }}</span> {{ e.title }}
                  </router-link>
                  <el-tag v-if="e.hidden" size="small" type="danger" effect="plain" class="hid">隐藏</el-tag>
                  <span class="when mono">{{ fmtDate(e.first_ac_at) }}</span>
                </div>
                <!-- 组内翻页（v0.85）：超过一页才出，样式对齐排行榜 pager -->
                <div v-if="selItems.length > PAGE_SIZE" class="pager">
                  <ListPager
                    :total="selItems.length"
                    :page-size="PAGE_SIZE"
                    :current-page="groupPage"
                    @current-change="(p: number) => (groupPage = p)"
                  />
                </div>
              </div>
            </div>
          </template>
          <el-empty v-else-if="tab.failed" :description="`${tab.label}加载失败`" :image-size="60">
            <el-button type="primary" @click="tab.load()">重试</el-button>
          </el-empty>
          <div v-else-if="!tab.data" v-loading="true" class="tab-loading" role="status" aria-label="加载中" />
          <el-empty v-else-if="!tab.data.list?.length || tab.value === 'starmap'" :description="tab.empty" :image-size="60" />
          <AchievementWall
            v-else-if="tab.value === 'achievements'"
            :items="tab.data.list" :unlocked="tab.data.unlocked" :badges="badges" @inspect="selectedBadge = $event"
          />
          <template v-else-if="tab.value === 'favorites'">
            <div class="done-head">
              <h3><TipLabel label="最近收藏" tip="按收藏时间从新到旧展示，最多 20 题" /></h3>
              <span class="dim">{{ tab.data.list.length }} 题</span>
            </div>
            <div class="wb-list">
              <router-link v-for="f in tab.data.list" :key="f.id" class="wb-row" :to="`/problems/${f.id}`">
                <TierBadge :tier="f.difficulty || 3" kind="difficulty" size="sm" />
                <span class="wb-title">{{ f.title }}</span>
                <span class="mono pid">P{{ f.id }}</span>
                <span class="wb-go">去做 →</span>
              </router-link>
            </div>
          </template>
          <template v-else-if="tab.value === 'wrongbook'">
            <div class="done-head">
              <h3><TipLabel label="待重做" tip="每日 1 次复仇 · 24h 前错过的题经验 ×1.5" /></h3>
              <span class="dim">{{ tab.data.list.length }} 题</span>
            </div>
            <div class="wb-list">
              <router-link v-for="w in tab.data.list" :key="w.pid" class="wb-row" :to="`/problems/${w.pid}`">
                <TierBadge :tier="w.difficulty || 3" kind="difficulty" size="sm" />
                <span class="wb-title">{{ w.title }}</span>
                <span class="mono pid">P{{ w.pid }}</span>
                <span class="wb-score">上次 {{ w.best_score }} 分</span>
                <span class="wb-go">去复仇 →</span>
              </router-link>
            </div>
          </template>
        </section>

        <template #aside>
          <GrowthOverview :game="page.game" />

          <RailCard class="aside-card">
            <template #title><span class="rail-heading"><History :size="17" />近期提交</span></template>
            <template v-if="page.recent?.length" #actions>
              <button type="button" class="recent-more" aria-label="查看全部近期提交" aria-haspopup="dialog" @click="showRecent = true">
                查看全部<ChevronRight :size="13" aria-hidden="true" />
              </button>
            </template>
            <RecentSubmissionList v-if="page.recent?.length" :items="page.recent" preview />
            <p v-else class="hint">还没有公开的提交记录。</p>
          </RailCard>

          <!-- 比赛历史：名次仅揭榜后显示；进行中/成绩未公布只出状态 -->
          <RailCard class="aside-card">
            <template #title><span class="rail-heading"><Trophy :size="17" />比赛历史</span></template>
            <template v-if="page.contests?.length">
              <div
                v-for="ct in page.contests"
                :key="ct.id"
                class="soj-mini-li crow"
                @click="router.push(`/contests/${ct.id}`)"
              >
                <div class="grow">
                  <div class="ctitle">{{ ct.title }}</div>
                  <div class="cmeta">
                    <span class="mini-tag" :class="contestTag(ct).cls">{{ contestTag(ct).label }}</span>
                    <span class="mono">{{ fmtDate(ct.start) }}</span>
                  </div>
                </div>
                <div v-if="ct.result === 'published' && ct.rank" class="rank-cell">
                  <b class="mono">#{{ ct.rank }}</b>
                  <span class="mono">{{ ct.score }} 分 · {{ ct.total_users }} 人</span>
                </div>
              </div>
            </template>
            <p v-else class="hint">还没有参加过比赛。</p>
          </RailCard>
        </template>
      </PageShell>
      <el-dialog
        v-if="page.recent?.length" v-model="showRecent" title="近期提交"
        width="1080px" align-center append-to-body destroy-on-close
      >
        <RecentSubmissionList :items="page.recent" />
      </el-dialog>
      <AchievementDialog
        v-if="selectedBadge" :key="page.id" :profile="page" :badge="selectedBadge" :badges="badges"
        @save="page.display_badges = $event" @close="selectedBadge = undefined"
      />
    </template>

    <el-empty v-else-if="notFound" description="用户不存在或已注销" :image-size="90">
      <el-button type="primary" @click="router.push('/rank')">去看看排名</el-button>
    </el-empty>
  </div>
</template>

<style scoped>
.profile-tabs {
  width: 100%;
  gap: var(--soj-sp-4);
  margin-bottom: var(--soj-sp-14);
  padding: var(--soj-sp-6);
  border-color: var(--soj-line);
  box-shadow: var(--soj-shadow-card);
}
.profile-tabs button {
  flex: 1;
  height: 36px;
  display: flex;
  place-content: center;
  align-items: center;
  gap: var(--soj-sp-6);
  font-size: var(--soj-fs-14);
  padding-inline: var(--soj-sp-6);
}
.profile-tabs button.on {
  background: linear-gradient(110deg, color-mix(in srgb, var(--soj-blue) 65%, var(--soj-teal)), var(--soj-blue) 72%);
}
.rail-heading { display: flex; align-items: center; gap: var(--soj-sp-10); }
.rail-heading svg { color: var(--soj-blue); }
@media (max-width: 620px) {
  .profile-tabs button { font-size: var(--soj-fs-13); }
  .profile-tabs svg { display: none; }
}
@media (max-width: 520px) {
  .soj-seg.profile-tabs {
    display: flex;
    flex-wrap: nowrap;
    gap: 0;
    border-radius: var(--soj-radius-pill);
    padding: var(--soj-sp-4);
  }
  .soj-seg.profile-tabs button { flex-basis: auto; padding-inline: 0; font-size: var(--soj-fs-12); }
}

.profile-panel {
  container: activity / inline-size;
  padding: var(--soj-sp-20) var(--soj-sp-24);
}

.tab-loading {
  min-height: 160px;
  isolation: isolate;
}

.done-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--soj-sp-12);
  flex-wrap: wrap;
}

.done-head h3 {
  margin: 0;
  font-size: var(--soj-fs-16);
  font-weight: var(--soj-fw-heavy);
  color: var(--soj-heading);
}

.seg {
  align-self: center;
  max-width: 100%;
  box-sizing: border-box;
}

.seg button { transition-property: color, background, box-shadow; }

/* 柱状图（难度完成图，2026-10-26）：柱色走 .diff-N 的 --dc 色轴，点柱切换下方题目列表 */
.dchart {
  margin-top: var(--soj-sp-16);
  display: flex;
  align-items: stretch;
  gap: var(--soj-sp-10);
}

.dbar {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-end;
  gap: var(--soj-sp-8);
  border: 0;
  background: transparent;
  padding: var(--soj-sp-6) var(--soj-sp-2);
  font: inherit;
  color: var(--dc, var(--soj-blue));
  cursor: pointer;
}

.dbar .v {
  min-height: 18px;
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-heading);
}

.dbar .bar {
  width: 36px;
  border-radius: 8px 8px 3px 3px;
  background: var(--dc, var(--soj-blue));
  opacity: 0.5;
  transition: opacity 0.15s;
}

.dbar:not(.zero):hover .bar {
  opacity: 0.8;
}

.dbar.sel .bar {
  opacity: 1;
  outline: 2px solid var(--soj-blue-line);
  outline-offset: 2px;
}

.dbar.zero {
  cursor: default;
}

.dbar.zero .bar {
  background: var(--soj-surface-2);
  opacity: 1;
}

.dbar.zero .v {
  visibility: hidden;
}

/* 选中档题目列表 */
.dlist {
  margin-top: var(--soj-sp-14);
}

.dlist-head {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  padding: 0 var(--soj-sp-2) var(--soj-sp-10);
}

.dcount {
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-12);
}

.glist {
  padding: var(--soj-sp-2) var(--soj-sp-6);
}

/* 组内分页器（v0.85 替代截断展开，与其他列表页一致：右对齐） */
.pager {
  display: flex;
  justify-content: flex-end;
  margin-top: var(--soj-sp-16);
  padding-bottom: var(--soj-sp-2);
}

.prow {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  padding: var(--soj-sp-8) var(--soj-sp-10);
  border-bottom: 1px dashed var(--soj-surface-2);
  font-size: var(--soj-fs-14);
}

.prow:last-child {
  border-bottom: none;
}

.plink {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--soj-heading);
  text-decoration: none;
}

.plink:hover {
  color: var(--soj-blue);
}

.pid {
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-12);
  margin-right: var(--soj-sp-2);
}

.hid {
  flex: none;
}

.when {
  flex: none;
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-3);
}

/* 副列 */
.aside-card {
  margin-bottom: var(--soj-sp-16);
}

.recent-more {
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-2);
  padding: var(--soj-sp-2) 0;
  border: 0;
  background: none;
  font: inherit;
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-medium);
  color: var(--soj-blue);
  cursor: pointer;
}

.recent-more:is(:hover, :focus-visible) { color: var(--soj-blue-deep); }

.hint {
  margin: var(--soj-sp-10) 0 0;
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-3);
}

/* 比赛历史行 */
.crow {
  display: flex;
  gap: var(--soj-sp-10);
  align-items: center;
}

.ctitle {
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-heading);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cmeta {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  margin-top: var(--soj-sp-4);
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-3);
}

/* 迷你状态胶囊（比赛时段/结果） */
.mini-tag {
  display: inline-flex;
  align-items: center;
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  padding: var(--soj-sp-2) var(--soj-sp-8);
  border-radius: 999px;
  white-space: nowrap;
}

.mini-tag.running {
  color: var(--soj-success-deep);
  background: color-mix(in srgb, var(--soj-success) 12%, transparent);
}

/* stylelint-disable color-no-hex -- 琥珀金状态胶囊定值，v0.57 豁免（无就近 token，暂缓归并） */
.mini-tag.scheduled {
  color: #8a6d1a;
  background: rgba(233, 201, 99, 0.16);
}
/* stylelint-enable color-no-hex */

.mini-tag.ended {
  color: var(--soj-blue-lo);
  background: rgb(var(--soj-blue-hi-rgb) / 0.1);
}

.rank-cell {
  flex: none;
  text-align: right;
}

.rank-cell b {
  display: block;
  font-size: var(--soj-fs-16);
  color: var(--soj-blue);
}

.rank-cell span {
  font-size: var(--soj-fs-12);
  color: var(--soj-ink-3);
}

@media (max-width: 540px) {
  .profile-panel { padding: var(--soj-sp-16); }
}

/* 错题本：宽行 + 难度徽章 + 悬停浮出「去复仇」 */
.wb-list {
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-4);
  margin-top: var(--soj-sp-16);
}

.wb-row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  padding: var(--soj-sp-12) var(--soj-sp-14);
  border-radius: 10px;
  text-decoration: none;
  color: var(--el-text-color-primary);
  transition: background 0.15s ease;
}

.wb-row:hover {
  background: var(--soj-blue-soft);
}

.wb-title {
  font-weight: var(--soj-fw-emphasis);
  font-size: var(--soj-fs-14);
  overflow-wrap: anywhere;
}

.wb-row .pid {
  white-space: nowrap;
  color: var(--el-text-color-secondary);
  font-size: var(--soj-fs-12);
}

.wb-score {
  margin-left: auto;
  font-size: var(--soj-fs-12);
  color: var(--el-text-color-secondary);
  white-space: nowrap;
}

.wb-go {
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-blue);
  opacity: 0;
  transform: translateX(-4px);
  transition: all 0.15s ease;
  white-space: nowrap;
}

.wb-row:hover .wb-go,
.wb-row:focus-visible .wb-go {
  opacity: 1;
  transform: translateX(0);
}

@media (prefers-reduced-motion: reduce) {
  .wb-row,
  .wb-go {
    transition: none;
  }
}

/* 宽度不足以横排十档时分成两排，保留每个柱子的点击区域。 */
@container activity (max-width: 736px) {
  .dchart {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: var(--soj-sp-16) var(--soj-sp-4);
  }
  .dbar { min-width: 0; padding-inline: 0; }
  .dbar .tier-badge {
    box-sizing: border-box;
    max-width: 100%;
    white-space: normal;
    padding-inline: var(--soj-sp-4);
    overflow-wrap: anywhere;
  }
}

@container activity (max-width: 395px) {
  .seg { width: 100%; }
  .seg button { flex: 1; padding-inline: 0; }
  .dbar .bar { max-width: 72%; }
  .dbar .tier-badge::before { display: none; }
}

/* 窄屏题名单独占行，日期、难度与分数不再挤压链接。 */
@container activity (max-width: 480px) {
  .prow, .wb-row {
    flex-wrap: wrap;
    gap: var(--soj-sp-6) var(--soj-sp-8);
    padding-inline: var(--soj-sp-4);
  }
  .plink {
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .when { flex-basis: 100%; }
  .wb-title { order: -1; flex-basis: 100%; }
  .wb-go { display: none; }
}
</style>
