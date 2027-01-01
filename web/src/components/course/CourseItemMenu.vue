<script setup lang="ts">
import { ArrowDown, ArrowUp, Ellipsis, Trash2 } from 'lucide-vue-next'

defineProps<{
  kind: '课时' | '章节'
  title: string
  index: number
  count: number
  removable: boolean
}>()
defineEmits<{ move: [to: number]; remove: [] }>()
</script>

<template>
  <el-dropdown trigger="click" placement="bottom-end" :hide-on-click="true">
    <button type="button" class="more" :aria-label="`${title}的更多${kind}操作`" :title="'更多' + kind + '操作'">
      <Ellipsis :size="18" aria-hidden="true" />
    </button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item v-if="count > 1" :disabled="index === 0" @click="$emit('move', index - 1)">
          <ArrowUp :size="15" />上移{{ kind }}
        </el-dropdown-item>
        <el-dropdown-item v-if="count > 1" :disabled="index === count - 1" @click="$emit('move', index + 1)">
          <ArrowDown :size="15" />下移{{ kind }}
        </el-dropdown-item>
        <el-dropdown-item v-if="removable" :divided="count > 1" @click="$emit('remove')">
          <span class="destructive"><Trash2 :size="15" />{{ kind === '章节' ? '删除空章' : '移除课时' }}</span>
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<style scoped>
.more {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  padding: 0;
  background: transparent;
  border: 0;
  border-radius: var(--el-border-radius-small);
  color: var(--soj-ink-3);
  cursor: pointer;
}
.more:is(:hover, :focus-visible, [aria-expanded="true"]) { background: var(--soj-blue-soft); color: var(--soj-blue); }
.destructive { display: inline-flex; align-items: center; color: var(--soj-danger-deep); }
svg { margin-right: var(--soj-sp-8); }
.more svg { margin-right: 0; }
</style>
