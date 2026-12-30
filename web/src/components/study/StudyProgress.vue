<script setup lang="ts">
import { computed } from 'vue'
import { CircleCheck } from 'lucide-vue-next'

const props = defineProps<{
  solved: number
  total: number
  compact?: boolean
}>()

const done = computed(() => props.total > 0 && props.solved >= props.total)
const percent = computed(() => props.total ? Math.min(100, props.solved / props.total * 100) : 0)
</script>

<template>
  <span class="progress" :class="{ done, compact, started: percent > 0 }" :title="`已通过 ${solved} / ${total} 题`">
    <span class="progress-label">
      <CircleCheck v-if="done && !compact" :size="15" aria-hidden="true" />
      <span v-if="!compact">{{ done ? '已完成' : '已通过' }}</span>
      <span class="fraction"><b>{{ solved }}</b>/{{ total }}</span>
    </span>
    <span class="soj-pbar" aria-hidden="true"><i :style="{ width: `${percent}%` }" /></span>
  </span>
</template>

<style scoped>
.progress,
.progress-label {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  min-width: 0;
}

.progress-label {
  flex: none;
  gap: var(--soj-sp-6);
  white-space: nowrap;
  color: var(--soj-ink-2);
  font-size: var(--soj-fs-13);
}

.fraction {
  font-variant-numeric: tabular-nums;
}

.fraction b { color: var(--soj-heading); font-weight: var(--soj-fw-bold); }
.soj-pbar { flex: 1; height: 6px; }
.started .soj-pbar i { min-width: 2px; }
.done .progress-label, .done b { color: var(--soj-teal-deep); }
.done:not(.compact) i { background: var(--soj-teal); }
.compact { flex-direction: row-reverse; }
.compact .progress-label { min-width: 74px; justify-content: flex-end; }
</style>
