<script setup lang="ts">
// 题库和题单展示真实题号，作业和场次另加独立数字题序。
// 隐藏字段以服务端权限为准，区分整场隐藏和单题缺失。
import { RouterLink } from 'vue-router'
import FavoriteStar from './FavoriteStar.vue'

import FitTags from '@/components/problem/FitTags.vue'
import SubStatus from '@/components/SubStatus.vue'
import TierBadge from '@/components/TierBadge.vue'
import { useUserStore } from '@/stores/user'

// 统一行类型：四场景条目（ProblemListItem / ListProblemEntry / ContestProblem /
// AssignmentProblem）的结构超集，字段全可缺省——各接口只下发自己有的
export interface ProblemTableRow {
  id: number
  title: string
  contest_id?: number
  exam_id?: number
  status?: string
  my_score?: number
  submitted?: boolean
  result_hidden?: boolean
  difficulty?: number | null
  tags?: number[]
  meta_tags?: number[]
  favorite?: boolean
  hidden?: boolean
  duplicate?: boolean
  locked?: boolean
  lock_kind?: string
  type?: string
  kind?: string
  has_cases?: boolean
  submit_count?: number
  accepted_count?: number
}

const props = withDefaults(
  defineProps<{
    rows: ProblemTableRow[]
    sequence?: boolean
    hideMeta?: boolean
    dense?: boolean
    /** 状态列整列开关（比赛/作业游客隐藏）；游客见状态列时显示「—」 */
    showStatus?: boolean
    /** 成绩隐藏期收起通过率列。 */
    showRate?: boolean
    /** 打包导出勾选列（仅题库） */
    selection?: boolean
    /** 收藏星开关，渲染仍要求登录 */
    favorite?: boolean
    /** 知识点/标签双树切换列头（仅题库） */
    tagSwitch?: boolean
    /** 标签树维度：题库双树切换由页面传当前值并挂 toggle-tag-tree */
    tagTree?: 'knowledge' | 'meta'
    /** 行 hover 手型 + 整行点击（emit row-click） */
    clickable?: boolean
    /** 表格 loading 遮罩 */
    loading?: boolean
    /** 锁题行冻结纯文本不可点（题单语义；题库锁题行照常引导进赛事） */
    lockedFrozen?: boolean
    /** 题目链接与整行点击共用跳转目标 */
    titleTo: (row: ProblemTableRow) => string
  }>(),
  {
    sequence: false,
    hideMeta: false,
    dense: false,
    showStatus: true,
    showRate: true,
    selection: false,
    favorite: false,
    tagSwitch: false,
    tagTree: 'knowledge',
    clickable: false,
    loading: false,
    lockedFrozen: false,
  },
)

const emit = defineEmits<{
  (e: 'row-click', row: ProblemTableRow): void
  (e: 'selection-change', rows: ProblemTableRow[]): void
  (e: 'toggle-favorite', row: ProblemTableRow): void
  (e: 'toggle-tag-tree'): void
}>()

const userStore = useUserStore()

// 客观题小类徽章：带「题」字，与详情页题型标签口径一致
function kindBadge(kind?: string) {
  const map: Record<string, string> = { single: '单选题', multiple: '多选题', judge: '判断题', blank: '填空题' }
  return map[kind ?? ''] ?? '客观题'
}

// 题型徽章文案：客观题按小类细分；函数/交互题给固定名；传统题不显示
function typeBadge(row: Pick<ProblemTableRow, 'type' | 'kind'>): string {
  if (row.type === 'objective') return kindBadge(row.kind)
  if (row.type === 'function') return '函数题'
  if (row.type === 'interactive') return '交互题'
  return ''
}

function acceptRate(row: { submit_count?: number; accepted_count?: number }): string {
  if (!row.submit_count) return '—'
  const pct = ((row.accepted_count ?? 0) / row.submit_count) * 100
  return `${Number.isInteger(pct) ? pct : pct.toFixed(1)}%`
}

