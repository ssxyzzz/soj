<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, Crosshair, Maximize, Minimize, Minus, Orbit, Plus, Search, Sparkle, Star } from 'lucide-vue-next'

import { useImmersiveMode } from '@/composables/useImmersiveMode'
import { useListener } from '@/composables/useWindowListener'
import type { StarProgress, TagNode } from '@/types'
import StarBody from './StarBody.vue'
import StarProblems from './StarProblems.vue'
import { buildStars, clamp, constellation, gleams, percent, stages, type StarNode } from './stars'
import { useStarCamera } from './useStarCamera'

const props = defineProps<{ uid: number; tree: TagNode[]; progress: StarProgress[] }>()
const galaxy = computed(() => buildStars(props.tree, props.progress))
const parentId = ref(0)
const selected = ref<number>()
const current = computed(() => galaxy.value.nodes.get(parentId.value) ?? galaxy.value.root)
const leaf = computed(() => selected.value == null ? undefined : galaxy.value.nodes.get(selected.value))
const trail = (n: StarNode) => n.path.map(id => galaxy.value.nodes.get(id)!)
const crumbs = computed(() => [...trail(current.value), current.value])
const back = computed(() => crumbs.value.at(-2))
const details = ref<HTMLElement>()
const { focused, toggle } = useImmersiveMode()
onUnmounted(() => { focused.value = false })
const { stage, width, height, scale, transform, dragging, reset, zoom, wheel, down, move, up, preventDragClick } = useStarCamera()

// 分支过密时分页，同一层的所有节点仍可通过搜索直达。
const page = ref(0)
const capacity = computed(() => {
  if (!current.value.id && current.value.children.length === 10) return 10
  if (width.value < 390 || height.value < 380) return 8
  return width.value < 596 ? 14 : 24
})
const pages = computed(() => Math.ceil(current.value.children.length / capacity.value))
const shown = computed(() => current.value.children.slice(page.value * capacity.value, (page.value + 1) * capacity.value))
const layout = computed(() => constellation(current.value, shown.value, width.value, height.value))
watch([width, capacity], () => {
  const index = current.value.children.findIndex(n => n.id === selected.value)
  page.value = Math.floor(Math.max(0, index) / capacity.value)
})

const query = ref('')
const search = ref<HTMLInputElement>()
const results = ref<HTMLElement>()
const choice = ref(0)
const fold = (s: string) => s.toLowerCase().replace(/[\s_-]/g, '')
const aliases: Record<string, string> = {
  动态规划: 'dp', 二分查找: '二分搜索', 线段树: 'segmenttree', 最短路: 'shortestpath',
  辗转相除法: 'gcd', 质数与合数: '素数', 朴素Dijkstra: '迪杰斯特拉', 堆优化Dijkstra: '迪杰斯特拉',
}
const matches = computed(() => {
  const q = fold(query.value)
  if (!q) return []
  const score = (n: StarNode) => fold(n.name) === q ? 0 : fold(n.name).startsWith(q) ? 1 : 2
  return [...galaxy.value.nodes.values()].filter(n => n.id && (fold(n.name).includes(q) || fold(aliases[n.name] ?? '').includes(q)))
    .sort((a, b) => score(a) - score(b) || a.path.length - b.path.length).slice(0, 36)
})
watch(query, () => { choice.value = 0 })
async function searchKey(event: KeyboardEvent) {
  if (event.isComposing || !matches.value.length) return
  if (event.key === 'Enter') {
    event.preventDefault()
    navigate(matches.value[choice.value])
  } else if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
    event.preventDefault()
    const len = matches.value.length
    choice.value = (choice.value + (event.key === 'ArrowUp' ? -1 : 1) + len) % len
    await nextTick()
    results.value?.querySelector('.chosen')?.scrollIntoView({ block: 'nearest' })
  }
}

