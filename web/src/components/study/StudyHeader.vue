<script setup lang="ts">
import PageCrumbs from '@/components/PageCrumbs.vue'
import type { CrumbItem } from '@/utils/crumbs'
import StudyMark, { type StudyKind } from './StudyMark.vue'

defineProps<{
  title: string
  kind: StudyKind
  seed?: number
  crumbs: CrumbItem[]
  railLabel?: string
}>()
</script>

<template>
  <header class="card study-header">
    <div class="head">
      <PageCrumbs :items="crumbs" />
      <StudyRailLink v-if="railLabel" :label="railLabel" />
    </div>
    <div class="identity">
      <StudyMark :kind="kind" :seed="seed" />
      <div class="identity-copy">
        <div class="headline" :class="{ 'class-headline': kind === 'class' }"><h1 :title="title">{{ title }}</h1><slot name="badges" /></div>
        <div v-if="$slots.meta" class="study-meta"><slot name="meta" /></div>
      </div>
    </div>
    <div v-if="$slots.default" class="body"><slot /></div>
  </header>
</template>

<style scoped>
.study-header {
  padding: var(--soj-sp-16) var(--soj-sp-20) var(--soj-sp-20);
  margin-bottom: var(--soj-sp-16);
}

.study-header > .head { margin-bottom: var(--soj-sp-12); }

.identity, .headline {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
}

.identity-copy { min-width: 0; }
.headline { flex-wrap: wrap; gap: var(--soj-sp-6) var(--soj-sp-10); }
.headline h1 {
  margin: 0;
  font-size: var(--soj-fs-22);
  color: var(--soj-heading);
  font-weight: var(--soj-fw-heavy);
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.class-headline h1 {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.study-meta { margin-top: var(--soj-sp-4); }
.body { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--soj-sp-14); margin-top: var(--soj-sp-14); overflow-wrap: anywhere; }
.body:empty { display: none; }

@media (max-width: 600px) {
  .study-header { padding: var(--soj-sp-12) var(--soj-sp-16) var(--soj-sp-16); }
  .identity { align-items: flex-start; gap: var(--soj-sp-10); }
  .identity .study-mark { width: 34px; height: 34px; font-size: var(--soj-fs-16); }
  .headline h1 { font-size: var(--soj-fs-20); }
  .identity-copy { display: contents; }
  .identity { display: grid; grid-template-columns: auto minmax(0, 1fr); align-items: center; }
  .study-meta { grid-column: 1 / -1; margin: 0; gap: var(--soj-sp-4) var(--soj-sp-12); }
}
</style>
