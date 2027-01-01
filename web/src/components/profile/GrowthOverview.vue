<script setup lang="ts">
import { Crown, Flame, TrendingUp, Zap } from 'lucide-vue-next'

import RailCard from '@/components/RailCard.vue'
import type { UserPage } from '@/types'

defineProps<{ game?: UserPage['game'] }>()
const metrics = [
  { key: 'streak_days', label: '当前坚持', unit: '天', icon: Flame, color: 'var(--soj-d7)' },
  { key: 'combo_cur', label: '当前连击', unit: '次', icon: Zap, color: 'var(--soj-warning)' },
  { key: 'streak_best', label: '最长坚持', unit: '天', icon: Crown, color: 'var(--soj-lv5)' },
  { key: 'combo_best', label: '历史连击', unit: '次', icon: TrendingUp, color: 'var(--soj-blue)' },
] as const
</script>

<template>
  <RailCard class="aside-card">
    <template #title><span class="title"><TrendingUp :size="17" />成长概览</span></template>
    <dl class="growth">
      <div v-for="m in metrics" :key="m.key">
        <dt><component :is="m.icon" :size="16" :color="m.color" :stroke-width="1.8" />{{ m.label }}</dt>
        <dd><b>{{ game?.[m.key]?.toLocaleString() ?? '—' }}</b>{{ m.unit }}</dd>
      </div>
    </dl>
  </RailCard>
</template>

<style scoped>
.title, dt, dd { display: flex; align-items: center; gap: var(--soj-sp-6); }
.title { gap: var(--soj-sp-10); }
.title svg { color: var(--soj-blue); }
.growth {
  position: relative;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--soj-sp-16) var(--soj-sp-12);
  margin: 0;
  color: var(--soj-ink-3);
  font-size: var(--soj-fs-13);
}
.growth::before { content: ''; position: absolute; inset: 0 auto 0 50%; border-left: 1px solid var(--soj-line); }
.growth > div { padding-left: var(--soj-sp-4); }
.growth > div:nth-child(even) { padding-left: var(--soj-sp-12); }
dd { margin: var(--soj-sp-2) 0 0; font-size: var(--soj-fs-12); align-items: baseline; }
b {
  font-size: var(--soj-fs-22);
  line-height: 1.4;
  color: var(--soj-heading);
  font-variant-numeric: tabular-nums;
  overflow-wrap: anywhere;
}
@media (min-width: 510px) and (max-width: 992px) {
  .growth { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .growth::before { display: none; }
  .growth > div:nth-child(even) { padding-left: var(--soj-sp-4); }
}
</style>
