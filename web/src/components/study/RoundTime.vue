<script setup lang="ts">
import { computed } from 'vue'
import { CalendarDays, Timer } from 'lucide-vue-next'
import { durationMinutes } from '@/utils/study'
import { fmtDate, fmtDay, fmtShort } from '@/utils/format'

const props = defineProps<{ start: string; end: string }>()
const sameDay = computed(() => fmtDay(props.start) === fmtDay(props.end))

function time(iso: string) {
  return fmtShort(iso).slice(-5)
}
</script>

<template>
  <span class="round-time" :title="`${fmtDate(start)} 至 ${fmtDate(end)}`">
    <span><CalendarDays aria-hidden="true" /><time :datetime="start">{{ fmtDay(start) }} {{ time(start) }}</time></span>
    <span>至 <time :datetime="end">{{ sameDay ? '' : fmtDay(end) + ' ' }}{{ time(end) }}</time></span>
  </span>
  <span><Timer aria-hidden="true" />{{ durationMinutes(start, end) }} 分钟</span>
</template>

<style scoped>
.round-time { flex-wrap: wrap; row-gap: 0; }
.round-time > span {
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-6);
  white-space: nowrap;
}
</style>
