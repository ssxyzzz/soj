<script setup lang="ts">
import { ArrowDown } from 'lucide-vue-next'

defineProps<{ label: string }>()

// 窄屏时副列位于主列之后，长列表可直达管理、成绩和目录，不改变页面路由。
function jump() {
  const rail = document.getElementById('study-tools')
  rail?.focus({ preventScroll: true })
  rail?.scrollIntoView({ block: 'start' })
}
</script>

<template>
  <button type="button" class="jump" aria-controls="study-tools" @click="jump">
    {{ label }}<ArrowDown :size="14" aria-hidden="true" />
  </button>
</template>

<style scoped>
.jump {
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-4);
  flex: none;
  cursor: pointer;
  font: inherit;
  font-weight: var(--soj-fw-emphasis);
  font-size: var(--soj-fs-13);
  color: var(--soj-blue);
  border: 0;
  padding: var(--soj-sp-6) 0;
  background: transparent;
}

@media (min-width: 993px) {
  .jump { display: none; }
}
</style>
