<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { ArrowRight, CirclePlay, Layers, ListTree, Plus } from 'lucide-vue-next'

import { courseApi, type CourseCard } from '@/api/courses'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import CourseCover from '@/components/course/CourseCover.vue'
import CourseDifficulty from '@/components/course/CourseDifficulty.vue'
import { useListQuery } from '@/composables/useListQuery'
import StudyRailLink from '@/components/study/StudyRailLink.vue'
import StudyToolbar from '@/components/study/StudyToolbar.vue'
import { useUserStore } from '@/stores/user'

const router = useRouter()
const user = useUserStore()
const manage = computed(() => user.can('course.manage'))
const items = ref<CourseCard[]>([])
const loading = ref(false)
const more = ref(false)
const lq = useListQuery()
const query = ref(lq.str('kw'))
const filter = ref('all')
const failed = ref(false)
let generation = 0

async function load(append = false) {
  const seq = ++generation
  loading.value = true
  failed.value = false
  try {
    const page = await courseApi.list(query.value.trim().slice(0, 80), append ? items.value.at(-1)?.id : undefined)
    if (seq !== generation) return
    items.value = append ? [...items.value, ...page.items] : page.items
    more.value = page.more
  } catch {
    if (seq === generation) failed.value = true
  } finally {
    if (seq === generation) loading.value = false
  }
}
watch(query, (_, __, cleanup) => {
  lq.sync({ kw: query.value.trim() })
  generation++
  more.value = false
  const timer = window.setTimeout(() => load(), 350)
  cleanup(() => window.clearTimeout(timer))
})
onMounted(() => load())

async function create() {
  const result = await ElMessageBox.prompt('课程名称', '新建课程', {
    confirmButtonText: '创建草稿', cancelButtonText: '取消',
    inputValidator: val => !!val?.trim() && val.trim().length <= 80 || '请输入 1–80 字的名称',
  }).catch(() => null)
  if (!result) return
  const c = await courseApi.save({
    id: 0, revision: 0, title: result.value.trim(), intro: '', difficulty_min: 1, difficulty_max: 1, published: false,
    count: 0, chapters: [{ title: '第一章', difficulty: 0, lessons: [] }],
  })
  await router.push(`/courses/${c.id}/edit`)
}
</script>

<template>
  <PageShell aside-id="study-tools" :hide-aside="!manage">
    <div class="page-head catalog-head">
      <div>
        <div class="head">
          <div class="kicker">Courses</div>
          <StudyRailLink v-if="manage" label="课程管理" />
        </div>
        <h1 class="page-title">课程</h1>
      </div>
      <StudyToolbar v-model="filter" v-model:query="query" :filters="[]" class="catalog-search" label="课程" placeholder="搜索课程名称" />
    </div>

    <div v-loading="loading" class="catalog">
      <el-empty v-if="failed" description="读取课程失败"><el-button @click="load()">重试</el-button></el-empty>
      <el-empty v-else-if="!items.length && !loading" :description="query ? '没有符合条件的课程' : '暂无课程'" :image-size="80">
        <el-button v-if="query" @click="query = ''">查看全部课程</el-button>
      </el-empty>
      <article v-for="c in items" v-else :key="c.id" class="card study-card course">
        <CourseCover class="art" :seed="c.id" />
        <div class="summary">
          <div class="headline">
            <h2>
              <RouterLink class="clink title-link" :to="`/courses/${c.id}`">{{ c.title }}</RouterLink>
            </h2>
            <CourseDifficulty :course="c" />
            <el-tag v-if="!c.published" size="small" type="warning">草稿</el-tag>
          </div>
          <p v-if="c.intro">{{ c.intro }}</p>
          <div class="study-meta">
            <span><ListTree aria-hidden="true" />{{ c.chapter_count }} 章</span>
            <span><Layers aria-hidden="true" />{{ c.count }} 课时</span>
          </div>
        </div>
        <span class="enter" aria-hidden="true"><span>查看目录</span><ArrowRight :size="17" /></span>
        <div v-if="c.preview?.length" class="shortcuts">
          <RouterLink v-for="l in c.preview" :key="l.id" :to="`/courses/${c.id}/${l.id}`" :title="l.title">
            <CirclePlay :size="15" aria-hidden="true" /><span>{{ l.title }}</span>
          </RouterLink>
          <span v-if="c.count > c.preview.length" aria-hidden="true">…</span>
        </div>
      </article>
      <el-button v-if="more && !failed" :loading="loading" @click="load(true)">加载更多</el-button>
    </div>
    <template #aside>
      <RailCard title="课程管理" class="aside-card">
        <div class="entry-actions">
          <el-button type="primary" class="rail-action study-icon-button" @click="create"><Plus :size="16" />新建课程</el-button>
        </div>
        <p class="study-rail-note">新建课程后，可按章导入 HTML 或 ZIP 课件。</p>
      </RailCard>
    </template>
  </PageShell>
