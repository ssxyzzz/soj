<script setup lang="ts">
import { computed, useId } from 'vue'
import type { Achievement } from '@/types'

const props = defineProps<{ badge: Achievement }>()
const id = useId()
const hexagon = 'M46 4q4-2 8 0l33 19q4 2 4 8v38q0 6-4 8L54 96q-4 2-8 0L13 77q-4-2-4-8V31q0-6 4-8Z'
const glint = 'M0-10 Q.6-.6 9 0 Q.6.6 0 10 Q-.6.6-9 0 Q-.6-.6 0-10Z'
// 勋章金属和珐琅的固有色在三种页面主题下相同。
const metals = {
  locked: ['#dbe6f3', '#95a6bc', '#536785', '#25344e', '#d0dafa'],
  bronze: ['#fff0ce', '#f09e5c', '#a25022', '#652805', '#ffcb8c'],
  silver: ['#fff', '#d0eeff', '#7097c2', '#33496e', '#76e2ff'],
  gold: ['#fff9cb', '#ffcb3c', '#cd680b', '#834112', '#fff282'],
  color: ['#76faff', '#e794ff', '#795bfe', '#381674', '#ffb35c'],
}
const tier = computed(() => props.badge.unlocked_at ? props.badge.tier : 'locked')
const colors = computed(() => {
  const [hi, mid, low, edge, accent] = metals[tier.value]
  const prismatic = tier.value === 'color'
  return {
    hi, mid, edge, accent,
    rim: prismatic ? ['#9bffff', '#4be9ff', '#9073ff', '#ff99ef', '#fff199', '#ffae69', '#eb78ff'] : [hi, mid, low, hi, mid, low, hi],
    face: prismatic ? [edge, '#512f9d', '#291268'] : [hi, mid, low],
    ink: prismatic ? ['#fffbd4', '#ffcc42', '#e86808'] : [hi, accent, mid],
  }
})
const symbols = {
  arrow: 'M3 12h18m-7-7 7 7-7 7',
  bolt: 'M14 2 3 14h8l-1 8 11-13h-8Z',
  book: 'M12 6Q7 2 2 4v15q5-2 10 2 5-4 10-2V4q-5-2-10 2v15Z',
  calendar: 'M5 5h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V7q0-2 2-2Zm2-3v6m10-6v6M3 11h18M8 15h.1M12 15h.1M16 15h.1M8 18h.1M12 18h.1',
  clock: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM12 6v6l4 2',
  crown: 'm2 6 5 5 5-8 5 8 5-5-3 12H5ZM6 21h12',
  fire: 'M10 22C3 20 1 13 7 7c0 2 1 3 2 3 2-2 3-6 2-9 10 6 14 17 3 21 2-3 0-7-2-8 0 3-4 4-2 8Z',
  flag: 'M4 22V3q4-3 8 0t8 0v11q-4 3-8 0t-8 0',
  galaxy: 'M5 15 9 6l9 2 1 10-9 1-5-4M9 6l10 12M5 15l13-7M7 15a2 2 0 1 1-4 0 2 2 0 1 1 4 0M11 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0M20 8a2 2 0 1 1-4 0 2 2 0 1 1 4 0M21 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
  history: 'M3 11a9 9 0 1 1 2 7M3 5v6h6m3-4v5l4 2',
  moon: 'M20.7 14.1A9 9 0 0 1 9.8 3.2a9.1 9.1 0 1 0 10.9 10.9Z',
  peak: 'M1 20 9 4l5 9 3-6 6 13ZM6 10l3 3 3-3',
  plant: 'M12 22V11M12 14Q12 3 22 3q0 11-10 11M12 18Q12 7 2 7q0 11 10 11',
  shield: 'M12 2 3 6v5q0 7 9 11 9-4 9-11V6Z M7 12l4 4 6-7',
  spark: 'M12 1q1 10 11 11-10 1-11 11Q11 13 1 12 11 11 12 1Z',
  star: 'm12 2 3.1 6.4 7 .9-5.1 5 1.3 7-6.3-3.4-6.3 3.4 1.3-7-5.1-5 7-.9Z',
  sun: 'M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5 M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0Z',
  sword: 'm4 20 5-5m-4-3 7 7m-5-5L16 4l5-1-1 5-10 9',
  target: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0ZM18 12a6 6 0 1 1-12 0 6 6 0 1 1 12 0ZM12 12h.1',
  trophy: 'M6 3h12v6q0 7-6 7T6 9ZM6 5H2q0 7 5 7m11-7h4q0 7-5 7m-5 4v5m-5 0h10',
}
const marks: Record<string, keyof typeof symbols> = {
  first_blood: 'bolt', ac_10: 'sword', ac_50: 'book', combo_5: 'fire', combo_10: 'bolt', combo_20: 'spark',
  diff_5: 'peak', diff_8: 'flag', diff_10: 'crown', all_diff: 'galaxy', streak_7: 'plant', streak_30: 'calendar',
  nightowl: 'moon', earlybird: 'sun', daily_1: 'calendar', daily_7: 'history', perfect_1: 'target',
  perfect_10: 'arrow', revenge_1: 'sword', revenge_10: 'shield', challenge_1: 'clock', challenge_10: 'trophy',
}
const number = computed(() => ['ac_100', 'ac_500'].includes(props.badge.code) ? props.badge.code.slice(3) : '')
const icon = computed(() => symbols[marks[props.badge.code]] ?? symbols.star)
const stars = computed(() => ['bronze', 'silver', 'gold', 'color'].indexOf(props.badge.tier) + 1)
</script>

