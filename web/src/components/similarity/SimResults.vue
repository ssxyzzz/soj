<script setup lang="ts">
// 相似组和线索独立渲染。阈值变化只替换结果，保留页签和本次会话已取消的成绩。
import { computed, ref, watch } from 'vue'

import SubStatus from '@/components/SubStatus.vue'
import { useListener } from '@/composables/useWindowListener'
import type { SimHint, SimPair, SimRep, SimResult, SimScopeQuery } from '@/types'
import { problemPath } from '@/utils/study'
import { fmtDate } from '@/utils/format'

import SimNotice from './SimNotice.vue'
import SimPairDialog from './SimPairDialog.vue'
import SimSignalDialog from './SimSignalDialog.vue'

const props = defineProps<{ scope: SimScopeQuery; result: SimResult; loading: boolean }>()
function problemHref(pid: number) {
  const { kind, round, id } = props.scope
  const origin = kind === 'assignment' ? kind : round
  return problemPath(pid, origin && { kind: origin, id })
}

const emit = defineEmits<{ filter: [min: number] }>()
const tab = ref<'groups' | 'signals'>('groups')
// 窄屏纵向列出同一对提交，避免最后一列的复核入口落在横向滚动区外。
const compact = ref(window.innerWidth <= 640)
useListener(window, 'resize', () => {
  compact.value = window.innerWidth <= 640
})
const thresholds = [0.3, 0.5, 0.7, 0.9]
const stats = computed(() => props.result.stats)
const reps = computed(() => props.result.reps)
const signals = computed(() => props.result.signals)
const canCompare = computed(() => stats.value.comparable > 0)
const lower = computed(() => thresholds.filter((v) => v < props.result.threshold && v <= stats.value.max_sim).pop())

const coverage = computed(() => {
  const { submissions, reps, short, unavailable, comparable } = stats.value
  const notes = [`${submissions} 次提交中选取了 ${reps + short + unavailable} 份代表代码`]
  if (short) notes.push(`${short} 份因代码过短未参与比对`)
  if (unavailable) notes.push(`${unavailable} 份无法读取或解析`)
  if (reps > comparable && stats.value.students > 1) notes.push(`${reps - comparable} 份缺少同题且语言兼容的比对对象`)
  return notes.join('，') + '。'
})
const noComparison = computed(() => {
  if (!stats.value.submissions) return '暂无符合条件的提交'
  if (stats.value.students === 1) return '只有 1 名学生提交，暂时无法进行学生间比对'
  if (!stats.value.reps) return '没有满足比对条件的代码'
  return '暂时没有可以互相比对的代码'
})

const cancelled = ref(new Set<number>()) // 本次会话里在对照弹窗取消过成绩的提交号
const openGroups = ref(new Set<number>()) // 展开的相似组（默认全折叠）
watch(() => props.result, () => openGroups.value.clear())

// 组内下标随每次过滤重排。按成员只分配一次，避免逐组遍历全部相似对。
const groupRows = computed(() => {
  const { groups, pairs, reps } = props.result
  const byMember = new Map<number, SimPair[]>()
  const rows = groups.map((g, gid) => {
    const list: SimPair[] = []
    for (const i of g.members) byMember.set(i, list)
    return {
      gid,
      pid: g.pid,
      maxSim: g.max_sim,
      members: g.members.map((i) => reps[i]).filter(Boolean),
      pairs: list,
    }
  })
  for (const p of pairs) {
    const list = byMember.get(p.a)
    if (list && list === byMember.get(p.b)) list.push(p)
  }
  return rows
})

function groupOf(repIndex: number): SimRep[] {
  const group = props.result.groups.find((g) => g.members.includes(repIndex))
  return group ? group.members.map((i) => reps.value[i]).filter(Boolean) : []
}

function toggleGroup(gid: number) {
  if (!openGroups.value.delete(gid)) openGroups.value.add(gid)
}

const pctOf = (v: number) => Math.round(v * 100)
// 一对里提交较早 / 较晚的两侧
function earlyOf(p: SimPair): SimRep {
  const a = reps.value[p.a]
  const b = reps.value[p.b]
  return a.at <= b.at ? a : b
}
function lateOf(p: SimPair): SimRep {
  const a = reps.value[p.a]
  const b = reps.value[p.b]
  return a.at <= b.at ? b : a
}
function leadOf(p: SimPair): string {
  const mins = Math.floor((new Date(lateOf(p).at).getTime() - new Date(earlyOf(p).at).getTime()) / 60000)
  return mins >= 1 ? `早 ${mins} 分钟` : '同一分钟内'
}

