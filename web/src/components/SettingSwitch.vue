<script setup lang="ts">
const checked = defineModel<boolean>({ required: true })

// 空格键和关联标签会直接点击原生复选框。只让它的 change 更新一次，
// 避免外层开关的 click.prevent 让浏览器把 checked 回滚到旧值。
function handleNativeClick(event: MouseEvent) {
  if (event.target instanceof HTMLInputElement) event.stopPropagation()
}
</script>

<template>
  <el-switch v-model="checked" @click.capture="handleNativeClick" />
</template>
