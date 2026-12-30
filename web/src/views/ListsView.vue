<script setup lang="ts">
// 题单目录。筛选只影响展示，拖动保存仍使用完整题单次序。
import { BookOpen, GripVertical, Layers, Plus } from 'lucide-vue-next'
import DiffChart from '@/components/DiffChart.vue'
import StudyMark from '@/components/study/StudyMark.vue'
import StudyProgress from '@/components/study/StudyProgress.vue'
import StudyToolbar from '@/components/study/StudyToolbar.vue'
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'

import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import { listApi } from '@/api'
import { useUserStore } from '@/stores/user'
import type { ListCard } from '@/types'
import { studySummary } from '@/utils/study'
import { useStudyFilters } from '@/composables/useStudyFilters'

const router = useRouter()
const userStore = useUserStore()

const items = ref<ListCard[]>([])
const canCreate = ref(false)
const loading = ref(true)

const filters = [
  { value: 'all', label: '全部' },
  { value: 'active', label: '学习中' },
  { value: 'done', label: '已完成' },
]
const { scope, query } = useStudyFilters(filters.map(f => f.value))
function stateOf(item: ListCard) {
  return item.solved === 0 ? 'new' : item.solved >= item.problem_count ? 'done' : 'active'
}
const activeCount = computed(() => items.value.filter(item => stateOf(item) === 'active').length)
const doneCount = computed(() => items.value.filter(item => stateOf(item) === 'done').length)
const shown = computed(() => {
  const keyword = query.value.trim().toLowerCase()
  return items.value.filter(item => (scope.value === 'all' || stateOf(item) === scope.value)
    && item.title.toLowerCase().includes(keyword))
})

async function load() {
  loading.value = true
  try {
    const r = await listApi.all()
    items.value = r.items
    canCreate.value = r.can_create
  } finally {
    loading.value = false
  }
}
onMounted(load)

// 排序 = 全局次序，仅 list.reorder（默认 root）可拖（拍板 2026-10-26）
const canReorder = computed(() => userStore.can('list.reorder'))

const dragId = ref<number | null>(null)
function onDragStart(e: DragEvent, id: number) {
  if (!canReorder.value) return
  dragId.value = id
  e.dataTransfer?.setData('text/plain', String(id))
}
async function onDrop(id: number) {
  if (dragId.value == null || dragId.value === id) return
  const from = items.value.findIndex((x) => x.id === dragId.value)
  const to = items.value.findIndex((x) => x.id === id)
  if (from < 0 || to < 0) return
  const next = [...items.value]
  const [moved] = next.splice(from, 1)
  next.splice(to, 0, moved)
  items.value = next
  dragId.value = null
  try {
    await listApi.reorder(next.map((x) => x.id))
  } catch {
    await load()
  }
}

async function create() {
  try {
    const { value } = await ElMessageBox.prompt('创建后即可添加章节和题目。', '新建题单', {
      inputPlaceholder: '输入题单名称',
      confirmButtonText: '创建题单',
      cancelButtonText: '取消',
      inputPattern: /\S+/,
      inputErrorMessage: '题单名不能为空',
      inputValidator: (v: string) => (v.trim().length > 64 ? '不超过 64 字' : true),
    })
    const r = await listApi.create(value.trim())
    ElMessage.success('已创建，来加章节吧')
    router.push(`/lists/${r.id}/edit`)
  } catch {
    /* 取消 */
  }
}
</script>

