<script setup lang="ts">
// 难度分布堆叠柱状图（v0.18.3；2026-10-26 三轮定稿口径）：
// 柱高按各档题数**相对最大档等比例**拉伸——题目最多的档顶到满，其余按比例；
// 柱内底部档位色段 = 已完成（AC）数占该档比例，上部浅色 = 未完成；
// 上下全圆角胶囊（8px），无题的档不画。配色同源 main.css .diff-* 十档 --dc。
import { computed } from 'vue'

import { useLevelsStore } from '@/stores/levels'

const props = withDefaults(
  defineProps<{
    total: number[] // 每档题目数（D1–D10，长度 10）
    solved?: number[] // 每档已完成数（缺省全 0）
    height?: number // 柱区高度 px（默认 96）
    distribution?: boolean // 列表不下发分档完成数，柱色只表示难度。
  }>(),
  { solved: () => [], height: 96 },
)

const levels = useLevelsStore()

const bars = computed(() => {
  const out: { d: number; name: string; total: number; solved: number }[] = []
  for (let d = 1; d <= 10; d++) {
    const t = props.total[d - 1] ?? 0
    if (t <= 0) continue // 没有题的档不显示
    out.push({
      d,
      total: t,
      solved: Math.min(props.solved[d - 1] ?? 0, t),
      name: levels.cfg?.difficulty_names?.[d - 1] || `D${d}`,
    })
  }
  return out
})

// 柱高：题目最多的档顶满，其余按比例
const maxTotal = computed(() => Math.max(...props.total, 0))
function barPct(total: number): number {
  return maxTotal.value ? Math.max(8, Math.round((total / maxTotal.value) * 100)) : 8
}
// 柱内深色段占比表示该档通过进度。
function solvedPct(total: number, solved: number): number {
  return total ? Math.round((solved / total) * 100) : 0
}
</script>

<template>
  <div class="diff-chart" :class="{ distribution }" role="group" aria-label="难度分布">
    <div
      v-for="b in bars"
      :key="b.d"
      class="dc-col"
      :class="`diff-${b.d}`"
      :title="distribution ? `${b.name} · ${b.total} 题` : `${b.name} · 已完成 ${b.solved} / ${b.total}`"
    >
      <span class="dc-count mono">{{ b.total }}</span>
      <div class="dc-track" :style="{ height: `${height}px` }">
        <div class="dc-bar" :style="{ height: `${barPct(b.total)}%` }">
          <div v-if="!distribution" class="dc-rest" />
          <div
            class="dc-solved"
            :class="{ passed: b.solved > 0 }"
            :style="{ height: distribution ? '100%' : `${solvedPct(b.total, b.solved)}%` }"
          />
        </div>
      </div>
      <span class="dc-name">{{ b.name }}</span>
    </div>
  </div>
</template>

<style scoped>
.diff-chart {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: center;
  gap: var(--soj-sp-10) var(--soj-sp-4);
  width: 100%;
}

.dc-col {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--soj-sp-4);
  min-width: 0;
  flex: 1 1 24px;
  max-width: 64px;
}

.dc-count, .dc-name {
  font-size: var(--soj-fs-12);
  line-height: 1.4;
  text-align: center;
  color: var(--soj-ink-2);
}

.dc-name {
  max-width: 100%;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dc-track {
  width: min(66%, 24px);
  display: flex;
  align-items: flex-end;
}

.dc-bar {
  position: relative;
  width: 100%;
  border-radius: 5px 5px 3px 3px;
  overflow: hidden;
}

.dc-rest {
  position: absolute;
  inset: 0;
  background: color-mix(in srgb, var(--dc) 14%, var(--soj-card));
}

.dc-solved {
  position: absolute;
  bottom: 0;
  inset-inline: 0;
  background: var(--dc);
}

.dc-solved.passed { min-height: 2px; }
.distribution .dc-solved { opacity: .88; }
.dc-col:hover .dc-solved { opacity: 1; }
</style>