<script setup lang="ts">
import TierBadge from '@/components/TierBadge.vue'
import type { CourseSummary } from '@/api/courses'

defineProps<{ course: CourseSummary; chapter?: number }>()
</script>

<template>
  <span class="difficulty-range">
    <TierBadge :tier="chapter || course.difficulty_min" />
    <template v-if="!chapter && course.difficulty_max !== course.difficulty_min">
      <span class="to">至</span>
      <TierBadge :tier="course.difficulty_max" />
    </template>
  </span>
</template>

<style scoped>
.difficulty-range { display: inline-flex; align-items: center; gap: var(--soj-sp-6); max-width: 100%; flex-wrap: wrap; }
.to { font-size: var(--soj-fs-13); font-weight: var(--soj-fw-regular); color: var(--soj-ink-3); }
</style>
