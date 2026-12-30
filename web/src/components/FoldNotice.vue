<script setup lang="ts">
import { ref, watch } from 'vue'
import MdView from './MdView.vue'

const props = defineProps<{ id: string; html: string }>()
const noticeBody = ref<HTMLElement>()
const expanded = ref(false)
const collapsible = ref(false)

// 测量未裁切的正文，异步 Markdown、图片和窗口变宽都会改变实际高度。
watch(noticeBody, (body, _, cleanup) => {
  if (!body) return
  const observer = new ResizeObserver(() => {
    const line = parseFloat(getComputedStyle(body).lineHeight)
    collapsible.value = body.getBoundingClientRect().height > line * 3 + 1
    if (!collapsible.value) expanded.value = false
  })
  observer.observe(body)
  cleanup(() => observer.disconnect())
})

watch(() => props.html, () => { expanded.value = false })
</script>

<template>
  <div class="fold-notice" :class="{ expanded }">
    <div :id="id" :class="{ clipped: collapsible && !expanded }">
      <div ref="noticeBody" class="notice-content"><MdView :html="html" /></div>
    </div>
    <el-button v-if="collapsible" link type="primary" :aria-expanded="expanded" :aria-controls="id" @click="expanded = !expanded">
      {{ expanded ? '收起' : '展开全部' }}
    </el-button>
  </div>
</template>

<style scoped>
.notice-content {
  display: flow-root;
  font-size: var(--soj-fs-14);
  line-height: 1.6;
}

.clipped {
  font-size: var(--soj-fs-14);
  line-height: 1.6;
  max-height: 3lh;
  overflow: hidden;
}

/* 截取三行时沿用首页公告行距，避免默认 Markdown 段距把第三行挤出。 */
.notice-content :deep(.vditor-reset) { font-size: var(--soj-fs-14); line-height: 1.6; }
.fold-notice:not(.expanded) .notice-content :deep(.vditor-reset p) { margin-block: 0; }
.fold-notice > .el-button { margin-top: var(--soj-sp-6); }
</style>
