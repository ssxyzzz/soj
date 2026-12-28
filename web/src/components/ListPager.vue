<script setup lang="ts">
import { useMediaQuery } from '@/composables/useWindowListener'

defineProps<{
  total: number
  currentPage: number
  pageSize: number
  withTotal?: boolean
}>()
const emit = defineEmits<{ 'current-change': [page: number] }>()
const compact = useMediaQuery('(max-width: 600px)')
</script>

<template>
  <el-pagination
    class="list-pager"
    background
    :layout="withTotal ? 'prev, pager, next, total' : 'prev, pager, next'"
    :pager-count="compact ? 5 : 7"
    :total="total"
    :current-page="currentPage"
    :page-size="pageSize"
    @current-change="(page: number) => emit('current-change', page)"
  />
</template>