</template>

<style scoped>
.catalog-head { display: flex; align-items: flex-end; justify-content: space-between; gap: var(--soj-sp-14); }
.catalog-search { margin: 0; width: min(360px, 48%); }
.catalog-search :deep(.search) { width: 100%; }
.catalog { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--soj-sp-16); container: catalog / inline-size; }
.catalog:empty { min-height: 120px; }
.course {
  display: grid;
  grid-template-columns: 116px minmax(0, 1fr) auto;
  align-items: center;
  gap: var(--soj-sp-10) var(--soj-sp-20);
  padding: var(--soj-sp-20) var(--soj-sp-24);
}
.art { grid-row: 1 / 3; }
.summary { min-width: 0; display: grid; gap: var(--soj-sp-6); }
.headline, .enter, .shortcuts, .shortcuts a { display: flex; align-items: center; }
.headline { flex-wrap: wrap; gap: var(--soj-sp-6) var(--soj-sp-10); }
h2 { margin: 0; color: var(--soj-heading); font-size: var(--soj-fs-18); line-height: 1.4; min-width: 0; overflow-wrap: anywhere; }
.title-link { font-weight: var(--soj-fw-bold); }
.title-link::after { content: ''; position: absolute; inset: 0; border-radius: var(--soj-radius-card); }
.title-link:focus-visible::after { outline: 2px solid var(--soj-blue); outline-offset: -2px; }
.course:hover .title-link { color: var(--soj-blue); }
.summary p { margin: 0; overflow-wrap: anywhere; line-height: 1.6; color: var(--soj-ink-2); display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.enter { grid-area: 1 / 3 / 3 / 4; gap: var(--soj-sp-8); color: var(--soj-blue); font-size: var(--soj-fs-14); font-weight: var(--soj-fw-emphasis); }
.shortcuts { grid-column: 2; gap: var(--soj-sp-8) var(--soj-sp-16); color: var(--soj-ink-3); flex-wrap: wrap; }
.shortcuts a {
  position: relative;
  gap: var(--soj-sp-6);
  color: var(--soj-ink-2);
  line-height: 1.5;
  text-decoration: none;
  font-size: var(--soj-fs-14);
  min-width: 0;
  max-width: min(100%, 16em);
}
.shortcuts svg { color: var(--soj-blue); flex: none; }
.shortcuts a:hover, .shortcuts a:focus-visible { color: var(--soj-blue); text-decoration: underline; }
.shortcuts a span { white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
@container catalog (min-width: 651px) {
  .course:not(:has(.shortcuts)) .summary { grid-row: 1 / 3; }
}
@container catalog (max-width: 650px) {
  .course { grid-template-columns: 78px minmax(0, 1fr) auto; padding: var(--soj-sp-16); gap: var(--soj-sp-12); }
  .course .art, .course .enter, .course .summary { grid-row: 1; }
  .enter span { display: none; }
  .shortcuts { grid-column: 1 / -1; border-top: 1px solid var(--soj-line); padding-top: var(--soj-sp-12); }
}
@container catalog (max-width: 360px) {
  .course { grid-template-columns: 52px minmax(0, 1fr) auto; gap: var(--soj-sp-10); }
  .study-meta { gap: var(--soj-sp-8); }
}
@media (max-width: 600px) {
  .catalog-head { display: grid; align-items: stretch; grid-template-columns: minmax(0, 1fr); }
  .catalog-search { width: 100%; }
}
</style>