// ---- 弹窗（目标为空 = 关着；关闭即清空目标） ----
const pairTarget = ref<{ a: number; b: number } | null>(null)
const showPair = computed({
  get: () => pairTarget.value !== null,
  set: (v) => {
    if (!v) pairTarget.value = null
  },
})
type SignalRow = SimResult['signals'][number]
const signalTarget = ref<{ rep: SimRep; hints: SimHint[]; group: SimRep[] } | null>(null)
const showSignal = computed({
  get: () => signalTarget.value !== null,
  set: (v) => {
    if (!v) signalTarget.value = null
  },
})

function openPair(a: number, b: number) {
  pairTarget.value = { a, b }
}
function comparePair(pair: SimPair) {
  openPair(earlyOf(pair).sid, lateOf(pair).sid)
}
function openSignal(row: SignalRow) {
  const rep = reps.value[row.rep]
  if (!rep) return
  signalTarget.value = { rep, hints: row.hints, group: groupOf(row.rep) }
}
function onSignalCompare(a: number, b: number) {
  signalTarget.value = null // 依据弹窗让位，对照弹窗接着开
  openPair(a, b)
}
function onCancelled(sid: number) {
  const s = new Set(cancelled.value)
  s.add(sid)
  cancelled.value = s
}
</script>

<template>
  <div v-loading="loading" class="sim-results" :aria-busy="loading">
    <div class="result-tools">
      <div class="views" role="group" aria-label="查看结果">
        <button type="button" :aria-pressed="tab === 'groups'" @click="tab = 'groups'">
          相似组 ({{ groupRows.length }})
        </button>
        <button type="button" :aria-pressed="tab === 'signals'" @click="tab = 'signals'">
          AI 代写线索 ({{ signals.length }})
        </button>
      </div>
      <div v-if="canCompare && tab === 'groups'" class="threshold">
        <span>最低相似度</span>
        <el-select
          :model-value="result.threshold"
          aria-label="最低相似度"
          size="small"
          :disabled="loading"
          style="width: 90px"
          @change="emit('filter', $event)"
        >
          <el-option v-for="v in thresholds" :key="v" :value="v" :label="pctOf(v) + '%'" />
        </el-select>
      </div>
    </div>

    <template v-if="tab === 'groups'">
      <SimNotice v-if="!canCompare" :title="noComparison">
        {{ stats.submissions ? coverage : '有新的提交后，请重新扫描。' }}
      </SimNotice>
      <SimNotice v-else-if="!groupRows.length" :title="`未发现相似度达到 ${pctOf(result.threshold)}% 的代码`">
        已比对 {{ stats.comparable }} 份代码。{{ stats.short || stats.unavailable || stats.reps > stats.comparable ? coverage : '' }}
        <template v-if="lower" #action>
          <el-button link type="primary" size="small" @click="emit('filter', lower)">
            查看 {{ pctOf(lower) }}% 及以上的结果
          </el-button>
        </template>
      </SimNotice>
      <div v-else>
        <div class="dim small coverage">{{ coverage }}共 {{ result.pairs.length }} 对达到当前阈值。</div>
        <div v-for="g in groupRows" :key="g.gid" class="grp">
          <div class="grp-head">
            <router-link :to="problemHref(g.pid)" target="_blank" class="mono pid">P{{ g.pid }}</router-link>
            <button type="button" class="grp-toggle" :aria-expanded="openGroups.has(g.gid)" @click="toggleGroup(g.gid)">
              <span class="grp-members">{{ g.members.map((m) => m.uname).join('、') }}</span>
              <span class="grp-sim">{{ g.members.length }} 人 · 最高 {{ pctOf(g.maxSim) }}%</span>
              <span class="grp-state">{{ openGroups.has(g.gid) ? '收起' : `展开 ${g.pairs.length} 对` }}</span>
            </button>
          </div>
          <template v-if="openGroups.has(g.gid) && compact">
            <article v-for="pair in g.pairs" :key="pair.a + '-' + pair.b" class="compact-row">
              <div v-for="rep in [earlyOf(pair), lateOf(pair)]" :key="rep.sid">
                <div class="who">
                  <b>{{ rep.uname }}</b>
                  <span class="mono dim">#{{ rep.sid }}</span>
                  <el-tag v-if="cancelled.has(rep.sid)" type="info" size="small">成绩已取消</el-tag>
                </div>
                <span class="dim small">{{ fmtDate(rep.at) }}</span>
              </div>
              <div class="head">
                <span>相似度 {{ pctOf(pair.sim) }}% · 最长 {{ pair.longest_lines }} 行</span>
                <el-button link type="primary" @click="comparePair(pair)">对照</el-button>
              </div>
            </article>
          </template>
          <el-table v-else-if="openGroups.has(g.gid)" :data="g.pairs" size="small">
            <el-table-column label="提交较早">
              <template #default="{ row }">
                <div class="who">
                  <b>{{ earlyOf(row as SimPair).uname }}</b>
                  <span class="mono dim">#{{ earlyOf(row as SimPair).sid }}</span>
                  <el-tag v-if="cancelled.has(earlyOf(row as SimPair).sid)" size="small" type="info">成绩已取消</el-tag>
                </div>
                <div class="dim small">{{ fmtDate(earlyOf(row as SimPair).at) }} · {{ leadOf(row as SimPair) }}</div>
              </template>
            </el-table-column>
            <el-table-column label="提交较晚">
              <template #default="{ row }">
                <div class="who">
                  <b>{{ lateOf(row as SimPair).uname }}</b>
                  <span class="mono dim">#{{ lateOf(row as SimPair).sid }}</span>
                  <el-tag v-if="cancelled.has(lateOf(row as SimPair).sid)" size="small" type="info">成绩已取消</el-tag>
                </div>
                <div class="dim small">{{ fmtDate(lateOf(row as SimPair).at) }}</div>
              </template>
            </el-table-column>
            <el-table-column label="相似度" width="130">
              <template #default="{ row }">
                <b class="sim" :class="{ hi: row.sim >= 0.9 }">{{ pctOf(row.sim) }}%</b>
                <el-tag v-if="row.verbatim >= 0.9" size="small" type="danger">逐字相同</el-tag>
                <el-tag v-else-if="row.sim >= 0.5 && row.verbatim < 0.5" size="small" type="warning">改了变量名</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="最长相同片段" width="110">
              <template #default="{ row }">{{ row.longest_lines }} 行</template>
            </el-table-column>
            <el-table-column label="操作" width="80">
              <template #default="{ row }">
                <el-button link type="primary" size="small" @click="comparePair(row as SimPair)">对照</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </div>
    </template>

    <template v-else>
      <SimNotice v-if="!signals.length" title="未发现 AI 代写线索">
        {{ stats.submissions ? '线索仅供人工复核，无法据此判断代码是否由 AI 生成。' : '暂无符合条件的提交。' }}
      </SimNotice>
      <template v-else>
        <p class="dim small coverage">线索仅供人工复核。请查看依据，结合代码和以往提交判断。</p>
        <template v-if="compact">
          <article v-for="row in signals" :key="row.rep" class="compact-row">
            <div class="who">
              <b>{{ reps[row.rep].uname }}</b>
              <span class="mono dim">#{{ reps[row.rep].sid }}</span>
              <router-link :to="problemHref(reps[row.rep].pid)" target="_blank" class="mono pid">
                P{{ reps[row.rep].pid }}
              </router-link>
              <SubStatus :status="reps[row.rep].status" />
              <el-tag v-if="cancelled.has(reps[row.rep].sid)" size="small" type="info">成绩已取消</el-tag>
            </div>
            <span class="dim small">{{ fmtDate(reps[row.rep].at) }} · {{ reps[row.rep].lines }} 行</span>
            <div class="head">
              <span>{{ row.hints.map((h) => h.title).join('、') }}</span>
              <el-button link type="primary" @click="openSignal(row)">依据</el-button>
            </div>
          </article>
        </template>
        <el-table v-else :data="signals" size="small">
          <el-table-column label="学生" width="140">
            <template #default="{ row }">
              <b>{{ reps[row.rep]?.uname }}</b>
            </template>
          </el-table-column>
          <el-table-column label="提交">
            <template #default="{ row }">
              <div class="who">
                <span class="mono">#{{ reps[row.rep]?.sid }}</span>
                <router-link :to="problemHref(reps[row.rep]?.pid)" target="_blank" class="mono pid">
                  P{{ reps[row.rep]?.pid }}
                </router-link>
                <SubStatus :status="reps[row.rep]?.status" />
                <el-tag v-if="cancelled.has(reps[row.rep]?.sid ?? 0)" size="small" type="info">成绩已取消</el-tag>
              </div>
              <div class="dim small">{{ fmtDate(reps[row.rep]?.at ?? '') }} · {{ reps[row.rep]?.lines }} 行</div>
            </template>
          </el-table-column>
          <el-table-column label="线索">
            <template #default="{ row }">
              <div class="tags">
                <button
                  v-for="h in row.hints"
                  :key="h.code"
                  type="button"
                  class="hint-tag"
                  :class="h.code === 'group' ? 'info' : h.code === 'markers' || h.code === 'style' ? 'warn' : 'danger'"
                  :title="h.detail"
                  @click="openSignal(row as SignalRow)"
                >
                  {{ h.title }}
                </button>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="90">
            <template #default="{ row }">
              <el-button link type="primary" size="small" @click="openSignal(row as SignalRow)">依据</el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>
      <p v-if="stats.dropped?.length" class="dim small trunc">已排除课堂模板中的常见写法：{{ stats.dropped.join('、') }}。</p>
    </template>

    <div v-if="stats.truncated" class="dim small trunc">本次扫描达到处理上限，仅显示部分结果。</div>
  </div>

  <SimPairDialog
    v-if="pairTarget"
    v-model="showPair"
    :scope="scope"
    :a="pairTarget.a"
    :b="pairTarget.b"
    @cancelled="onCancelled"
  />
  <SimSignalDialog
    v-if="signalTarget"
    v-model="showSignal"
    :scope="scope"
    :rep="signalTarget.rep"
    :hints="signalTarget.hints"
    :group="signalTarget.group"
    @compare="onSignalCompare"
    @tab="tab = 'groups'"
  />
