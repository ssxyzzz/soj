<script setup lang="ts">
import { computed } from 'vue'

import { statusStyle } from '@/utils/format'

// 完整状态显示圆灯、简称和可选分数。紧凑预览只显示简称，沿用相同的状态配色。
// 灯色/简称来自 utils/format 的 statusMap；悬停中文说明沿用各调用方的 status-tip tooltip。
// 排队/评测中（Pending/Judging）不渲染分数——重测入队即清零旧分（v0.7.1 验收反馈：
// 不再出现「Judging + 旧分」），首次提交此期间本就无分。
const props = defineProps<{ status: string; score?: number | null; compact?: boolean }>()
const meta = computed(() => statusStyle(props.status))
const showScore = computed(
  () => !props.compact && props.status !== 'Pending' && props.status !== 'Judging' && props.score != null,
)
</script>

<template>
  <span class="sub-status" :class="[meta.dot, { compact }]">
    <span v-if="!compact" class="dot" :class="meta.dot" />
    <span class="abbr">{{ meta.abbr }}</span>
    <span v-if="showScore" class="score">{{ score }}</span>
  </span>
</template>

<style scoped>
.sub-status.compact {
  box-sizing: border-box;
  min-width: 38px;
  justify-content: center;
  padding: var(--soj-sp-2) var(--soj-sp-6);
  font-size: var(--soj-fs-12);
}
</style>