<template>
  <svg viewBox="0 0 100 100" aria-hidden="true" class="medal" :class="tier" stroke-linejoin="round" stroke-linecap="round">
    <defs>
      <linearGradient :id="id + 'rim'" x2="1" y2="1">
        <stop v-for="(c, i) in colors.rim" :key="i" :offset="i / 6" :stop-color="c" />
      </linearGradient>
      <radialGradient :id="id + 'face'" cx=".44" cy=".23" r=".87">
        <stop v-for="(c, i) in colors.face" :key="i" :offset="i / 2" :stop-color="c" />
      </radialGradient>
      <linearGradient :id="id + 'ink'" x2="1" y2="1">
        <stop v-for="(c, i) in colors.ink" :key="i" :offset="i / 2" :stop-color="c" />
      </linearGradient>
    </defs>
    <path :d="hexagon" :fill="colors.edge" />
    <path :d="hexagon" transform="translate(0 -2)" :fill="'url(#' + id + 'rim)'" :stroke="colors.hi" stroke-width="1.25" />
    <path :d="hexagon" transform="translate(6 6) scale(.88)" :fill="colors.edge" />
    <path :d="hexagon" transform="translate(9 9) scale(.82)" :fill="'url(#' + id + 'face)'" :stroke="colors.hi" stroke-width="1.4" />
    <path :d="hexagon" transform="translate(13 13) scale(.74)" fill="none" :stroke="colors.mid" stroke-width="1.35" opacity=".78" />
    <path v-for="i in 12" :key="i" :transform="'rotate(' + i * 30 + ' 50 50)'" d="M47 22 50 13 53 22 50 48Z" :fill="colors.hi" opacity=".16" />
    <g v-for="i in 6" :key="i" :transform="'rotate(' + i * 60 + ' 50 50)'">
      <circle cx="50" cy="9.3" r="2.75" :fill="colors.edge" />
      <circle cx="50" cy="8.7" r="2.1" :fill="colors.hi" />
    </g>
    <path v-for="i in stars" :key="i" :d="glint" :transform="'translate(' + (50 + (i - (stars + 1) / 2) * 8) + ' 77) scale(.33)'" :fill="colors.hi" />
    <g v-if="number" :stroke="colors.edge" fill="none" stroke-width="2.6">
      <path :d="symbols.sword" transform="translate(19 19) scale(2.58)" />
      <path :d="symbols.sword" transform="translate(81 19) scale(-2.58 2.58)" />
      <text x="50" y="59" :fill="colors.hi" stroke-width="4.5" paint-order="stroke" font-size="28" font-weight="800" text-anchor="middle" font-family="Arial">{{ number }}</text>
    </g>
    <g v-else>
      <path :d="icon" transform="translate(27.5 28.5) scale(1.875)" :fill="colors.edge" :stroke="colors.edge" stroke-width="3.5" />
      <path :d="icon" transform="translate(27.5 25.5) scale(1.875)" :fill="'url(#' + id + 'ink)'" :stroke="colors.hi" stroke-width="1.55" />
    </g>
    <path d="M13 42V28L47 8Q53 6 85 27 59 21 13 52Z" fill="white" opacity=".18" />
    <g v-if="tier === 'gold' || tier === 'color'" fill="white">
      <path :d="glint" transform="translate(82 23) scale(.8)" />
      <path :d="glint" transform="translate(16 65) scale(.5)" />
      <path :d="glint" transform="translate(70 84) scale(.4)" :fill="colors.accent" />
    </g>
  </svg>
</template>

<style scoped>
.medal {
  display: block;
  width: 100%;
  aspect-ratio: 1;
  overflow: visible;
  filter: drop-shadow(0 2px 3px color-mix(in srgb, var(--soj-heading) 24%, transparent));
}
.locked { filter: grayscale(.65); opacity: .62; }
.gold { filter: drop-shadow(0 2px 5px color-mix(in srgb, var(--soj-warning) 36%, transparent)); }
.color { filter: drop-shadow(0 2px 5px color-mix(in srgb, var(--soj-d6) 44%, transparent)); }
</style>