function onRowClick(row: ProblemTableRow) {
  // 题单锁题行冻结（lockedFrozen）：整行不可点（与标题冻结同语义）
  if (props.clickable && !(props.lockedFrozen && row.locked)) emit('row-click', row)
}

// 锁定行光标复原（lockedFrozen 场景整表 pointer，冻结行退回 default）
function rowClassName({ row }: { row: ProblemTableRow }) {
  return props.lockedFrozen && row.locked ? 'locked-row' : ''
}
</script>

<template>
  <el-table
    class="problem-table"
    :class="{ sequenced: sequence, dense: sequence || dense || lockedFrozen, 'no-meta': hideMeta, 'no-rate': !showRate }"
    stripe
    v-loading="loading"
    :data="rows"
    row-key="id"
    :style="clickable ? 'cursor: pointer' : undefined"
    :row-class-name="rowClassName"
    @row-click="(row: ProblemTableRow) => onRowClick(row)"
    @selection-change="(rows: ProblemTableRow[]) => emit('selection-change', rows)"
  >
    <el-table-column v-if="selection" type="selection" width="48" reserve-selection :selectable="() => true" />
    <el-table-column v-if="sequence" class-name="pt-seq" label="题序" width="64" align="center">
      <template #default="{ $index }"><span class="seq">{{ $index + 1 }}</span></template>
    </el-table-column>
    <el-table-column v-if="showStatus" class-name="pt-status" label="状态" :width="sequence ? 124 : 140">
      <template #default="{ row }">
        <template v-if="row.result_hidden">
          <span class="sub-status" :class="row.submitted ? 'blue' : 'gray'">
            <span class="dot" :class="row.submitted ? 'blue' : 'gray'"></span>{{ row.submitted ? '已提交' : '未提交' }}
          </span>
        </template>
        <SubStatus v-else-if="userStore.token && row.status" :status="row.status" :score="row.my_score" />
        <span v-else-if="userStore.token" class="dim">未做</span>
        <span v-else class="dim">—</span>
      </template>
    </el-table-column>
    <el-table-column class-name="pt-number" label="题号" width="96">
      <template #default="{ row }">
        <FavoriteStar
          v-if="favorite && userStore.token && !row.locked && !row.result_hidden"
          :active="row.favorite"
          @toggle="emit('toggle-favorite', row as ProblemTableRow)"
        />
        <span class="mono dim">P{{ row.id }}</span>
      </template>
    </el-table-column>
    <el-table-column class-name="pt-title" label="题目" min-width="190">
      <template #default="{ row }">
        <!-- 题单锁题冻结：纯文本 + 赛事 tag，不可点；题库锁题行照常链接（跳转目标页面定） -->
        <template v-if="lockedFrozen && row.locked">
          <span class="locked-title"><b>{{ row.title }}</b></span>
        </template>
        <RouterLink v-else :to="titleTo(row as ProblemTableRow)" class="tlink" @click.stop>{{ row.title }}</RouterLink>
        <el-tag v-if="typeBadge(row)" size="small" class="ml8 ptype-tag">
          {{ typeBadge(row) }}
        </el-tag>
        <el-tag v-if="row.hidden" size="small" type="danger" class="ml8">隐藏题</el-tag>
        <el-tag v-if="row.duplicate" size="small" type="info" class="ml8">重复题</el-tag>
        <!-- 客观题没有测试数据是正常形态，不提示「无数据」 -->
        <el-tag v-if="row.has_cases === false && row.type !== 'objective'" size="small" type="warning" class="ml8">无数据</el-tag>
        <el-tag v-if="row.locked" size="small" type="success" class="ml8">
          {{ row.lock_kind === 'exam' ? '考试中' : '比赛中' }}
        </el-tag>
      </template>
    </el-table-column>
    <el-table-column v-if="!hideMeta" class-name="pt-difficulty" label="难度" width="104">
      <template #default="{ row }">
        <!-- 难度空值横杠（赛时 hideMeta 服务端不下发 / 作业缺省），不按 D3 兜底 -->
        <TierBadge v-if="row.difficulty != null" :tier="row.difficulty" kind="difficulty" />
        <span v-else class="dim">—</span>
      </template>
    </el-table-column>
    <el-table-column v-if="!hideMeta" class-name="pt-tags" min-width="156">
      <template #header>
        <!-- 知识点/标签切换列头（题库双树）：默认静态「知识点」，题库传 tagSwitch 得到切换按钮 -->
        <button v-if="tagSwitch" class="tag-col-toggle" title="点击切换知识点 / 标签" @click="emit('toggle-tag-tree')">
          <span :class="{ cur: tagTree === 'knowledge' }">知识点</span><span class="slash">/</span><span :class="{ cur: tagTree === 'meta' }">标签</span>
        </button>
        <span v-else>知识点</span>
      </template>
      <template #default="{ row }">
        <!-- 赛时遮罩（result_hidden）与字段缺席（hideMeta 不下发）统一落横杠 -->
        <FitTags v-if="!row.result_hidden && tagTree === 'knowledge' && row.tags?.length" :ids="row.tags" tree="knowledge" />
        <FitTags v-else-if="!row.result_hidden && tagTree === 'meta' && row.meta_tags?.length" :ids="row.meta_tags" tree="meta" />
        <span v-else class="dim">—</span>
      </template>
    </el-table-column>
    <el-table-column v-if="showRate" class-name="pt-rate" label="通过率" width="88">
      <template #default="{ row }">
        <!-- 原生 title（v0.62 挂载冻结口径）：50 行 × el-tooltip 实例是列表刷新卡的同构成分 -->
        <span
          v-if="!row.result_hidden && row.submit_count"
          class="mono"
          :title="`AC ${row.accepted_count ?? 0} / 提交 ${row.submit_count}`"
        >{{ acceptRate(row) }}</span>
        <span v-else class="dim">—</span>
      </template>
    </el-table-column>
  </el-table>
