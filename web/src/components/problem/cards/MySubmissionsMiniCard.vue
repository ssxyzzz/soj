<script setup lang="ts">
// 点击最近记录直达详情，卡头可查看全部。未揭榜时不显示分数或耗时。
import RailCard from '@/components/RailCard.vue'
import SubStatus from '@/components/SubStatus.vue'
import { fmtRel, fmtShort, isQueueStatus } from '@/utils/format'
import type { Submission } from '@/types'

defineProps<{
  rows: Submission[]
  /** OI 赛时未揭榜：状态位显示「已记录」，耗时列退回提交时间 */
  masked?: boolean
}>()
const emit = defineEmits<{ (e: 'open', row?: Submission): void }>()
</script>

<template>
  <RailCard title="我的提交" class="aside-card">
    <template #actions>
      <el-button link type="primary" size="small" @click="emit('open')">查看全部</el-button>
    </template>
    <template v-if="rows.length">
      <button v-for="s in rows.slice(0, 3)" :key="s.id" type="button" class="soj-mini-li" @click="emit('open', s)">
        <span v-if="masked" class="dim recorded">已记录</span>
        <SubStatus v-else :status="s.status" :score="s.score" />
        <span class="grow mono">#{{ s.id }}</span>
        <!-- 相对时间列（2026-10-25 用户反馈）：N 秒/分钟/小时前；含中文不挂 mono（修复⑫） -->
        <span class="t">{{ fmtRel(s.created_at) }}</span>
        <!-- 未揭榜/排队中回退提交时间；已判定即显示（0 总耗时也出 "0ms"，v0.96.2 同列表口径） -->
        <span class="t mono">{{ !masked && !isQueueStatus(s.status) ? `${s.time_ms ?? 0}ms` : fmtShort(s.created_at).split(' ')[1] }}</span>
      </button>
    </template>
    <p v-else class="hint">还没有提交过本题。</p>
  </RailCard>
</template>

<style scoped>
.soj-mini-li {
  cursor: pointer;
  width: 100%;
  border: 0;
  background: transparent;
  color: inherit;
  text-align: left;
  font-family: inherit;
}

/* 赛时「已记录」占位：与 SubStatus 胶囊同高的弱化文本 */
.recorded {
  flex: none;
}
</style>
