<script setup lang="ts">
defineProps<{ title: string; saving: boolean }>()
defineEmits<{ save: [] }>()
</script>

<template>
  <AdminCard class="settings-card" :title="title">
    <template #actions>
      <el-button type="primary" :loading="saving" @click="$emit('save')">保存设置</el-button>
    </template>
    <AdminForm>
      <slot />
    </AdminForm>
  </AdminCard>
</template>