</template>

<style scoped>
.sim-results {
  border-top: 1px solid var(--soj-line);
  padding-top: var(--soj-sp-16);
}

.result-tools,
.views,
.threshold {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
}

.result-tools {
  justify-content: space-between;
  flex-wrap: wrap;
  margin-bottom: var(--soj-sp-14);
}

.views {
  gap: var(--soj-sp-20);
  flex-wrap: wrap;
}

.views button {
  font: inherit;
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-ink-2);
  padding: var(--soj-sp-6) 0 var(--soj-sp-8);
  background: none;
  border: 0;
  border-bottom: 2px solid transparent;
  cursor: pointer;
}

.views button:hover,
.views button[aria-pressed='true'] {
  color: var(--soj-blue-deep);
}

.views button[aria-pressed='true'] {
  border-color: var(--soj-blue);
}

.threshold {
  color: var(--soj-ink-2);
  font-size: var(--soj-fs-13);
}

.coverage {
  margin: 0 0 var(--soj-sp-12);
}

.compact-row {
  display: grid;
  gap: var(--soj-sp-8);
  padding-top: var(--soj-sp-12);
  margin-top: var(--soj-sp-12);
  border-top: 1px solid var(--soj-line);
  font-size: var(--soj-fs-13);
  overflow-wrap: anywhere;
}

