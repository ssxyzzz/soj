<script setup lang="ts">
import { computed } from 'vue'

import FitTags from '@/components/problem/FitTags.vue'
import SubStatus from '@/components/SubStatus.vue'
import TierBadge from '@/components/TierBadge.vue'
import type { UserPageRecent } from '@/types'
import { fmtDate, fmtRel, statusStyle } from '@/utils/format'

const props = defineProps<{ items: UserPageRecent[]; preview?: boolean }>()
const rows = computed(() => props.items.slice(0, props.preview ? 5 : 20))
</script>

<template>
  <table v-if="preview" class="recent-list" aria-label="近期提交预览">
    <tbody>
      <tr v-for="s in rows" :key="s.id">
        <td><SubStatus :status="s.status" compact :title="statusStyle(s.status).label" /></td>
        <td class="preview-title">
          <RouterLink class="recent-row" :to="`/problems/${s.pid}`" :title="s.title">{{ s.title || `P${s.pid}` }}</RouterLink>
        </td>
        <td><time :datetime="s.created_at" :title="fmtDate(s.created_at)">{{ fmtRel(s.created_at) }}</time></td>
      </tr>
    </tbody>
  </table>

  <el-table v-else class="recent-table" :data="rows" row-key="id" stripe max-height="min(80dvh, calc(100dvh - 112px))">
    <el-table-column label="提交状态" class-name="recent-status" width="152">
      <template #default="{ row }">
        <SubStatus :status="row.status" :score="row.score" :title="statusStyle(row.status).label" />
      </template>
    </el-table-column>
    <el-table-column label="题号" class-name="recent-number" width="92">
      <template #default="{ row }"><span class="mono dim">P{{ row.pid }}</span></template>
    </el-table-column>
    <el-table-column label="题目" class-name="recent-title" min-width="190">
      <template #default="{ row }">
        <RouterLink class="tlink" :to="`/problems/${row.pid}`">{{ row.title || `P${row.pid}` }}</RouterLink>
      </template>
    </el-table-column>
    <el-table-column label="难度" class-name="recent-difficulty" width="104">
      <template #default="{ row }">
        <TierBadge v-if="row.difficulty != null" :tier="row.difficulty" kind="difficulty" />
        <span v-else class="dim">—</span>
      </template>
    </el-table-column>
    <el-table-column label="知识点" class-name="recent-tags" min-width="180">
      <template #default="{ row }">
        <FitTags v-if="row.tags?.length" :ids="row.tags" />
        <span v-else class="dim">—</span>
      </template>
    </el-table-column>
    <el-table-column label="提交时间" class-name="recent-time" width="192">
      <template #default="{ row }">
        <time class="mono" :datetime="row.created_at">{{ fmtDate(row.created_at) }}</time>
      </template>
    </el-table-column>
  </el-table>
</template>

<style scoped>
.recent-list {
  width: 100%;
  border-collapse: collapse;
  font-size: var(--soj-fs-13);
  line-height: 1.5;
}

.recent-list tr { position: relative; }
.recent-list tr + tr { border-top: 1px solid var(--soj-line); }
.recent-list td { padding: var(--soj-sp-10) 0; }
.recent-list tr:first-child td { padding-top: 0; }
.recent-list tr:last-child td { padding-bottom: 0; }
.recent-list td:first-child { text-align: center; }
.recent-list td:last-child { text-align: right; }
.recent-list .preview-title { width: 100%; max-width: 0; padding-inline: var(--soj-sp-8); }

.recent-row {
  display: block;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  text-decoration: none;
  color: var(--soj-ink);
}

/* 短预览仍让整行都能直达题面。 */
.recent-row::after { content: ''; position: absolute; inset: 0; }
.recent-row:is(:hover, :focus-visible) { color: var(--soj-blue); }
time { color: var(--soj-ink-3); white-space: nowrap; font-size: var(--soj-fs-13); }
.recent-list time { font-size: var(--soj-fs-12); }

.recent-table { container: recent / inline-size; }
.tlink { overflow-wrap: anywhere; }

/* 弹窗放不下六列时沿用题库表的分行方式。只重排这张表的列，其他表格保持原布局。 */
@container recent (max-width: 935px) {
  .recent-table :deep(.el-table__header-wrapper),
  .recent-table :deep(colgroup) { display: none; }

  .recent-table :deep(.el-table__body-wrapper .el-scrollbar__view) { width: 100%; }
  .recent-table :deep(.el-table__body) {
    display: block;
    width: 100% !important; /* 覆盖表格按桌面列宽写入的内联宽度 */
  }
  .recent-table :deep(tbody) { display: block; }
  .recent-table :deep(tr) {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    grid-template-areas:
      "number title status"
      "difficulty tags time";
    gap: var(--soj-sp-8) var(--soj-sp-10);
    align-items: center;
    padding: var(--soj-sp-12) var(--soj-sp-10);
    border-bottom: 1px solid var(--el-table-border-color);
  }

  .recent-table :deep(.el-table__row--striped) { background: var(--el-fill-color-lighter); }
  .recent-table :deep(.el-table__row:hover) { background: var(--el-table-row-hover-bg-color); }
  .recent-table :deep(tr td.el-table__cell) {
    display: block;
    padding: 0;
    min-width: 0;
    border: 0;
    background: transparent !important;
  }
  .recent-table :deep(.cell) { padding-inline: 0; }
  .recent-table :deep(.recent-number) { grid-area: number; }
  .recent-table :deep(.recent-status) { grid-area: status; text-align: right; }
  .recent-table :deep(.recent-title) { grid-area: title; }
  .recent-table :deep(.recent-difficulty) { grid-area: difficulty; }
  .recent-table :deep(.recent-tags) { grid-area: tags; }
  .recent-table :deep(.recent-time) { grid-area: time; text-align: right; }
}

@container recent (max-width: 520px) {
  .recent-table :deep(tr) {
    grid-template-columns: auto minmax(0, 1fr);
    grid-template-areas:
      "status time"
      "number title"
      "difficulty tags";
  }
  .recent-table :deep(.recent-status) { text-align: left; }
  .recent-table time { white-space: normal; word-break: keep-all; font-size: var(--soj-fs-12); }
}
</style>
