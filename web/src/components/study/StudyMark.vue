<script setup lang="ts">
import { BookMarked, ClipboardList, FilePenLine, School, Swords, Trophy } from 'lucide-vue-next'

export type StudyKind = 'list' | 'class' | 'assignment' | 'exam' | 'contest' | 'pk'
defineProps<{ kind: StudyKind; seed?: number }>()
</script>

<template>
  <span class="study-mark" :class="[`mark-${kind}`, `tone-${(seed ?? 0) % 4}`]" aria-hidden="true">
    <BookMarked v-if="kind === 'list'" />
    <School v-else-if="kind === 'class'" />
    <ClipboardList v-else-if="kind === 'assignment'" />
    <Trophy v-else-if="kind === 'contest'" />
    <Swords v-else-if="kind === 'pk'" />
    <FilePenLine v-else />
  </span>
</template>

<style scoped>
.study-mark {
  --tone: var(--soj-blue);
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: var(--el-border-radius-base);
  background: color-mix(in srgb, var(--tone) 10%, var(--soj-card));
  color: var(--tone);
}

.mark-list {
  width: 44px;
  height: 44px;
  color: color-mix(in srgb, var(--tone) 84%, var(--soj-heading));
}

.mark-list.tone-2, .mark-pk { --tone: var(--soj-teal); }
.mark-list.tone-3, .mark-exam { --tone: var(--soj-d6); }
.mark-list.tone-0 { --tone: var(--soj-d4); }
.mark-contest { --tone: var(--soj-d9); }
.study-mark svg { width: 52%; height: 52%; stroke-width: 1.8; }
</style>
