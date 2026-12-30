<script setup lang="ts">
import type { answerProgress } from '@/utils/study'
import RailCard from '@/components/RailCard.vue'

defineProps<{
  title: string
  progress: ReturnType<typeof answerProgress>
  rank?: number | null
  loading?: boolean
  details?: boolean
  refresh?: boolean
}>()

defineEmits<{ refresh: []; open: [] }>()
</script>

<template>
  <RailCard class="aside-card personal-progress" :title="title">
    <template v-if="refresh || details" #actions>
      <el-button v-if="refresh" link size="small" type="primary" :loading="loading" @click="$emit('refresh')">刷新</el-button>
      <el-button v-if="details" link size="small" type="primary" :disabled="loading" @click="$emit('open')">查看成绩明细</el-button>
    </template>
    <template v-if="progress.result">
      <div class="score"><b>{{ progress.result.score }}</b> / {{ progress.result.maximum }}</div>
      <div class="legend">我的得分</div>
    </template>
    <div class="counts">
      <div>已提交<div><b>{{ progress.submitted }}</b> / {{ progress.total }}</div></div>
      <div v-if="progress.result">已通过<div><b>{{ progress.result.solved }}</b> / {{ progress.total }}</div></div>
      <span v-else>部分成绩暂未公开</span>
    </div>
    <div v-if="progress.result" class="soj-pbar" :class="{ complete: progress.result.solved === progress.total }">
      <i :style="{ width: (progress.total ? progress.result.solved / progress.total * 100 : 0) + '%' }" />
    </div>
    <div v-if="rank" class="rank">我的排名 <strong>第 {{ rank }} 名</strong></div>
  </RailCard>
</template>

<style scoped>
.score, .counts, .legend, .rank {
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-13);
  font-variant-numeric: tabular-nums;
}
.score { font-size: var(--soj-fs-16); }
.score b { font-size: var(--soj-fs-32); color: var(--soj-blue-deep); line-height: 1.2; }
.legend { margin-top: var(--soj-sp-4); }
.counts { display: grid; grid-template-columns: 1fr 1fr; gap: var(--soj-sp-12); margin: var(--soj-sp-16) 0 var(--soj-sp-12); }
.counts > div div { margin-top: var(--soj-sp-4); }
.counts b { font-size: var(--soj-fs-20); color: var(--soj-heading); }
.complete i { background: var(--soj-teal); }
.rank { display: flex; justify-content: space-between; margin-top: var(--soj-sp-16); }
.rank strong { color: var(--soj-heading); }
</style>
