<script setup lang="ts">
import { computed, ref } from 'vue'
import { Medal, Pin } from 'lucide-vue-next'
import type { Achievement } from '@/types'
import AchievementMedal from './AchievementMedal.vue'
import { series } from './achievements'

const props = defineProps<{ items: Achievement[]; unlocked: number; badges: Achievement[] }>()
defineEmits<{ inspect: [badge: Achievement] }>()
const wall = ref<HTMLElement>()
const groups = computed(() => {
  const remaining = new Map(props.items.map(item => [item.code, item]))
  const sections = series.map(({ title, codes }) => ({
    title,
    list: codes.flatMap(code => {
      const badge = remaining.get(code)
      remaining.delete(code)
      return badge ?? []
    }),
  }))
  if (remaining.size) sections.push({ title: '其他成就', list: [...remaining.values()] })
  return sections.filter(s => s.list.length)
})

function locate(event: Event) {
  const select = event.target as HTMLSelectElement
  const section = wall.value?.querySelectorAll('section')[Number(select.value)]
  section?.focus({ preventScroll: true })
  section?.scrollIntoView({ block: 'start' })
  select.value = ''
}
</script>

<template>
  <div ref="wall" class="wall">
    <div class="wall-head">
      <h2><Medal :size="19" />成就墙 <span>{{ unlocked }} / {{ items.length }}</span></h2>
      <select aria-label="定位成就系列" @change="locate">
        <option value="" disabled selected>快速定位系列</option>
        <option v-for="(g, i) in groups" :key="g.title" :value="i">{{ g.title }}</option>
      </select>
    </div>
    <div class="meter" role="progressbar" :aria-valuemax="items.length" :aria-valuenow="unlocked" aria-label="解锁进度">
      <i :style="{ width: 100 * unlocked / items.length + '%' }" />
    </div>
    <section v-for="g in groups" :key="g.title" tabindex="-1" :aria-label="g.title">
      <h3>{{ g.title }} <span>{{ g.list.filter(a => a.unlocked_at).length }} / {{ g.list.length }}</span></h3>
      <div class="tiles">
        <button
          v-for="badge in g.list" :key="badge.code" type="button" :class="{ locked: !badge.unlocked_at }"
          :title="badge.desc" :aria-label="badge.name + (badge.unlocked_at ? '，已解锁' : '，未解锁')"
          @click="$emit('inspect', badge)"
        >
          <span class="art">
            <AchievementMedal :badge="badge" />
            <span v-if="badges.some(a => a.code === badge.code)" class="pinned" title="佩戴中"><Pin :size="13" /></span>
          </span>
          {{ badge.name }}
        </button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.wall-head, h2, h3 { display: flex; align-items: center; gap: var(--soj-sp-8); }
.wall-head { justify-content: space-between; flex-wrap: wrap; }
h2, h3 { color: var(--soj-heading); margin: 0; font-size: var(--soj-fs-16); }
h2 svg { color: var(--soj-blue); }
h2 span, h3 span { font-size: var(--soj-fs-12); font-weight: var(--soj-fw-emphasis); font-variant-numeric: tabular-nums; }
h2 span {
  padding: var(--soj-sp-4) var(--soj-sp-8);
  border-radius: var(--soj-sp-8);
  color: var(--soj-blue);
  background: var(--soj-blue-soft);
}
select {
  border: 1px solid var(--soj-line);
  border-radius: var(--soj-radius-pill);
  font: inherit;
  font-size: var(--soj-fs-13);
  color: var(--soj-heading);
  background: var(--soj-surface-2);
  padding: var(--soj-sp-8) var(--soj-sp-12);
  cursor: pointer;
}
.meter {
  margin-top: var(--soj-sp-16);
  border-radius: var(--soj-radius-pill);
  height: 7px;
  background: var(--soj-line-2);
}
.meter i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: linear-gradient(90deg, var(--soj-brand-a), var(--soj-blue));
}
section { margin-top: var(--soj-sp-24); scroll-margin-top: var(--soj-sticky-top); outline: none; }
h3 {
  padding-bottom: var(--soj-sp-10);
  font-size: var(--soj-fs-14);
  justify-content: space-between;
  border-bottom: 1px solid var(--soj-line);
}
h3 span { color: var(--soj-ink-3); }
.tiles {
  display: grid;
  grid-template-columns: repeat(8, minmax(0, 1fr));
  margin-top: var(--soj-sp-12);
  gap: var(--soj-sp-4);
}
button {
  display: flex;
  align-items: center;
  flex-direction: column;
  gap: var(--soj-sp-6);
  font: inherit;
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-emphasis);
  border: 0;
  border-radius: var(--el-border-radius-base);
  color: var(--soj-heading);
  background: transparent;
  cursor: pointer;
  padding: var(--soj-sp-8) var(--soj-sp-2);
  overflow-wrap: anywhere;
}
.art { position: relative; width: min(90%, 78px); transition: transform .18s ease; }
.locked { color: var(--soj-ink-3); font-weight: var(--soj-fw-regular); }
.pinned {
  position: absolute;
  top: 0;
  right: 0;
  display: grid;
  place-items: center;
  border-radius: 50%;
  height: 18px;
  width: 18px;
  background: var(--soj-blue);
  color: var(--soj-white);
  box-shadow: 0 0 0 2px var(--soj-card);
}
button:is(:hover, :focus-visible) { background: var(--soj-blue-soft); color: var(--soj-blue); }
@media (prefers-reduced-motion: no-preference) {
  button:is(:hover, :focus-visible) .art { transform: translateY(-3px) scale(1.06); }
}
@container activity (max-width: 524px) {
  .tiles { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  button { font-size: var(--soj-fs-12); }
}
@container activity (max-width: 286px) {
  select { padding: var(--soj-sp-6); font-size: var(--soj-fs-12); }
  .tiles { gap: var(--soj-sp-2); }
  .pinned { width: 15px; height: 15px; }
}
</style>
