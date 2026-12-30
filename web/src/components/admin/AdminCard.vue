<script setup lang="ts">
// 管理面板的标题、计数与操作共用卡头。紧凑尺寸只用于操作区，卡内表单保留默认尺寸。
defineProps<{ title: string; tip?: string }>()
</script>

<template>
  <el-card>
    <template #header>
      <div class="head admin-head">
        <div class="admin-heading">
          <h2>
            <TipLabel v-if="tip" :label="title" :tip="tip" />
            <template v-else>{{ title }}</template>
          </h2>
          <div v-if="$slots.meta" class="admin-meta dim"><slot name="meta" /></div>
        </div>
        <el-config-provider v-if="$slots.tools || $slots.actions" size="small">
          <div v-if="$slots.tools" class="admin-tools button-row">
            <slot name="tools" />
          </div>
          <div v-if="$slots.actions" class="admin-actions button-row">
            <slot name="actions" />
          </div>
        </el-config-provider>
      </div>
    </template>
    <slot />
  </el-card>
</template>

<style scoped>
.admin-head,
.admin-heading,
.admin-tools,
.admin-actions,
.admin-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-8);
}

.admin-head {
  min-height: 36px;
  row-gap: var(--soj-sp-12);
}

.admin-heading {
  margin-right: auto;
}

.admin-heading h2 {
  margin: 0;
  font: inherit;
}

.admin-meta {
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-regular);
}

.admin-tools,
.admin-actions {
  min-width: 0;
  max-width: 100%;
  font-weight: var(--soj-fw-regular);
}

/* 窄屏把辅助工具放到下一行，主操作留在标题旁。 */
@media (max-width: 680px) {
  .admin-tools {
    order: 1;
    flex-basis: 100%;
  }
}
</style>