</template>

<style scoped>
/* 题单锁题冻结行标题（原 ListDetailView .ptitle.locked 语义：墨灰 + 不可点光标） */
.locked-title {
  color: var(--soj-ink-3);
  cursor: not-allowed;
}

/* 冻结行整行光标复原（整表 pointer 时的例外行；:deep 穿透 EP 行元素） */
:deep(.el-table__row.locked-row) {
  cursor: default;
}

/* 知识点/标签切换列头（自题库页收编原版三态）：蓝色可点击，当前维度不透明 + 下划线，
   另一维度淡化 */
.tag-col-toggle {
  display: inline-flex;
  align-items: center;
  padding: 0;
  border: 0;
  background: none;
  font: inherit;
  font-weight: var(--soj-fw-bold);
  color: var(--soj-blue);
  cursor: pointer;
  user-select: none;
}

.tag-col-toggle .slash {
  padding: 0 var(--soj-sp-2);
  opacity: 0.45;
}

.tag-col-toggle span:not(.slash) {
  color: var(--soj-ink-2);
  transition: color 0.15s;
}

.tag-col-toggle span.cur {
  color: var(--soj-blue-deep);
  text-decoration: underline;
  text-underline-offset: 3px;
  text-decoration-thickness: 1.5px;
}

.tag-col-toggle:hover span:not(.slash) {
  opacity: 0.85;
}

.tag-col-toggle:hover span.cur {
  opacity: 1;
}

/* 数字题序与题库编号分列，不改变行键和跨页选择。 */
.seq {
  display: inline-grid;
  place-items: center;
  min-width: 26px;
  height: 24px;
  border-radius: var(--el-border-radius-small);
  background: var(--soj-blue-soft);
  color: var(--soj-blue-deep);
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-bold);
  font-variant-numeric: tabular-nums;
}

/* 只收紧学习列表正文，选题器、其他业务表格及窄屏点击空间不受影响。 */
@container problems (min-width: 824px) {
  .problem-table.dense :deep(tbody td.el-table__cell) { padding-block: var(--soj-sp-10); }
}

.problem-table {
  container: problems / inline-size;
}

