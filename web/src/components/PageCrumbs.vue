<script setup lang="ts">
import { ChevronRight } from 'lucide-vue-next'
import type { CrumbItem } from '@/utils/crumbs'

defineProps<{ items: readonly CrumbItem[] }>()
</script>

<template>
  <nav v-if="items.length" class="soj-crumbs" aria-label="面包屑">
    <ol>
      <li v-for="(item, index) in items" :key="index" :title="item.label">
        <ChevronRight v-if="index" :size="16" aria-hidden="true" />
        <span v-if="index === items.length - 1" aria-current="page">{{ item.label }}</span>
        <RouterLink v-else-if="item.to" :to="item.to">{{ item.label }}</RouterLink>
        <button v-else-if="item.select" type="button" @click="item.select()">{{ item.label }}</button>
        <span v-else>{{ item.label }}</span>
      </li>
    </ol>
  </nav>
</template>

<style scoped>
.soj-crumbs {
  min-width: 0;
  max-width: 100%;
  font-family: var(--el-font-family);
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-regular);
  line-height: 1.6;
  color: var(--soj-ink-3);
  letter-spacing: normal;
  text-align: left;
}

ol, li {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-4);
  padding: 0;
  margin: 0;
}

ol { flex-wrap: wrap; list-style: none; }
li { max-width: 100%; min-width: 0; }
svg { flex: none; }

a, button, span {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: inherit;
  font: inherit;
  text-decoration: none;
}

button {
  padding: 0;
  border: 0;
  background: transparent;
  text-align: inherit;
  cursor: pointer;
}

a:hover, button:hover, a:focus-visible, button:focus-visible {
  color: var(--soj-blue);
  text-decoration: underline;
  text-underline-offset: .2em;
}

a:focus-visible, button:focus-visible {
  outline: 2px solid var(--soj-blue-line);
  outline-offset: 2px;
  border-radius: var(--el-border-radius-small);
}
</style>
