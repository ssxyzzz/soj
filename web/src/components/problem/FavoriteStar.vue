<script setup lang="ts">
import { Star } from 'lucide-vue-next'

defineProps<{ active?: boolean; cell?: boolean; busy?: boolean }>()
defineEmits<{ toggle: [] }>()
</script>

<template>
  <button
    type="button"
    :class="['fav-btn', { on: active, cell }]"
    :title="active ? '取消收藏' : '收藏'"
    :aria-label="active ? '取消收藏' : '收藏'"
    :aria-pressed="!!active"
    :disabled="busy"
    @click.stop="$emit('toggle')"
  >
    <Star :size="cell ? 18 : 14" :stroke-width="1.8" />
  </button>
</template>

<style scoped>
.fav-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 22px;
  height: 22px;
  margin-right: 2px;
  border: none;
  border-radius: 6px;
  background: transparent;
  color: var(--soj-ink-3);
  cursor: pointer;
  vertical-align: middle;
  transition:
    color 0.15s,
    background-color 0.15s;
}

.fav-btn:hover {
  color: var(--soj-warning);
  background: color-mix(in srgb, var(--soj-warning) 12%, transparent);
}

.fav-btn.on {
  color: var(--soj-warning);
}

.fav-btn.on svg {
  fill: currentColor;
}

.fav-btn.cell {
  width: auto;
  height: auto;
  min-width: 44px;
  margin: 0;
  border-radius: 0;
}
.fav-btn:focus-visible { outline: 2px solid var(--soj-blue); outline-offset: -2px; }
</style>
