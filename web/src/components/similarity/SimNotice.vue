<script setup lang="ts">
defineProps<{ title: string; error?: boolean }>()
</script>

<template>
  <div class="sim-notice" :class="{ error }" :role="error ? 'alert' : 'status'">
    <strong>{{ title }}</strong>
    <div v-if="$slots.default" class="detail"><slot /></div>
    <div v-if="$slots.action" class="action"><slot name="action" /></div>
  </div>
</template>

<style scoped>
.sim-notice {
  padding: var(--soj-sp-16);
  border-radius: var(--soj-radius-table);
  background: var(--soj-surface-2);
  color: var(--soj-heading);
  font-size: var(--soj-fs-14);
  overflow-wrap: anywhere;
}

.error strong {
  color: var(--soj-danger-deep);
}

.detail {
  margin-top: var(--soj-sp-6);
  color: var(--soj-ink-2);
  line-height: 1.75;
}

.action {
  margin-top: var(--soj-sp-10);
}
</style>
