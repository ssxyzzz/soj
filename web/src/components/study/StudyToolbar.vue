<script setup lang="ts">
import { ref } from 'vue'
import { Search, X } from 'lucide-vue-next'

const filter = defineModel<string>({ required: true })
const query = defineModel<string>('query', { default: '' })
const input = ref<HTMLInputElement>()
defineProps<{
  label: string
  filters: { value: string; label: string; live?: boolean }[]
  placeholder?: string
  matches?: number
}>()

function clear() {
  query.value = ''
  input.value?.focus()
}
</script>

<template>
  <div class="study-toolbar">
    <div v-if="filters.length > 1" class="soj-seg page-seg" role="group" :aria-label="label">
      <button
        v-for="item in filters" :key="item.value"
        type="button"
        :class="{ on: filter === item.value }"
        :aria-pressed="filter === item.value"
        @click="filter = item.value"
      >
        {{ item.label }}<span v-if="item.live" class="live" role="img" aria-label="进行中" />
      </button>
    </div>
    <div v-if="placeholder" class="soj-input search">
      <Search aria-hidden="true" />
      <input
        ref="input" v-model="query" :aria-label="placeholder" :placeholder="placeholder"
        maxlength="128" @keydown.esc="!$event.isComposing && clear()"
      />
      <span v-if="query.trim() && matches != null" class="matches" role="status">{{ matches }} 项</span>
      <button v-if="query" type="button" aria-label="清空搜索" @click="clear"><X /></button>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.study-toolbar {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  flex-wrap: wrap;
  margin-bottom: var(--soj-sp-16);
}

.live {
  display: inline-block;
  width: 7px;
  height: 7px;
  margin-left: var(--soj-sp-4);
  vertical-align: middle;
  background: var(--soj-ac);
  border-radius: 50%;
  box-shadow: 0 0 0 1px var(--soj-card);
}

.search { width: clamp(244px, 38%, 360px); }
.page-seg + .search { margin-left: auto; }
.matches { white-space: nowrap; font-size: var(--soj-fs-12); }

.search button {
  display: inline-grid;
  place-items: center;
  width: 26px;
  height: 26px;
  margin-right: calc(-1 * var(--soj-sp-8));
  border: none;
  border-radius: var(--soj-radius-pill);
  background: transparent;
  color: var(--soj-ink-3);
  padding: 0;
  cursor: pointer;
}

.search button:hover, .search button:focus-visible {
  color: var(--soj-blue);
  background: var(--soj-blue-soft);
}

/* 窄屏和副列刚出现时，按工具栏实际宽度决定页签是否独占一行。 */
@media (max-width: 700px), (min-width: 993px) and (max-width: 1110px) {
  .study-toolbar {
    container: study-toolbar / inline-size;
    gap: var(--soj-sp-10);
  }
}

@container study-toolbar (max-width: 726px) {
  .study-toolbar .page-seg {
    display: flex;
    flex: 1 0 100%;
    flex-wrap: nowrap;
    border-radius: var(--soj-radius-pill);
    padding: var(--soj-sp-4);
  }
  .study-toolbar .page-seg button {
    flex: 1 0 auto;
    padding-inline: var(--soj-sp-4);
    transition-property: color, background, box-shadow;
  }
  .search { flex: 1 1 140px; width: auto; padding-inline: var(--soj-sp-12); gap: var(--soj-sp-6); }
}

/* 五项分段在小屏仍保持一行，给文字留出空间。 */
@media (max-width: 360px) {
  .study-toolbar .page-seg:has(> button:nth-child(5)) { gap: var(--soj-sp-2); }
  .study-toolbar .page-seg:has(> button:nth-child(5)) button {
    padding-inline: 0;
    font-size: var(--soj-fs-12);
  }
}
</style>
