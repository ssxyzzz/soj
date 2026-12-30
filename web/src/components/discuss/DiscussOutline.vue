<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useListener } from '@/composables/useWindowListener'
import type { TopicHeading } from './discussMeta'

const props = defineProps<{ entries: TopicHeading[]; railEnd?: HTMLElement }>()
const emit = defineEmits<{ select: [] }>()
const list = ref<HTMLElement>()
const active = ref(0)
const pinned = defineModel<boolean>('pinned', { default: false })

// 与题单目录一致，每帧至多定位一次。读取实时位置，图片和公式撑高正文后仍能准确定位。
let frame = 0
function track() {
  if (frame) return
  frame = requestAnimationFrame(() => {
    frame = 0
    const offset = parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--soj-sticky-top')) || 84
    // 等目录下方的相关讨论滚过后再吸顶，避免遮挡链接。
    if (props.railEnd) {
      const shouldPin = props.railEnd.getBoundingClientRect().bottom <= offset
      if (shouldPin !== pinned.value) pinned.value = shouldPin
    }
    let start = 0
    let end = props.entries.length
    while (start < end) {
      const mid = (start + end) >> 1
      if (props.entries[mid].target.getBoundingClientRect().top <= offset + 16) start = mid + 1
      else end = mid
    }
    active.value = Math.max(0, start - 1)
  })
}
useListener(window, 'scroll', track, { passive: true })
useListener(window, 'resize', track)
watch(() => props.entries, track, { immediate: true, flush: 'post' })
onBeforeUnmount(() => cancelAnimationFrame(frame))

// 只滚动目录自身，避免把页面拉回副列。
watch(active, index => {
  const box = list.value
  const row = box?.children[index]
  if (!box || !row) return
  const rect = row.getBoundingClientRect()
  const bounds = box.getBoundingClientRect()
  if (rect.top < bounds.top) box.scrollTop += rect.top - bounds.top
  if (rect.bottom > bounds.bottom) box.scrollTop += rect.bottom - bounds.bottom
})

async function jump(target: HTMLElement) {
  emit('select')
  await nextTick()
  target.tabIndex = -1
  target.focus({ preventScroll: true })
  target.scrollIntoView({ block: 'start', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
}
</script>

<template>
  <nav ref="list" class="outline" aria-label="讨论目录">
    <button
      v-for="(item, i) in entries" :key="i" type="button" :title="item.title"
      :style="{ '--depth': item.depth }" :aria-current="active === i ? 'location' : undefined"
      @click="jump(item.target)"
    >
      {{ item.title }}
    </button>
  </nav>
</template>

<style scoped>
.outline { max-height: min(360px, 40vh); overflow-y: auto; overscroll-behavior: contain; }
button {
  display: block;
  position: relative;
  width: 100%;
  text-align: left;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  padding: var(--soj-sp-8) var(--soj-sp-12);
  padding-left: calc(var(--soj-sp-12) + var(--depth) * var(--soj-sp-16));
  border: 0;
  border-radius: var(--el-border-radius-small);
  font: inherit;
  font-size: var(--soj-fs-14);
  line-height: 1.5;
  color: var(--soj-ink-2);
  background: transparent;
  cursor: pointer;
}
button:hover, button:focus-visible, button[aria-current] {
  color: var(--soj-blue-deep);
  background: var(--soj-blue-soft);
  outline-offset: -2px;
}
button[aria-current] { font-weight: var(--soj-fw-bold); }
button[aria-current]::before {
  content: '';
  position: absolute;
  inset: 9px auto 9px 0;
  width: 3px;
  border-radius: var(--soj-radius-pill);
  background: var(--soj-blue);
}
</style>
