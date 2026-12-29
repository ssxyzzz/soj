<script setup lang="ts">
// 功能标题与右侧操作共用卡头，卡体可继续按功能分组。
withDefaults(
  defineProps<{
    title?: string
  }>(),
  { title: undefined },
)
</script>

<template>
  <el-card shadow="never" class="rail-card">
    <template v-if="title || $slots.title" #header>
      <div class="rail-t"><slot name="title">{{ title }}</slot></div>
      <div v-if="$slots.actions" class="rail-actions"><slot name="actions" /></div>
    </template>
    <slot />
  </el-card>
</template>

<style scoped>
.rail-card :deep(.el-card__header) {
  padding: var(--soj-sp-16) var(--soj-sp-20) 0;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-6) var(--soj-sp-12);
}

.rail-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  flex-wrap: wrap;
}

.rail-t {
  flex: 1 1 auto;
  min-width: 0;
  overflow-wrap: anywhere;
  font-size: var(--soj-fs-body);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
}
</style>
