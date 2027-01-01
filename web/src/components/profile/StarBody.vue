<script setup lang="ts">
import { computed } from 'vue'
import { Star } from 'lucide-vue-next'
import { gleams, percent, stages, type Spot } from './stars'

const props = defineProps<{ spot: Spot; core: boolean; selected: boolean; back: string }>()
const n = computed(() => props.spot.node)
const planet = computed(() => n.value.path.length === 1)
const branch = computed(() => !!n.value.children.length)
const pct = computed(() => percent(n.value))
const color = computed(() => planet.value || branch.value ? n.value.hue : gleams[n.value.stage])
const label = computed(() => {
  if (props.core) return n.value.id ? '返回 ' + props.back : '恢复星图视角'
  const state = branch.value ? '探索进度 ' + pct.value + '%' : stages[n.value.stage] + '，已解决 ' + n.value.solved + ' 题'
  return n.value.name + '，' + state
})
</script>

<template>
  <button
    type="button" class="star-body" :aria-label="label"
    :class="{ planet, core, selected, master: pct === 100 && planet }"
    :style="{
      left: spot.x + 'px', top: spot.y + 'px', '--size': spot.size + 'px', '--label': spot.label + 'px',
      '--hue': color, '--strength': n.id === 0 ? .95 : planet ? .27 + pct * .005 : .32,
    }"
  >
    <span class="orb">
      <i v-if="!n.id || n.solved || branch" class="glow" />
      <i v-if="planet && pct >= 75" class="satellite" />
      <img
        v-if="n.image" :src="n.image" alt="" draggable="false"
        :class="{ dimmed: n.id && !n.solved && !pct }"
      >
      <svg v-else-if="branch" viewBox="0 0 64 64" aria-hidden="true">
        <circle cx="32" cy="32" r="25" fill="var(--space)" :stroke="color" stroke-opacity=".45" />
        <circle cx="32" cy="32" r="24" fill="none" :stroke="color" stroke-width="2" transform="rotate(-90 32 32)" pathLength="100" :stroke-dasharray="pct + ' 100'" />
        <path d="M32 13Q33 31 50 32Q33 33 32 51Q31 33 14 32Q31 31 32 13" :fill="color" />
        <circle cx="32" cy="32" r="3" fill="white" />
      </svg>
      <Star v-else class="star" :stroke-width="1.25" :fill="n.stage > 1 ? color : 'var(--space)'" />
    </span>
    <span v-if="n.id" class="nameplate">
      <span>{{ n.name }}</span>
      <small v-if="branch" class="mono">{{ planet && pct === 100 ? '★ ' : '' }}{{ pct }}%</small>
      <small v-else>{{ n.solved }} 题</small>
    </span>
  </button>
</template>

<style scoped>
.star-body {
  position: absolute;
  width: max(44px, var(--size));
  height: max(44px, var(--size));
  display: grid;
  place-content: center;
  transform: translate(-50%, -50%);
  background: none;
  border: 0;
  padding: 0;
  color: var(--soj-white);
  font: inherit;
  border-radius: 50%;
  cursor: pointer;
  outline-offset: 4px;
  touch-action: none;
}
.orb {
  display: grid;
  place-items: center;
  position: relative;
  isolation: isolate;
  width: var(--size);
  height: var(--size);
  color: var(--hue);
  transition: transform .24s cubic-bezier(.2, .7, .32, 1.3);
  pointer-events: none;
}
.orb img, .orb svg { position: absolute; width: 100%; height: 100%; }
.planet img { width: 150%; height: 150%; }
.dimmed { filter: saturate(.64) brightness(.86); }
.orb .star { width: 76%; height: 76%; filter: drop-shadow(0 0 4px var(--hue)); }
.glow {
  position: absolute;
  z-index: -1;
  inset: -45%;
  background: radial-gradient(closest-side, var(--hue), transparent);
  opacity: var(--strength);
}
.satellite, .orb::after { position: absolute; inset: -10%; border-radius: 50%; }
.satellite { animation: orbit 18s linear infinite; }
.satellite::before, .satellite::after {
  content: '';
  position: absolute;
  width: 4px;
  height: 4px;
  background: var(--soj-white);
  border-radius: 50%;
  box-shadow: 0 0 7px 2px var(--hue);
  left: 12%;
  top: 15%;
}
.satellite::after { left: 92%; top: 70%; width: 2px; height: 2px; }
.master .orb::after, .star-body:is(:hover, :focus-visible, .selected) .orb::after {
  content: '';
  border: 1px solid color-mix(in srgb, var(--hue) 60%, transparent);
  box-shadow: 0 0 12px color-mix(in srgb, var(--hue) 42%, transparent);
}
.star-body:is(:hover, :focus-visible, .selected) .orb { transform: scale(1.105); }
.star-body:is(:hover, :focus-visible, .selected) .orb::after { border-color: var(--soj-white); }
.nameplate {
  position: absolute;
  top: calc(50% + var(--size) / 2 + 1px);
  left: 50%;
  width: var(--label);
  transform: translateX(-50%);
  display: grid;
  justify-items: center;
  gap: var(--soj-sp-2);
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-emphasis);
  line-height: 1.25;
  text-shadow: 0 1px 5px var(--space), 0 0 9px var(--space);
}
.nameplate > span {
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  text-wrap: balance;
}
.planet .nameplate { top: calc(50% + var(--size) / 2 + 6px); font-size: var(--soj-fs-14); }
small { color: var(--hue); font-size: var(--soj-fs-12); font-weight: var(--soj-fw-emphasis); }
.master small { color: var(--gold); }
.selected .nameplate { color: var(--aqua); }
@keyframes orbit { to { transform: rotate(360deg); } }
@keyframes breathe { 50% { transform: scale(1.13); } }
@container sky (max-width: 595px) {
  .nameplate, .planet .nameplate { font-size: var(--soj-fs-12); }
  .planet .nameplate { top: calc(50% + var(--size) / 2 + 4px); }
}
@media (prefers-reduced-motion: no-preference) { .core .glow, .planet .glow { animation: breathe 5.6s ease-in-out infinite; } }
@media (prefers-reduced-motion: reduce) { .satellite { animation: none; } .orb { transition: none; } }
</style>