.compact-row .head > span {
  min-width: 0;
  text-wrap: balance;
}

.compact-row .head button {
  flex: none;
}

/* 相似组：组头即折叠钮（范式同重复题扫描面板） */
.grp {
  border: 1px solid var(--soj-line);
  border-radius: var(--soj-radius-card);
  padding: var(--soj-sp-12) var(--soj-sp-14);
}

.grp + .grp {
  margin-top: var(--soj-sp-12);
}

/* 组头：折叠钮占满一行 + 左侧题号链接 */
.grp-head {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
}

.grp-toggle {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-10);
  flex: 1 1 auto;
  min-width: 0;
  border: 0;
  background: none;
  padding: 0;
  font: inherit;
  text-align: left;
  cursor: pointer;
  color: var(--soj-ink);
}

.grp-toggle:hover .grp-members {
  color: var(--soj-blue);
}

.grp-sim {
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-heading);
  font-variant-numeric: tabular-nums;
}

.pid {
  color: var(--soj-blue);
  flex: none;
}

.grp-members {
  color: var(--soj-ink-2);
  overflow-wrap: anywhere;
  min-width: 0;
}

.grp-state {
  margin-left: auto;
  flex: none;
  color: var(--soj-blue);
  font-size: var(--soj-fs-13);
}

/* 组内表格与组头的间距：本页私有布局，不属于全局观感（不上收 main.css） */
.grp :deep(.el-table) {
  margin-top: var(--soj-sp-10);
}

.who {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-6);
  color: var(--soj-heading);
}

.small {
  font-size: var(--soj-fs-small);
}

.sim {
  font-variant-numeric: tabular-nums;
  margin-right: var(--soj-sp-6);
}

.sim.hi {
  color: var(--soj-wa);
}

/* 线索标签 = 可点的胶囊（文字类琥珀 / 时间类红 / 同源组灰），点击看依据 */
.tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--soj-sp-6);
}

.hint-tag {
  border-radius: var(--soj-radius-pill);
  padding: var(--soj-sp-2) var(--soj-sp-10);
  font: inherit;
  font-size: var(--soj-fs-tag);
  font-weight: var(--soj-fw-bold);
  line-height: 1.4;
  cursor: pointer;
  border: 1px solid transparent;
}

.hint-tag.danger {
  color: var(--soj-wa);
  background: var(--soj-wa-bg);
}

.hint-tag.warn {
  color: var(--soj-tle);
  background: var(--soj-tle-bg);
}

.hint-tag.info {
  color: var(--soj-mut);
  background: var(--soj-mut-bg);
}

.hint-tag:hover {
  filter: brightness(0.96);
}

.trunc {
  margin-top: var(--soj-sp-12);
}
</style>