<template>
  <PageShell aside-id="study-tools">
    <div class="page-head">
      <div class="head">
        <div class="kicker">Problem lists</div>
        <StudyRailLink v-if="canCreate" label="题单管理" />
      </div>
      <h1 class="page-title">题单<small>共 {{ items.length }} 份题单 · {{ activeCount }} 份学习中 · {{ doneCount }} 份已完成</small></h1>
    </div>

    <StudyToolbar v-model="scope" v-model:query="query" :filters="filters" label="题单进度" :matches="shown.length" placeholder="搜索题单名称" />
    <div v-loading="loading" class="lists">
      <el-empty v-if="!loading && !shown.length" :description="items.length ? '没有符合条件的题单' : '暂无题单'" :image-size="70">
        <el-button v-if="items.length" size="small" @click="query = ''; scope = 'all'">查看全部题单</el-button>
      </el-empty>
      <article
        v-for="l in shown"
        :key="l.id"
        class="card study-card list-item"
        :class="{ dragging: dragId === l.id }"
        @dragover.prevent
        @drop.prevent="onDrop(l.id)"
        @click="router.push(`/lists/${l.id}`)"
      >
        <div class="summary">
          <div class="list-head">
            <span
              v-if="canReorder" class="study-grip" title="拖动调整题单顺序"
              draggable="true" @dragstart="onDragStart($event, l.id)" @dragend="dragId = null" @click.stop
            ><GripVertical :size="16" /></span>
            <StudyMark kind="list" :seed="l.id" />
            <div class="title-wrap">
              <div class="title-line">
                <h2><RouterLink :to="`/lists/${l.id}`" class="clink" :title="l.title" draggable="false" @click.stop>{{ l.title }}</RouterLink></h2>
                <el-tag v-if="l.hidden" size="small" type="warning">已隐藏</el-tag>
              </div>
              <div class="study-meta">
                <span><BookOpen aria-hidden="true" />{{ l.problem_count }} 题</span>
                <span><Layers aria-hidden="true" />{{ l.chapter_count }} 章</span>
              </div>
            </div>
          </div>
          <p class="summary-text">{{ studySummary(l.intro) || '暂无简介' }}</p>
          <StudyProgress v-if="l.problem_count" compact :solved="l.solved" :total="l.problem_count" />
          <p v-else class="summary-text">尚未添加题目</p>
        </div>

        <div v-if="l.difficulties.some(n => n > 0)" class="chart-panel" @click.stop>
          <DiffChart distribution :total="l.difficulties" :height="54" />
        </div>
      </article>
    </div>
    <template #aside>
      <RailCard v-if="canCreate" title="题单管理" class="aside-card">
        <el-button type="primary" class="rail-action study-icon-button" @click="create"><Plus :size="16" />新建题单</el-button>
      </RailCard>
      <RailCard v-if="items.length" title="进度说明" class="aside-card">
        <p class="study-rail-note">进度按你能看到的题目计算，满分通过后计入。同一道题只算一次。</p>
      </RailCard>
    </template>
  </PageShell>
</template>

<style scoped>
.lists {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: var(--soj-sp-14);
  container-type: inline-size;
}

.list-item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--soj-sp-24);
  padding: var(--soj-sp-20) var(--soj-sp-24);
}

.summary {
  min-width: 0;
  display: grid;
  gap: var(--soj-sp-12);
}

.list-head, .title-line {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
}

.title-wrap { min-width: 0; }
.title-line { min-width: 0; gap: var(--soj-sp-8); }
.title-line h2 {
  margin: 0;
  font-size: var(--soj-fs-20);
  font-weight: var(--soj-fw-bold);
  line-height: 1.45;
  color: var(--soj-heading);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.study-meta {
  margin-top: var(--soj-sp-4);
  gap: var(--soj-sp-4) var(--soj-sp-12);
}

.study-meta > * { white-space: nowrap; gap: var(--soj-sp-4); }
.study-meta svg { width: 14px; height: 14px; }
.summary-text {
  font-size: var(--soj-fs-14);
  color: var(--soj-ink-2);
  line-height: 1.6;
  margin: 0;
  overflow-wrap: anywhere;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.summary-text:empty { display: none; }
.chart-panel {
  width: clamp(285px, 36cqi, 390px);
  box-sizing: border-box;
  border-left: 1px solid var(--soj-line);
  padding-left: var(--soj-sp-20);
  cursor: default;
}


@container (max-width: 755px) {
  .list-item { grid-template-columns: minmax(0, 1fr); gap: var(--soj-sp-16); padding: var(--soj-sp-16); }
  .chart-panel { width: 100%; border: 0; padding: 0; }
}

@container (max-width: 480px) {
  .list-head { gap: var(--soj-sp-10); display: grid; grid-template-columns: auto minmax(0, 1fr) auto; }
  .title-wrap { display: contents; }
  .title-line { grid-row: 1; grid-column: 2; }
  .study-mark { grid-row: 1; grid-column: 1; width: 36px; height: 36px; font-size: var(--soj-fs-16); }
  .study-grip { grid-row: 1; grid-column: 3; }
  .study-meta { grid-column: 1 / -1; margin-top: 0; }
}
</style>