const tip = ref<{ node: StarNode; left: number; top: number }>()
function hint(event: MouseEvent | FocusEvent, node: StarNode) {
  if (!stage.value || node.id === current.value.id || query.value || dragging.value || width.value < 390) return
  const button = event.currentTarget as HTMLElement
  if (event.type === 'focus' && !button.matches(':focus-visible')) return
  const box = button.getBoundingClientRect()
  const area = stage.value.getBoundingClientRect()
  const right = box.right - area.left + 12
  tip.value = {
    node, left: clamp(right + 230 < width.value ? right : box.left - area.left - 242, 6, width.value - 236),
    top: clamp(box.top + box.height / 2 - area.top - 78, 4, height.value - 170),
  }
}
function leaveSearch(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) clear()
}
function clear() {
  query.value = ''
  tip.value = undefined
}

async function navigate(n: StarNode) {
  const fromSearch = !!query.value
  clear()
  search.value?.blur()
  const parent = n.children.length ? n : galaxy.value.nodes.get(n.path.at(-1)!)!
  const changed = current.value.id !== parent.id
  const index = parent.children.findIndex(child => child.id === (n === parent ? current.value.id : n.id))
  if (changed || fromSearch) reset()
  parentId.value = parent.id
  page.value = Math.floor(Math.max(index, 0) / capacity.value)
  selected.value = n === parent ? undefined : n.id
  await nextTick()
  if (leaf.value && !focused.value && details.value) {
    const top = details.value.getBoundingClientRect().top
    if (top > window.innerHeight - 240) window.scrollBy({ top: Math.min(top - 84, top + 360 - window.innerHeight) })
  }
}
function activate(n: StarNode) {
  if (n.id === current.value.id) {
    if (back.value) navigate(back.value)
    else reset()
  } else if (selected.value === n.id) selected.value = undefined
  else navigate(n)
}

function changePage(delta: number) {
  page.value += delta
  selected.value = undefined
  clear()
  reset()
}
useListener<KeyboardEvent>(window, 'keydown', e => {
  if (e.isComposing || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey) return
  if (!(e.target instanceof Element) || e.target.closest('[role="dialog"]')) return
  if (e.key === 'Escape') {
    if (query.value || document.activeElement === search.value) { clear(); search.value?.blur() }
    else if (selected.value != null) selected.value = undefined
    else if (focused.value) return
    else if (back.value) navigate(back.value)
    else return
    e.stopPropagation()
  } else if (e.key === '/' && !e.target.closest('input, textarea, [contenteditable]')) {
    e.preventDefault()
    search.value?.focus()
  }
}, { capture: true })
</script>

