<script setup lang="ts">
import TierBadge from '@/components/TierBadge.vue'
import { useLevelsStore } from '@/stores/levels'

const value = defineModel<number>({ required: true })
defineProps<{ label: string; inherit?: boolean }>()
const levels = useLevelsStore()
</script>

<template>
  <el-select v-model="value" :aria-label="label" class="difficulty" :class="{ compact: inherit }">
    <template #label>
      <span v-if="!value" class="inherit">跟随课程</span>
      <span v-else class="tier"><span class="code">D{{ value }}</span><TierBadge :tier="value" /></span>
    </template>
    <el-option v-if="inherit" :value="0" label="跟随课程" />
    <el-option v-for="n in 10" :key="n" :value="n" :label="'D' + n + ' · ' + levels.difficultyNameOf(n)">
      <span class="tier">D{{ n }} <TierBadge :tier="n" /></span>
    </el-option>
  </el-select>
</template>

<style scoped>
.difficulty { min-width: 0; width: 100%; }
.tier { display: inline-flex; gap: var(--soj-sp-8); align-items: center; font-variant-numeric: tabular-nums; }
.difficulty :deep(.el-select__placeholder) { display: flex; align-items: center; }
.compact :deep(.el-select__wrapper) { min-height: 34px; padding: var(--soj-sp-4) var(--soj-sp-10); }
.inherit { font-size: var(--soj-fs-13); color: var(--soj-ink-2); }
@container editor (max-width: 330px) {
  .difficulty:not(.compact) .code { display: none; }
  .difficulty:not(.compact) :deep(.el-select__wrapper) { padding-inline: var(--soj-sp-8); }
}
</style>
