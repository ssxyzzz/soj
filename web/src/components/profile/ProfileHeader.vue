<script setup lang="ts">
import { computed } from 'vue'

import TierBadge from '@/components/TierBadge.vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useLevelsStore } from '@/stores/levels'
import type { Achievement, UserPage } from '@/types'
import { fmtDay } from '@/utils/format'
import AchievementMedal from './AchievementMedal.vue'

const props = defineProps<{ profile: UserPage; badges: Achievement[] }>()
defineEmits<{ inspect: [badge: Achievement] }>()
const levels = useLevelsStore()
levels.ensure()

const count = (n: number) => n.toLocaleString('zh-CN')
const level = computed(() => props.profile.level)
const percent = computed(() => {
  const lv = level.value
  if (!lv || lv.next_xp == null) return 100
  const start = levels.cfg?.thresholds[lv.level - 2] ?? 0
  const span = lv.next_xp - start
  return span > 0 ? Math.min(100, Math.max(0, Math.round((lv.xp - start) * 100 / span))) : 100
})
const stats = computed(() => {
  const { stats, first_ac, rank } = props.profile
  return [
    { name: '已解决', value: first_ac ? count(first_ac.length) : '—', hint: '按可见题目去重统计' },
    { name: '提交次数', value: count(stats.submissions) },
    { name: 'AC 率', value: Math.round(stats.ac_rate * 1000) / 10 + '%',
      hint: count(stats.accepted) + ' 次 AC / ' + count(stats.submissions) + ' 次提交' },
    { name: '解答', value: stats.answers_accepted == null ? '—' : count(stats.answers_accepted), hint: '讨论区被采纳的解答数' },
    { name: '全站排名', value: rank?.solved && rank.rank ? '#' + count(rank.rank) : '—', hint: '按等级、经验、解题数排序' },
  ]
})
</script>

<template>
  <section class="card profile-header" aria-label="个人资料">
    <svg viewBox="0 0 124 170" width="145" height="190" aria-hidden="true" class="watermark">
      <path d="M73 0 8 92 58 88 30 170 122 55 72 61 104 0Z" fill="currentColor" />
    </svg>
    <UserAvatar class="avatar" :src="profile.avatar_url" :name="profile.nickname || profile.username" />
    <div class="identity">
      <div class="name-line">
        <h1>{{ profile.nickname || profile.username }}</h1>
        <TierBadge v-if="level" :tier="level.level" kind="level" />
        <div v-if="badges.length" class="badges">
          <button
            v-for="badge in badges" :key="badge.code" type="button"
            :aria-label="'查看勋章 ' + badge.name" :title="badge.name" @click="$emit('inspect', badge)"
          >
            <AchievementMedal :badge="badge" />
          </button>
        </div>
      </div>
      <div class="meta">
        <span class="mono">@{{ profile.username }}</span>
        <span>注册于 {{ fmtDay(profile.created_at) }}</span>
        <span v-if="profile.grade">{{ profile.grade }}</span>
        <span v-if="profile.gender">{{ profile.gender }}</span>
        <span v-if="profile.region">{{ profile.region }}</span>
        <span v-if="profile.school">{{ profile.school }}</span>
        <span v-if="profile.qq">QQ {{ profile.qq }}</span>
      </div>
      <div
        v-if="level" class="xp"
        :title="level.next_xp == null ? '已满级' : '本级进度 ' + percent + '% · 升级门槛 ' + count(level.next_xp) + ' XP'"
      >
        <span class="track" role="progressbar" aria-label="本级进度" :aria-valuenow="percent">
          <i :style="{ width: percent + '%' }" />
        </span>
        <span>
          <b>{{ count(level.xp) }} XP</b>
          <template v-if="level.next_xp != null"> · 距 Lv.{{ level.level + 1 }} 还差 {{ count(Math.max(0, level.next_xp - level.xp)) }} XP</template>
          <template v-else> · 已满级</template>
        </span>
      </div>
    </div>
    <dl class="stats">
      <div v-for="stat in stats" :key="stat.name" class="stat" :title="stat.hint">
        <dt>{{ stat.name }}</dt>
        <dd>{{ stat.value }}</dd>
      </div>
    </dl>
  </section>
</template>

<style scoped>
.profile-header {
  position: relative;
  isolation: isolate;
  display: flex;
  align-items: center;
  gap: var(--soj-sp-20);
  overflow: hidden;
  padding: var(--soj-sp-20) var(--soj-sp-24);
  background: linear-gradient(104deg, var(--soj-card) 12%, color-mix(in srgb, var(--soj-blue) 2%, var(--soj-card)) 54%, color-mix(in srgb, var(--soj-blue-hi) 17%, var(--soj-card)));
}

.profile-header::before {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  --grid: color-mix(in srgb, var(--soj-blue-hi) 10%, transparent) 1px, transparent 1px;
  background: linear-gradient(90deg, var(--grid)), linear-gradient(var(--grid));
  background-size: 23px 23px;
  mask-image: linear-gradient(to right, transparent 25%, var(--soj-white));
}

