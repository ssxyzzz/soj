<script setup lang="ts">
import { BookOpen, CalendarDays, ChevronRight } from 'lucide-vue-next'
import { useRouter } from 'vue-router'
import { fmtDay } from '@/utils/format'
import { contestDisplay } from '@/utils/contestDisplay'
import { studySummary } from '@/utils/study'
import type { ContestListItem } from '@/types'
import StudyMark from './StudyMark.vue'
import StudyProgress from './StudyProgress.vue'
import RoundTime from './RoundTime.vue'

const router = useRouter()
defineProps<{
  title: string
  kind: 'assignment' | 'exam' | 'contest'
  to: string
  total: number
  start: string
  end?: string
  solved?: number
  intro?: string
  status?: ContestListItem['status']
}>()
</script>

<template>
  <article class="card study-card activity" :class="{ running: status === 'running' }" @click="router.push(to)">
    <StudyMark :kind="kind" />
    <div class="activity-main">
      <h3>
        <RouterLink class="clink" :to="to" :title="title" draggable="false" @click.stop>{{ title }}</RouterLink>
      </h3>
      <p v-if="intro?.trim()" class="description">{{ studySummary(intro) }}</p>
      <div class="study-meta">
        <RoundTime v-if="end" :start="start" :end="end" />
        <time v-else :datetime="start"><CalendarDays aria-hidden="true" />{{ fmtDay(start) }} 发布</time>
        <span><BookOpen aria-hidden="true" />{{ total }} 题</span>
      </div>
    </div>
    <span v-if="status" class="contest-state" :class="status">{{ contestDisplay[status].label }}</span>
    <template v-else>
      <StudyProgress v-if="solved !== undefined && total" :total="total" :solved="solved" />
      <div class="activity-action"><slot><ChevronRight :size="18" class="dim" aria-hidden="true" /></slot></div>
    </template>
  </article>
</template>

<style scoped>
.activity {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-14);
  padding: var(--soj-sp-16) var(--soj-sp-20);
}

.activity.running { border-color: var(--soj-blue-line); }
.activity-main { min-width: 0; flex: 1; }
.activity-action { display: flex; }
h3, .description { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
h3 {
  margin: 0;
  color: var(--soj-heading);
  font-size: var(--soj-fs-18);
  font-weight: var(--soj-fw-bold);
  line-height: 1.45;
}

.study-meta, .description { margin: var(--soj-sp-6) 0 0; }
.description { line-height: 1.5; color: var(--soj-ink-2); font-size: var(--soj-fs-14); }
.description:empty { display: none; }
.activity .progress { flex: 0 1 180px; display: grid; gap: var(--soj-sp-8); }

@container activities (max-width: 620px) {
  .activity {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: var(--soj-sp-10);
    padding: var(--soj-sp-16);
  }
  .activity-main { display: contents; }
  .activity .study-mark { width: 32px; height: 32px; }
  .activity .description, .activity .study-meta, .activity .progress {
    grid-column: 1 / -1;
    margin: 0;
  }
  .activity .progress { display: flex; }
  .study-meta { gap: var(--soj-sp-4) var(--soj-sp-10); }
  .activity-action, .contest-state { grid-row: 1; grid-column: 3; }
}
</style>
