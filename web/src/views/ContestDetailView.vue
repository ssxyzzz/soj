<script setup lang="ts">
// 比赛详情（薄壳，v0.5.4 ①：实现见 RoundDetailView）
import RoundDetailView from '@/components/RoundDetailView.vue'
</script>

<template>
  <RoundDetailView :key="String($route.params.id)" kind="contest" />
</template>
