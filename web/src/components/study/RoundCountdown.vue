<script setup lang="ts">
import { countdown } from '@/utils/study'

defineProps<{ ms: number; running: boolean; compact?: boolean }>()
</script>

<template>
  <div
    role="timer"
    :class="[compact ? 'compact' : 'soj-countdown', { soon: running && ms <= 600000, urgent: running && ms <= 300000 }]"
  >
    {{ countdown(ms) }}
  </div>
</template>

<style scoped>
.soj-countdown { line-height: 1.3; overflow-wrap: anywhere; word-spacing: normal; }
.compact {
  font-family: var(--font-mono);
  font-weight: var(--soj-fw-emphasis);
  font-variant-numeric: tabular-nums;
  color: var(--soj-heading);
  white-space: nowrap;
}
.soon { color: var(--soj-warning-deep); }
.urgent { color: var(--soj-danger-deep); }
</style>
