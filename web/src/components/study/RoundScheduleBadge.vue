<script setup lang="ts">
import { ref } from 'vue'
import type { ContestListItem } from '@/types'
import { contestDisplay } from '@/utils/contestDisplay'
import { fmtDate } from '@/utils/format'

defineProps<{ round: Pick<ContestListItem, 'status' | 'start' | 'end'> }>()
const visible = ref(false)
</script>

<template>
  <el-tooltip
    v-model:visible="visible"
    placement="bottom-end"
    effect="light"
    :trigger="['hover', 'focus']"
    :trigger-keys="[]"
  >
    <template #content>
      <div class="schedule">
        <span>开始</span><time :datetime="round.start">{{ fmtDate(round.start) }}</time>
        <span>结束</span><time :datetime="round.end">{{ fmtDate(round.end) }}</time>
      </div>
    </template>
    <button
      type="button"
      class="contest-state"
      :class="round.status"
      :aria-label="contestDisplay[round.status].label + '，查看起止时间'"
      @click="visible = true"
      @keydown.esc="visible = false"
    >
      {{ contestDisplay[round.status].label }}
    </button>
  </el-tooltip>
</template>

<style scoped>
.contest-state {
  border: 0;
  font-family: inherit;
  line-height: 1.5;
  cursor: pointer;
}
.contest-state:hover, .contest-state:focus-visible {
  outline: 1px solid currentColor;
  outline-offset: 2px;
}
@container (max-width: 280px) {
  .contest-state { padding-inline: var(--soj-sp-6); }
}
.schedule {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: var(--soj-sp-4) var(--soj-sp-12);
  font-variant-numeric: tabular-nums;
  color: var(--soj-ink-2);
}
.schedule span { color: var(--soj-ink-3); }
</style>
