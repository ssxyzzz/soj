<script setup lang="ts">
import { computed } from 'vue'
import type { ContestListItem } from '@/types'
import RailCard from '@/components/RailCard.vue'
import { fmtDate } from '@/utils/format'
import { roundTimePercent, durationMinutes } from '@/utils/study'
import RoundCountdown from './RoundCountdown.vue'

const props = defineProps<{ round: ContestListItem; kind: 'exam' | 'contest'; now: number }>()
const running = computed(() => props.round.status === 'running')
const exam = computed(() => props.kind === 'exam')
const href = computed(() => `/${props.kind}s/${props.round.id}`)
</script>

<template>
  <RailCard class="aside-card reminder" :title="exam ? '考试进行中' : running ? '比赛进行中' : '下一场比赛'">
    <RouterLink class="reminder-title" :to="href">{{ round.title }}</RouterLink>
    <RoundCountdown :running="running" :ms="Date.parse(running ? round.end : round.start) - now" />
    <template v-if="running">
      <div class="soj-pbar"><i :style="{ width: roundTimePercent(round, now) + '%' }" /></div>
      <div class="hint"><span>剩余时间</span><span>共 {{ durationMinutes(round.start, round.end) }} 分钟</span></div>
      <el-button type="primary" class="rail-action" @click="$router.push(href)">{{ exam ? '进入考试' : '进入赛场' }}</el-button>
    </template>
    <p v-else class="study-rail-note">{{ fmtDate(round.start) }} 开赛</p>
  </RailCard>
</template>

<style scoped>
.reminder-title {
  display: block;
  overflow-wrap: anywhere;
  text-decoration: none;
  font-size: var(--soj-fs-section);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
}
.reminder-title:hover { color: var(--soj-blue); }
.soj-countdown { margin: var(--soj-sp-12) 0 var(--soj-sp-10); }
.hint {
  display: flex;
  justify-content: space-between;
  margin: var(--soj-sp-8) 0 var(--soj-sp-14);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
}
</style>