.watermark {
  position: absolute;
  z-index: -1;
  right: 0;
  top: -36px;
  color: var(--soj-blue-hi);
  opacity: 0.12;
  transform: rotate(8deg);
}

.profile-header .avatar {
  width: 76px;
  height: 76px;
  font-size: var(--soj-fs-32);
  background: linear-gradient(140deg, var(--soj-blue-lo), var(--soj-blue), var(--soj-blue-hi));
  outline: 3px solid var(--soj-card);
  box-shadow: 0 3px 14px color-mix(in srgb, var(--soj-blue-lo) 20%, transparent);
}
.identity { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.name-line, .meta, .xp, .badges {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-4) var(--soj-sp-10);
}
.name-line h1 {
  margin: 0;
  color: var(--soj-heading);
  font-size: var(--soj-fs-22);
  font-weight: var(--soj-fw-heavy);
  line-height: 1.25;
}
.name-line { min-height: 32px; }
.badges { gap: var(--soj-sp-4); }
.badges button {
  display: grid;
  width: 32px;
  padding: 0;
  border: none;
  background: none;
  cursor: pointer;
  border-radius: var(--el-border-radius-small);
  transition: transform .18s ease;
}
.badges button:is(:hover, :focus-visible) { transform: translateY(-2px) scale(1.08); }
.meta, .xp, .stats { color: var(--soj-ink-3); font-size: var(--soj-fs-12); }
.meta {
  gap: var(--soj-sp-2) var(--soj-sp-8);
  margin-top: var(--soj-sp-4);
  font-size: var(--soj-fs-13);
  line-height: 1.5;
}
.meta span + span::before {
  content: '';
  display: inline-block;
  width: 3px;
  height: 3px;
  margin-right: var(--soj-sp-8);
  background: currentColor;
  border-radius: 50%;
  vertical-align: middle;
  opacity: .55;
}
.xp { margin-top: var(--soj-sp-10); line-height: 1.5; }
.track {
  flex: 1 1 95px;
  max-width: 180px;
  height: 7px;
  border-radius: var(--soj-radius-pill);
  background: var(--soj-line-2);
}
.track i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, color-mix(in srgb, var(--soj-lv5) 66%, var(--soj-white)), var(--soj-d6));
}
.stats {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  width: min(48%, 620px);
  margin: 0;
}
.stat {
  display: flex;
  flex-direction: column-reverse;
  gap: var(--soj-sp-4);
  align-items: center;
  text-align: center;
  position: relative;
  overflow-wrap: anywhere;
  container-type: inline-size;
}
.stat + .stat::before {
  content: '';
  position: absolute;
  height: 68%;
  left: 0;
  top: 16%;
  width: 1px;
  background: color-mix(in srgb, var(--soj-ink-3) 17%, transparent);
}
.stat dd {
  margin: 0;
  color: var(--soj-heading);
  font-size: var(--soj-fs-28);
  font-variant-numeric: tabular-nums;
  font-weight: var(--soj-fw-bold);
  letter-spacing: -.02em;
  line-height: 1.35;
}
.stat:first-child dd { color: var(--soj-blue); }
@container (max-width: 104px) { .stat dd { font-size: var(--soj-fs-22); } }
@container (max-width: 82px) { .stat dd { font-size: var(--soj-fs-16); } }
@container (max-width: 61px) { .stat dd { font-size: var(--soj-fs-14); } }
@media (max-width: 940px) {
  .profile-header { flex-wrap: wrap; padding: var(--soj-sp-16); gap: var(--soj-sp-12) var(--soj-sp-16); }
  .stats { width: 100%; padding-top: var(--soj-sp-10); border-top: 1px solid var(--soj-line); }
  .stat { gap: var(--soj-sp-2); }
  .stat dd { font-size: var(--soj-fs-20); }
}
@media (max-width: 610px) {
  .profile-header { padding: var(--soj-sp-14) var(--soj-sp-10); gap: var(--soj-sp-10); }
  .profile-header .avatar { width: 50px; height: 50px; font-size: var(--soj-fs-22); }
  .name-line { gap: var(--soj-sp-4) var(--soj-sp-6); }
  .name-line h1 { font-size: var(--soj-fs-18); }
  .badges button { width: 25px; }
  .meta, .xp { font-size: var(--soj-fs-12); gap: var(--soj-sp-4); }
  .meta span + span::before { margin-right: var(--soj-sp-4); }
  .track { flex-basis: 50px; max-width: none; }
  .xp { margin-top: var(--soj-sp-6); }
  .stat dd { font-size: var(--soj-fs-16); }
}
@media (max-width: 400px) {
  .stat dd { font-size: var(--soj-fs-14); }
  .profile-header .avatar { width: 42px; height: 42px; }
}
@media (prefers-reduced-motion: reduce) {
  .badges button { transition: none; }
}
</style>
