<script setup lang="ts">
// 复用个人设置的标签列和行距，保留表单项与输入控件之间的标签关联。
defineProps<{
  label: string
  hint?: string
  tip?: string
  unit?: string
  wide?: boolean
}>()
</script>

<template>
  <el-form-item class="frow setting-row" :label="label">
    <template #label>
      <TipLabel v-if="tip" class="fl" :label="label" :tip="tip" />
      <span v-else class="fl">{{ label }}</span>
    </template>
    <div class="setting-value" :class="{ 'setting-wide': wide }">
      <slot />
      <span v-if="unit" class="setting-unit">{{ unit }}</span>
    </div>
    <span v-if="hint" class="setting-hint fd-inline">{{ hint }}</span>
  </el-form-item>
</template>

<style scoped>
.setting-value {
  flex: 0 1 220px;
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  min-width: 0;
  max-width: 100%;
  min-height: var(--el-component-size);
}

.setting-wide {
  flex-basis: 100%;
  container: setting-values / inline-size;
}

.setting-unit {
  flex: none;
  color: var(--soj-ink-2);
  font-size: var(--soj-fs-14);
}

.setting-hint {
  flex: 1 1 220px;
  overflow-wrap: anywhere;
}
</style>
