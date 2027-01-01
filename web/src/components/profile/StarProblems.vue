<script setup lang="ts">
import { onUnmounted, ref } from 'vue'
import { CircleCheck, Star, X } from 'lucide-vue-next'

import { gameApi } from '@/api'
import TierBadge from '@/components/TierBadge.vue'
import ListPager from '@/components/ListPager.vue'
import { usePagedList } from '@/composables/usePagedList'
import { type StarNode, percent, stages } from './stars'

const props = defineProps<{ uid: number; node: StarNode }>()
defineEmits<{ close: [] }>()
const filters = [
  { value: '', label: '全部题目' },
  { value: 'solved', label: '已解决' },
  { value: 'unsolved', label: '未解决' },
]
const filter = ref('')
const failed = ref(false)
let request: AbortController | undefined
const { page, total, list, loading, pageSize, load } = usePagedList(async current => {
  request?.abort()
  const ctrl = new AbortController()
  request = ctrl
  failed.value = false
  try {
    return await gameApi.starProblems(props.uid, props.node.id, filter.value, current, ctrl.signal)
  } catch {
    if (!ctrl.signal.aborted) failed.value = true
    return { list: [], total: 0 }
  }
})
function select(value: string, current = 1) {
  filter.value = value
  page.value = current
  void load()
}
void load()
onUnmounted(() => request?.abort())
</script>

<template>
  <section class="card star-details" aria-label="知识点题目">
    <div class="heading">
      <h3>
        <Star :size="19" :fill="node.stage >= 2 ? 'currentColor' : 'none'" />
        {{ node.name }} <small>{{ stages[node.stage] }}</small>
      </h3>
      <button type="button" class="close" aria-label="收起题目" @click="$emit('close')"><X :size="18" /></button>
    </div>
    <div class="completion">探索进度 <span><i :style="{ width: percent(node) + '%' }" /></span> <b>{{ percent(node) }}%</b></div>
    <p>
      已解决 {{ node.solved }} / {{ node.total }} 题
      <template v-if="node.total && node.solved === node.total"> · 已完成全部可练题目</template>
      <template v-else-if="node.solved < 10 && node.total >= 10"> · 距掌握还差 {{ 10 - node.solved }} 题</template>
    </p>
    <div class="soj-seg" role="group" aria-label="题目完成情况">
      <button
        v-for="f in filters" :key="f.value" type="button" :class="{ on: f.value === filter }"
        :aria-pressed="f.value === filter" @click="select(f.value)"
      >
        {{ f.label }}
      </button>
    </div>
    <div v-loading="loading" class="problems">
      <el-empty v-if="failed" description="题目加载失败" :image-size="56">
        <el-button type="primary" @click="load()">重试</el-button>
      </el-empty>
      <el-empty v-else-if="!loading && !list.length" :description="node.total ? '没有符合条件的题目' : '该知识点暂无可练题目'" :image-size="56" />
      <router-link v-for="p in list" :key="p.pid" :to="'/problems/' + p.pid" class="problem">
        <span class="mono">P{{ p.pid }}</span>
        <span class="problem-title">{{ p.title }}</span>
        <TierBadge :tier="p.difficulty" />
        <span v-if="p.solved" class="solved"><CircleCheck :size="15" />已解决</span>
        <span v-else>未解决</span>
      </router-link>
      <div v-if="total > pageSize" class="pager">
        <ListPager :total="total" :page-size="pageSize" :current-page="page" @current-change="p => select(filter, p)" />
      </div>
    </div>
  </section>
</template>

<style scoped>
.star-details {
  container: details / inline-size;
  padding: var(--soj-sp-20);
  margin-top: var(--soj-sp-14);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  scroll-margin-top: var(--soj-sticky-top);
}
.heading, h3, .completion, .problem, .solved { display: flex; align-items: center; gap: var(--soj-sp-10); }
.heading { justify-content: space-between; margin-bottom: var(--soj-sp-14); }
h3 { margin: 0; color: var(--soj-heading); flex-wrap: wrap; overflow-wrap: anywhere; font-size: var(--soj-fs-16); }
h3 svg, .completion b, h3 small, .problem:hover .problem-title { color: var(--soj-blue); }
h3 small { font-size: var(--soj-fs-12); background: var(--soj-blue-soft); border-radius: var(--soj-radius-pill); padding: var(--soj-sp-4) var(--soj-sp-10); }
.close { display: grid; place-items: center; background: none; color: inherit; width: 32px; height: 32px; border: 0; cursor: pointer; }
.close:hover { color: var(--soj-blue); }
.completion span { height: 7px; flex: 1; border-radius: var(--soj-radius-pill); background: var(--soj-line-2); }
.completion i { height: 100%; display: block; border-radius: inherit; background: linear-gradient(90deg, var(--soj-brand-a), var(--soj-blue)); }
.soj-seg { max-width: 100%; box-sizing: border-box; }
.problems { min-height: 72px; margin-top: var(--soj-sp-10); }
.problem { text-decoration: none; border-bottom: 1px solid var(--soj-line); padding: var(--soj-sp-12) 0; color: var(--soj-ink-3); }
.problem-title { flex: 1; color: var(--soj-heading); font-size: var(--soj-fs-14); overflow-wrap: anywhere; }
.solved { color: var(--soj-success-deep); gap: var(--soj-sp-4); }
@container details (max-width: 420px) {
  .soj-seg { display: flex; }
  .soj-seg button { flex: 1; padding-inline: 0; font-size: var(--soj-fs-12); }
  .problem { flex-wrap: wrap; }
  .problem-title { order: -1; flex-basis: 100%; }
}
</style>