<template>
  <div class="knowledge" :class="{ expanded: focused }">
    <section class="sky" aria-label="知识星图">
      <div class="backdrop" aria-hidden="true">
        <div class="stars">
          <i
            v-for="i in 46" :key="i" :style="{
              left: (i * 61.807 % 100) + '%', top: (i * i * 23.2 % 99) + '%',
              animationDuration: (3 + i % 6) + 's', animationDelay: -(i % 8) + 's',
            }"
          />
        </div>
      </div>

      <header class="spacebar">
        <nav class="crumbs" aria-label="星系导航">
          <template v-for="(node, i) in crumbs" :key="node.id">
            <ChevronRight v-if="i" :size="14" />
            <span v-if="node.id === current.id" aria-current="page"><Orbit v-if="!i" :size="21" />{{ node.name }}</span>
            <button v-else type="button" @click="navigate(node)"><Orbit v-if="!i" :size="18" />{{ node.name }}</button>
          </template>
        </nav>
        <div class="tools">
          <div class="searchbox" @focusout="leaveSearch">
            <Search :size="16" />
            <input
              ref="search" v-model="query" type="search" aria-label="搜索知识点" placeholder="搜索知识点"
              maxlength="64" autocomplete="off" spellcheck="false" @keydown="searchKey"
            >
            <kbd v-if="!query">/</kbd>
            <div v-if="query.trim()" ref="results" class="results">
              <button
                v-for="(n, i) in matches" :key="n.id" type="button" :class="{ chosen: i === choice }"
                @mousedown.prevent @click="navigate(n)"
              >
                <Star :size="15" :fill="n.lit ? 'currentColor' : 'none'" />
                <span>{{ n.name }}<small>{{ trail(n).slice(1).map(p => p.name).join(' › ') }}</small></span>
                <ChevronRight :size="14" />
              </button>
              <span v-if="!matches.length">没有匹配的知识点</span>
            </div>
          </div>
          <div class="zoom">
            <button type="button" aria-label="缩小" :disabled="scale <= .68" @click="zoom(scale / 1.2)"><Minus :size="15" /></button>
            <span class="mono">{{ Math.round(scale * 100) }}%</span>
            <button type="button" aria-label="放大" :disabled="scale >= 2.5" @click="zoom(scale * 1.2)"><Plus :size="15" /></button>
          </div>
          <button type="button" class="tool" aria-label="恢复视角" title="恢复视角" @click="reset"><Crosshair :size="16" /></button>
          <button type="button" class="tool" :aria-label="focused ? '退出全屏' : '全屏探索'" :title="focused ? '退出全屏' : '全屏探索'" @click="clear(); toggle()">
            <Minimize v-if="focused" :size="16" /><Maximize v-else :size="16" />
          </button>
        </div>
      </header>

      <div
        ref="stage" class="stage" :class="{ dragging }" @wheel.prevent="clear(); wheel($event)"
        @pointerdown="clear(); down($event)" @pointermove="move" @pointerup="up" @pointercancel="up"
        @lostpointercapture="up" @click.capture="preventDragClick"
      >
        <div v-if="width > 1" :key="current.id" class="plane" :style="{ transform }">
          <svg class="orbits" width="100%" height="100%" fill="none" aria-hidden="true">
            <line
              v-for="s in layout.spots" :key="s.node.id" :x1="layout.cx" :y1="layout.cy" :x2="s.x" :y2="s.y"
              :stroke="current.id && s.node.solved ? s.node.hue : 'var(--aqua)'"
              :stroke-dasharray="current.id && s.node.solved ? undefined : '3 5'"
              :opacity="current.id ? .34 : .16" :stroke-width="current.id ? 1.1 : .65"
            />
            <g v-for="(ring, i) in layout.rings" :key="i" :transform="'translate(' + layout.cx + ' ' + layout.cy + ')'" stroke="var(--orbit)">
              <ellipse :rx="ring.rx" :ry="ring.ry" opacity=".4" />
              <template v-if="!current.id">
                <ellipse :rx="ring.rx + 6" :ry="ring.ry + 5" opacity=".24" stroke-dasharray="2 7" stroke-width=".6" />
                <ellipse :rx="ring.rx" :ry="ring.ry" pathLength="100" stroke-dasharray="7 26.33" stroke-width="1.6" opacity=".65" />
                <circle v-for="k in 3" :key="k" :cx="ring.rx * Math.cos(k * 2.15 + i)" :cy="ring.ry * Math.sin(k * 2.15 + i)" r="1.8" fill="white" />
              </template>
            </g>
          </svg>
          <StarBody
            v-for="s in layout.spots" :key="s.node.id" :spot="s" :core="s.node.id === current.id" :back="back?.name ?? ''"
            :selected="selected === s.node.id" @click="activate(s.node)"
            @mouseenter="hint($event, s.node)" @focus="hint($event, s.node)" @mouseleave="tip = undefined" @blur="tip = undefined"
          />
        </div>
        <div v-if="tip && !dragging" class="hint" :style="{ left: tip.left + 'px', top: tip.top + 'px', '--tone': tip.node.hue }">
          <strong>{{ tip.node.name }}<b>{{ percent(tip.node) }}%</b></strong>
          <span class="track"><i :style="{ width: percent(tip.node) + '%' }" /></span>
          <template v-if="tip.node.children.length">
            <span>已解决题目 <b>{{ tip.node.solved }} 题</b></span>
            <span>已点亮知识点 <b>{{ tip.node.lit }} / {{ tip.node.leaves }}</b></span>
            <span>已掌握知识点 <b>{{ tip.node.mastered }} / {{ tip.node.leaves }}</b></span>
          </template>
          <template v-else>
            <span>学习阶段 <b>{{ stages[tip.node.stage] }}</b></span>
            <span>已解决题目 <b>{{ tip.node.solved }} / {{ tip.node.total }}</b></span>
          </template>
          <footer>{{ tip.node.children.length ? '点击进入探索' : '点击查看题目' }}　›</footer>
        </div>
      </div>

      <footer class="spacefoot">
        <div v-if="current.id" class="legend">
          <span v-for="(label, i) in stages" :key="label">
            <Star :size="13" :color="gleams[i]" :fill="i ? gleams[i] : 'none'" />{{ label }}
          </span>
        </div>
        <div class="summary" title="同一知识点通过 3 题点亮，6 题熟练，10 题掌握">
          <span><Sparkle :size="15" color="var(--aqua)" fill="var(--aqua)" />已点亮 <b>{{ current.lit }}</b> / {{ current.leaves }}</span>
          <span><Star :size="14" color="var(--gold)" fill="var(--gold)" />已掌握 <b>{{ current.mastered }}</b></span>
        </div>
        <div v-if="pages > 1" class="turn">
          <button type="button" :disabled="!page" aria-label="上一组" @click="changePage(-1)"><ChevronLeft :size="16" /></button>
          {{ page + 1 }} / {{ pages }}
          <button type="button" :disabled="page + 1 === pages" aria-label="下一组" @click="changePage(1)"><ChevronRight :size="16" /></button>
        </div>
        <span v-else-if="!current.id" class="gestures">拖动平移 · 滚轮缩放</span>
      </footer>
    </section>
    <div v-if="leaf" ref="details" class="detail-wrap">
      <StarProblems :key="leaf.id" :uid="uid" :node="leaf" @close="selected = undefined" />
    </div>
  </div>