@container problems (max-width: 823px) {
  .problem-table :deep(.el-table__body-wrapper .el-scrollbar__view) { width: 100%; }

  .problem-table :deep(:is(.el-table__header, .el-table__body)) {
    display: block;
    width: 100% !important; /* EP 在 table 上内联写入桌面列宽总和 */
  }

  .problem-table :deep(:is(thead, tbody)) { display: block; }
  .problem-table :deep(colgroup) { display: none; }

  .problem-table :deep(tr) {
    display: grid;
    grid-template-columns: auto auto minmax(0, 1fr) auto;
    grid-template-areas:
      "check number title status"
      "difficulty difficulty tags rate";
    align-items: center;
    gap: var(--soj-sp-8) 0;
    padding: var(--soj-sp-12) var(--soj-sp-8);
    border-bottom: 1px solid var(--el-table-border-color);
  }

  .problem-table :deep(thead tr) {
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas: "check title tags";
    background: var(--el-table-header-bg-color);
  }

  .problem-table :deep(thead tr > th:is(.pt-seq, .pt-status, .pt-number, .pt-difficulty, .pt-rate)) { display: none; }
  .problem-table :deep(.el-table__row--striped) { background: var(--el-fill-color-lighter); }
  .problem-table :deep(.el-table__row:hover) { background: var(--el-table-row-hover-bg-color); }

  /* 斑马纹需要覆盖整行，不能只涂到分散的网格单元格。 */
  .problem-table :deep(tbody tr.el-table__row td.el-table__cell) { background: transparent !important; }
  .problem-table :deep(.el-table-column--selection) { grid-area: check; }
  .problem-table.sequenced :deep(.pt-seq) { grid-area: check; }
  .problem-table.sequenced.no-meta.no-rate :deep(tbody tr) {
    grid-template-areas: "check number title status";
  }
  .problem-table :deep(.pt-status) { grid-area: status; text-align: right; }
  .problem-table :deep(.pt-number) { grid-area: number; }
  .problem-table :deep(.pt-title) { grid-area: title; }
  .problem-table :deep(.pt-difficulty) { grid-area: difficulty; }
  .problem-table :deep(.pt-tags) { grid-area: tags; }
  .problem-table :deep(.pt-rate) { grid-area: rate; text-align: right; }

  .problem-table :deep(tr > .el-table__cell) {
    display: block;
    padding: 0;
    min-width: 0;
    border: 0;
    background: transparent;
  }

  .problem-table :deep(.el-table__cell > .cell) {
    padding-inline: var(--soj-sp-4);
    overflow-wrap: anywhere;
  }

  .problem-table :deep(.pt-rate > .cell::before) {
    content: '通过率 ';
    color: var(--soj-ink-3);
    font-size: var(--soj-fs-12);
  }
}

@container problems (max-width: 490px) {
  .problem-table:not(.sequenced) :deep(tbody tr) {
    grid-template-areas:
      "check number . status"
      "title title title title"
      "difficulty difficulty tags rate";
  }

  .problem-table :deep(.pt-rate > .cell::before) { content: none; }
  .problem-table:not(.sequenced) :deep(tbody tr:not(:has(.el-table-column--selection)) .pt-number) { grid-column: 1 / 3; }
}
/* 小屏题序与题号同行，窄到题名只剩一两个字时才单独换行。 */
@container problems (max-width: 400px) {
  .problem-table.sequenced :deep(tbody tr) {
    grid-template-columns: auto auto minmax(0, 1fr) auto;
    padding-inline: 0;
  }
  .problem-table.sequenced :deep(tbody .cell) { padding-inline: var(--soj-sp-2); }
  .problem-table.sequenced :deep(.pt-status .sub-status) { padding-inline: var(--soj-sp-6); }
  .seq { min-width: 20px; }
}
@container problems (max-width: 340px) {
  .problem-table.sequenced :deep(.pt-number .cell),
  .problem-table.sequenced :deep(.pt-status .sub-status) { font-size: var(--soj-fs-12); }
  .problem-table.sequenced :deep(.pt-title .cell) { font-size: var(--soj-fs-13); line-height: 1.5; }
}
</style>
