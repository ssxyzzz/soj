<script setup lang="ts">
import MdView from '@/components/MdView.vue'
import type { TopicHeading } from './discussMeta'

const props = defineProps<{ html?: string; article?: boolean }>()
const emit = defineEmits<{ outline: [entries: TopicHeading[]] }>()

// 只处理本次渲染的讨论正文，不改写持久化内容，也不影响题面、公告和编辑器。
function prepare(root: HTMLElement) {
  for (const table of root.querySelectorAll('table')) {
    const scroll = document.createElement('div')
    scroll.className = 'table-scroll'
    table.before(scroll)
    scroll.append(table)
  }
  if (!props.article) return
  const headings = [...root.querySelectorAll<HTMLElement>('h1,h2,h3')]
    .filter(h => !h.closest('details,blockquote,table') && h.textContent?.trim())
  const base = headings.reduce((n, h) => Math.min(n, Number(h.tagName[1])), 3)
  emit('outline', headings.map(target => ({
    title: target.textContent!.trim(),
    depth: Number(target.tagName[1]) - base,
    target,
  })))
}
</script>

<template>
  <div class="prose" :class="{ article }">
    <MdView :html="html || ''" @rendered="prepare" />
  </div>
</template>

<style scoped>
/* 讨论页需要独立的正文边界。MdView 的多根节点不承接外部布局类。 */
.prose { min-width: 0; overflow-wrap: anywhere; }
.prose :deep(.md-view-body) { font-size: var(--soj-fs-body); line-height: 1.75; }
.prose.article :deep(.md-view-body) { font-size: var(--soj-fs-rich); }
.prose :deep(.md-view-body > :first-child) { margin-top: 0; }
.prose :deep(.md-view-body > :last-child) { margin-bottom: 0; }
.prose :deep(.md-view-body :is(h1,h2,h3)) {
  scroll-margin-top: var(--soj-sticky-top);
  overflow-wrap: anywhere;
}
/* 装饰条独立定位，中文、强调和行内代码共用一行文字的换行规则。 */
.prose :deep(.md-view-body :is(h1,h2)) {
  display: block;
  position: relative;
  padding-left: var(--soj-sp-16);
}
.prose :deep(.md-view-body h1) {
  font-size: var(--soj-fs-22);
  padding-left: var(--soj-sp-24);
}
.prose :deep(.md-view-body :is(h1,h2)::before) { position: absolute; left: 0; top: 0.2em; }
.prose :deep(.soj-md.md-skin .md-view-body :not(pre) > code:not(.hljs):not(.highlight-chroma)) {
  border-color: transparent;
  padding-inline: var(--soj-sp-4);
}
.prose :deep(.soj-md.md-skin .md-view-body pre) {
  border-radius: var(--el-border-radius-base);
  padding-block: var(--soj-sp-4);
}
.prose :deep(.md-view-body pre > code) {
  white-space: pre;
  word-break: normal;
  overflow-x: auto;
  padding-right: var(--soj-sp-12);
}
/* 横滚区域在复制按钮前结束，滚动时文字也不会钻到按钮下。 */
.prose :deep(.md-view-body pre:has(> .md-copy-btn) > code) { margin-right: 64px; }
.prose :deep(.md-view-body pre .md-copy-btn) { top: calc(0.5 * var(--soj-fs-code) + var(--soj-sp-4)); }
.prose :deep(.table-scroll) {
  box-sizing: border-box;
  overflow-x: auto;
  width: fit-content;
  max-width: 100%;
  border-radius: var(--el-border-radius-base);
  margin-block: var(--soj-sp-16);
  border: 1px solid var(--soj-line);
}
.prose :deep(.md-view-body table) { margin: 0; overflow-wrap: normal; }
.prose :deep(.md-view-body table :is(th,td)) { min-width: 5em; }
</style>