</template>

<style scoped>
.knowledge { container: sky / inline-size; }
.expanded {
  position: fixed;
  inset: 0;
  isolation: isolate;
  z-index: 60;
  overscroll-behavior: contain;
}
.sky {
  /* stylelint-disable color-no-hex -- 星空画布及其玻璃控件使用同一套夜空材质，三主题保持对比度。 */
  --space: #091534;
  --orbit: #8dc7ff;
  --aqua: #82dfff;
  --gold: #ffce63;
  --muted: #bbceea;
  --rim: #afcfff32;
  --glass: #20325c99;
  --popup: #0d1e3bf5;
  /* stylelint-enable color-no-hex */
  position: relative;
  isolation: isolate;
  overflow: hidden;
  height: clamp(588px, 67cqw, 698px);
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: auto minmax(0, 1fr) auto;
  border-radius: var(--soj-radius-card);
  background: var(--space);
  color: var(--soj-white);
  box-shadow: var(--soj-shadow-card);
  user-select: none;
}
.expanded .sky { height: 100dvh; border-radius: 0; }
.expanded .detail-wrap {
  position: absolute;
  z-index: 4;
  inset: 0 0 0 auto;
  width: min(480px, 94%);
  overflow-y: auto;
  background: var(--soj-card);
  box-shadow: var(--soj-shadow-card-hover);
  border-radius: var(--soj-radius-card) 0 0 var(--soj-radius-card);
}
.expanded .star-details { border: none; margin: 0; box-shadow: none; }
.backdrop { position: absolute; z-index: -1; inset: 0; overflow: clip; }
.backdrop::before, .stars {
  content: '';
  position: absolute;
  z-index: -1;
  inset: -3%;
  background: center / 100% 100% no-repeat url('./art/nebula.webp');
  pointer-events: none;
}
.stars { background-image: url('./art/dust.webp'); }
.stars i {
  position: absolute;
  width: 2px;
  height: 2px;
  background: var(--soj-white);
  border-radius: 50%;
  box-shadow: 0 0 7px var(--aqua);
}
.stars i:nth-child(6n) { width: 3px; height: 3px; }
.stars i:nth-child(6n)::before, .stars i:nth-child(6n)::after {
  content: '';
  position: absolute;
  inset: -3px 1px;
  background: linear-gradient(transparent, var(--soj-white), transparent);
}
.stars i:nth-child(6n)::after { transform: rotate(90deg); }
.sky button {
  font: inherit;
  color: inherit;
  cursor: pointer;
  padding: 0;
  background: none;
  border: none;
}
.sky button:disabled { opacity: .48; cursor: default; }
.spacebar, .crumbs, .crumbs > *, .tools, .searchbox, .results button, .zoom, .spacefoot, .spacefoot div, .spacefoot span {
  display: flex;
  align-items: center;
}
.spacebar, .spacefoot {
  z-index: 2;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--soj-sp-10);
  padding: var(--soj-sp-16) var(--soj-sp-20);
  font-size: var(--soj-fs-13);
  color: var(--muted);
  background: linear-gradient(color-mix(in srgb, var(--space) 62%, transparent), transparent);
}
.spacebar { z-index: 3; }
.crumbs { gap: var(--soj-sp-4); flex: 1 1 120px; min-width: 0; flex-wrap: wrap; }
.crumbs > * { gap: var(--soj-sp-6); overflow-wrap: anywhere; }
.crumbs button, .crumbs span { min-height: 32px; }
.crumbs button:hover, .crumbs span { color: var(--soj-white); }
.crumbs span { font-size: var(--soj-fs-14); font-weight: var(--soj-fw-bold); }
.crumbs span:first-child { gap: var(--soj-sp-10); font-size: var(--soj-fs-16); }
.crumbs svg { flex: none; color: var(--aqua); }
.tools { gap: var(--soj-sp-8); max-width: 100%; }
.searchbox, .tools .tool, .zoom {
  box-sizing: border-box;
  border-radius: 10px;
  border: 1px solid var(--rim);
  background: var(--glass);
  backdrop-filter: blur(12px);
  height: 34px;
  color: color-mix(in srgb, var(--muted), var(--soj-white));
}
.searchbox {
  position: relative;
  width: clamp(155px, 23cqw, 216px);
  padding: 0 var(--soj-sp-8);
  gap: var(--soj-sp-6);
  z-index: 1;
  color: var(--muted);
}
.searchbox:focus-within { border-color: var(--aqua); }
.searchbox input {
  outline: none;
  background: none;
  border: none;
  padding: 0;
  min-width: 0;
  flex: 1;
  font: inherit;
  color: var(--soj-white);
  color-scheme: dark;
}
.searchbox input::placeholder { color: var(--muted); }
kbd { border: 1px solid var(--rim); border-radius: 4px; padding: 0 var(--soj-sp-4); font-size: var(--soj-fs-12); }
.results {
  position: absolute;
  top: calc(100% + 6px);
  left: 0;
  width: min(305px, 89cqw);
  max-height: min(325px, 50dvh);
  overflow-y: auto;
  overscroll-behavior: contain;
  background: var(--popup);
  border-radius: var(--el-border-radius-base);
  border: 1px solid var(--rim);
  padding: var(--soj-sp-6);
  box-sizing: border-box;
}
.results button { width: 100%; text-align: left; gap: var(--soj-sp-8); padding: var(--soj-sp-8); border-radius: 8px; color: var(--soj-white); }
.results span { display: block; flex: 1; overflow-wrap: anywhere; }
.results small { display: block; font-size: var(--soj-fs-12); color: var(--muted); margin-top: var(--soj-sp-2); }
.results > span { padding: var(--soj-sp-12); text-align: center; }
.results svg { color: var(--aqua); }
.tools > button, .zoom button, .turn button { display: grid; place-items: center; height: 32px; width: 32px; border-radius: 9px; }
.tools .tool { flex: none; width: 34px; height: 34px; }
.zoom span { text-align: center; min-width: 38px; font-size: var(--soj-fs-12); }
.tools button:not(:disabled):hover, .results button.chosen, .turn button:hover { background: color-mix(in srgb, var(--orbit) 22%, var(--space)); color: var(--soj-white); }
.stage { position: relative; overflow: clip; touch-action: none; cursor: grab; }
.stage.dragging { cursor: grabbing; }
.plane { position: absolute; inset: 0; transform-origin: 0 0; }
.orbits { position: absolute; inset: 0; pointer-events: none; overflow: visible; }
.hint {
  position: absolute;
  pointer-events: none;
  box-sizing: border-box;
  padding: var(--soj-sp-14);
  width: 230px;
  font-size: var(--soj-fs-13);
  line-height: 1.6;
  border-radius: 14px;
  border: 1px solid color-mix(in srgb, var(--tone) 45%, transparent);
  background: var(--popup);
  color: var(--muted);
  box-shadow: var(--soj-shadow-card-hover);
}
.hint strong, .hint span { display: flex; justify-content: space-between; gap: var(--soj-sp-6); overflow-wrap: anywhere; }
.hint strong { font-size: var(--soj-fs-16); color: var(--soj-white); }
.hint b { flex: none; color: var(--soj-white); }
.hint strong b, .hint footer { color: var(--tone); }
.hint .track { height: 5px; background: var(--rim); border-radius: 5px; margin: var(--soj-sp-6) 0 var(--soj-sp-10); }
.track i { border-radius: inherit; background: var(--tone); }
.hint footer { padding-top: var(--soj-sp-6); margin-top: var(--soj-sp-8); border-top: 1px solid var(--rim); font-size: var(--soj-fs-12); text-align: center; }
.spacefoot {
  font-size: var(--soj-fs-12);
  font-variant-numeric: tabular-nums;
  background: linear-gradient(transparent, color-mix(in srgb, var(--space) 52%, transparent));
}
.spacefoot div { gap: var(--soj-sp-14); flex-wrap: wrap; }
.spacefoot span { gap: var(--soj-sp-4); }
.spacefoot b { color: var(--soj-white); font-weight: var(--soj-fw-emphasis); }
.spacefoot .turn { gap: var(--soj-sp-4); }
@container sky (max-width: 595px) {
  .sky { height: clamp(620px, 125cqw, 695px); }
  .stars, .backdrop::before { background-size: cover; }
  .spacebar, .spacefoot { padding: var(--soj-sp-10) var(--soj-sp-12); gap: var(--soj-sp-6); }
  .crumbs { flex-basis: 100%; }
  .crumbs span:first-child { font-size: var(--soj-fs-14); }
  .tools { width: 100%; gap: var(--soj-sp-4); }
  .searchbox { flex: 1; width: auto; min-width: 0; }
  .spacefoot div { gap: var(--soj-sp-6); }
  .spacefoot .gestures { display: none; }
  .spacefoot .legend { width: 100%; justify-content: space-between; }
  .spacefoot .legend span { gap: var(--soj-sp-2); }
  .zoom button { width: 26px; }
  kbd { display: none; }
}
@container sky (max-width: 345px) {
  .tools .zoom span { display: none; }
  .tools .zoom button { width: 24px; }
  .searchbox { gap: var(--soj-sp-4); padding-inline: var(--soj-sp-4); }
  .spacefoot, .spacebar { padding-inline: var(--soj-sp-8); }
  .spacefoot .summary { gap: var(--soj-sp-4); }
}
@media (max-height: 495px) {
  .expanded .spacebar, .expanded .spacefoot { padding-block: var(--soj-sp-4); }
  .expanded .spacefoot .legend { display: none; }
}
@media (prefers-reduced-motion: no-preference) {
  .backdrop::before { animation: float 83s ease-in-out infinite alternate; }
  .stars i { animation-name: blink; animation-iteration-count: infinite; }
  .plane { animation: enter .3s ease-out; }
}
@keyframes blink { 0%, 100% { opacity: .16; transform: scale(.66); } 44% { opacity: 1; transform: scale(1.25); } }
@keyframes float { from { transform: translate(-1.6%, -2%) scale(1.04); } to { transform: translate(2%, 2%) scale(1.06); } }
@keyframes enter { from { opacity: .18; } to { opacity: 1; } }
</style>
