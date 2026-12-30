<script setup lang="ts">
import { useMediaQuery } from '@/composables/useWindowListener'

defineProps<{
  total: number
  currentPage: number
  pageSize: number
  withTotal?: boolean
  pageSizes?: number[]
}>()
const emit = defineEmits<{
  'current-change': [page: number]
  'size-change': [size: number]
}>()
const compact = useMediaQuery('(max-width: 600px)')
</script>

<template>
  <el-pagination
    class="list-pager"
    background
    :layout="`${pageSizes ? 'sizes, ' : ''}prev, pager, next${withTotal ? ', total' : ''}`"
    :page-sizes="pageSizes"
    :pager-count="compact ? 5 : 7"
    :total="total"
    :current-page="currentPage"
    :page-size="pageSize"
    @current-change="(page: number) => emit('current-change', page)"
    @size-change="(size: number) => emit('size-change', size)"
  />
</template>
