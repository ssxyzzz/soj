<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeft, ArrowRight, FilePenLine, Play } from 'lucide-vue-next'

import { courseApi, type Course, type Slide } from '@/api/courses'
import PageCrumbs from '@/components/PageCrumbs.vue'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import CopyButton from '@/components/CopyButton.vue'
import CourseOutline from '@/components/course/CourseOutline.vue'
import CourseDifficulty from '@/components/course/CourseDifficulty.vue'
import TierBadge from '@/components/TierBadge.vue'
import CoursePlayer from '@/components/course/CoursePlayer.vue'
import StudyRailLink from '@/components/study/StudyRailLink.vue'
import { useUserStore } from '@/stores/user'
import { useTagTreeStore } from '@/stores/tagtree'
import { lessonSize } from '@/utils/courseProgress'

const route = useRoute()
const router = useRouter()
const user = useUserStore()
const manage = computed(() => user.can('course.manage'))
const tags = useTagTreeStore()
const course = ref<Course>()
const names = ref<Record<number, string>>({})
const lessons = computed(() => course.value?.chapters.flatMap(ch => ch.lessons) ?? [])
const overview = computed(() => route.name === 'course-detail')
const position = computed(() => lessons.value.findIndex(l => l.id === route.params.lesson))
const current = computed(() => lessons.value[position.value])
const currentChapter = computed(() => course.value?.chapters.find(ch => ch.lessons.some(l => l.id === route.params.lesson)))
const previousLesson = computed(() => lessons.value[position.value - 1])
const nextLesson = computed(() => lessons.value[position.value + 1])
const topics = computed(() => [...new Set(lessons.value.flatMap(l => l.tags))])
const lessonTopics = computed(() => current.value?.tags.map(id => tags.nameOf(id)).filter(name => name !== current.value.title) ?? [])
const pages = shallowRef<Slide[]>([])
const failed = ref(false)
const loading = ref(false)
const pageID = computed(() => String(route.query.page || ''))
const active = computed(() => pages.value.find(p => p.id === pageID.value) ?? pages.value[0])
const root = computed(() => '/courses/' + course.value?.id)
function path(id: string) { return `${root.value}/${id}` }
const elapsed = ref(0)
const at = ref<number>()
const share = computed(() => {
  if (!current.value || !active.value) return ''
  const url = new URL(path(current.value.id), location.origin)
  if (active.value.narration?.segmented) {
    const pos = Math.min(elapsed.value, active.value.narration.steps - 1e-3)
    const step = Math.floor(pos)
    url.searchParams.set('step', String(step + 1))
    url.searchParams.set('offset', String(Math.floor((pos - step) * 1000)))
  } else if (active.value.narration) url.searchParams.set('at', String(Math.round(elapsed.value * 1000) / 1000))
  else url.searchParams.set('page', active.value.id)
  return url.href
})
function navigate(id: string) {
  if (current.value) void router.replace({ path: route.path, query: { page: id } })
}
function jump(i: number) {
  const el = document.getElementById('chapter-' + i)
  el?.focus({ preventScroll: true })
  el?.scrollIntoView({ block: 'start' })
}

let seq = 0
async function load() {
  const stamp = ++seq
  const id = Number(route.params.id)
  failed.value = false
  loading.value = true
  pages.value = []
  elapsed.value = 0
  at.value = undefined
  try {
    if (course.value?.id !== id) {
      course.value = undefined
      const data = await courseApi.detail(id)
      if (stamp !== seq) return
      course.value = data.course
      names.value = data.problems
      if (topics.value.length) void tags.ensure()
    }
    if (!overview.value && current.value) {
      const data = await courseApi.lesson(id, current.value.id)
      if (stamp !== seq) return
      const narration = data.pages[0]?.narration
      if (narration && (narration.segmented ? route.query.step != null : route.query.at != null)) {
        const fraction = Math.min(999, Math.max(0, Number(route.query.offset || 0)))
        at.value = narration.segmented ? Number(route.query.step) - 1 + fraction / 1000 : Number(route.query.at)
        // 只在打开分享链接时跳到指定时间，刷新后以最新播放位置为准。
        const query = { ...route.query }
        delete query.at
        delete query.step
        delete query.offset
        void router.replace({ path: route.path, query })
      }
      pages.value = data.pages
    }
  } catch {
    if (stamp === seq) failed.value = true
  } finally {
    if (stamp === seq) loading.value = false
  }
}
watch(() => route.path, load, { immediate: true })
</script>

<template>
  <PageShell
    v-loading="loading" aside-id="study-tools"
    :hide-aside="overview && !manage && !topics.length && (course?.chapters.length ?? 0) < 2"
  >
    <el-empty v-if="failed" description="未能打开课程或课件">
      <el-button v-if="course" @click="router.push(root)">返回课程目录</el-button>
      <el-button @click="load">重新加载</el-button>
    </el-empty>
    <template v-else-if="course">
      <CourseOutline v-if="overview" :course="course" :manage="manage" />
      <el-empty v-else-if="!current" description="课时不存在">
        <RouterLink :to="root" class="tlink">返回课程目录</RouterLink>
      </el-empty>
      <template v-else>
        <div class="crumbs">
          <PageCrumbs :items="[{ label: '课程', to: '/courses' }, { label: course.title, to: root }, { label: current.title }]" />
          <StudyRailLink label="课程目录" />
        </div>
        <div class="headline">
          <h1>{{ current.title }}</h1>
          <CourseDifficulty :course="course" :chapter="currentChapter?.difficulty" />
          <el-tag v-if="!course.published" type="warning" size="small">草稿</el-tag>
          <span>第 {{ position + 1 }} / {{ lessons.length }} 课时</span>
          <span v-if="lessonTopics.length" class="keywords">{{ lessonTopics.join(' · ') }}</span>
          <CopyButton v-if="active" :label="active.narration ? '复制当前进度链接' : '复制本页链接'" :text="share" />
        </div>
        <template v-if="pages.length">
          <CoursePlayer
            :key="current.id" :pages="pages" :start="pageID" :at="at" :lesson-id="current.id" :course-id="course.id"
            @change="navigate" @position="elapsed = $event"
          />
          <nav class="turn" aria-label="切换课时">
            <RouterLink v-if="previousLesson" class="tlink" :to="path(previousLesson.id)">
              <ArrowLeft :size="16" />上一课<span>{{ previousLesson.title }}</span>
            </RouterLink>
            <RouterLink v-if="nextLesson" :to="path(nextLesson.id)" class="forward tlink">
              下一课<span>{{ nextLesson.title }}</span><ArrowRight :size="16" />
            </RouterLink>
            <RouterLink v-else :to="root" class="forward tlink">返回课程目录<ArrowRight :size="16" /></RouterLink>
          </nav>
          <RailCard v-if="current.problems.length" title="配套练习">
            <div v-for="pid in current.problems" :key="pid" class="practice">
              <RouterLink v-if="names[pid]" :to="'/problems/' + pid" target="_blank">P{{ pid }} · {{ names[pid] }}</RouterLink>
              <span v-else>P{{ pid }} 暂不可用</span>
            </div>
          </RailCard>
        </template>
      </template>
    </template>

    <template v-if="course" #aside>
      <RailCard v-if="manage" title="课程管理" class="aside-card">
        <div class="entry-actions">
          <el-button class="rail-action study-icon-button" type="primary" @click="router.push(root + '/edit')">
            <FilePenLine :size="16" />编辑课程
          </el-button>
          <el-button v-if="current" class="rail-action" @click="courseApi.download(course.id, current)">下载本课时原件</el-button>
        </div>
      </RailCard>
      <template v-if="overview">
        <RailCard v-if="course.chapters.length > 1" title="章节导航" class="aside-card">
          <button v-for="(ch, i) in course.chapters" :key="i" class="lesson" @click="jump(i)">
            <span>{{ ch.title }}</span><small>{{ ch.lessons.length }} 课时</small>
          </button>
        </RailCard>
        <RailCard v-if="topics.length" title="知识点" class="aside-card">
          <div class="topics"><el-tag v-for="id in topics" :key="id" size="small">{{ tags.nameOf(id) }}</el-tag></div>
        </RailCard>
      </template>
      <template v-else>
        <RailCard title="课程目录" class="aside-card">
          <template #actions><RouterLink :to="root" class="tlink all">查看全部</RouterLink></template>
          <section v-for="(chapter, i) in course.chapters" :key="i" class="chapter">
            <h3>{{ chapter.title }} <TierBadge v-if="chapter.difficulty" :tier="chapter.difficulty" /></h3>
            <RouterLink
              v-for="l in chapter.lessons" :key="l.id" :to="path(l.id)" class="lesson"
              :class="{ selected: l === current }" :aria-current="l === current ? 'page' : undefined"
            >
              <Play v-if="l === current" :size="14" fill="currentColor" /><span>{{ l.title }}</span><small>{{ lessonSize(l) }}</small>
            </RouterLink>
          </section>
        </RailCard>
        <RailCard v-if="current" title="播放快捷键" class="aside-card">
          <template v-if="active?.narration">
            <div class="key"><span>播放 / 暂停</span><kbd>空格</kbd></div>
            <div class="key"><span>上一步 / 下一步</span><kbd>←</kbd><kbd>→</kbd></div>
          </template>
          <template v-else>
            <div class="key"><span>上一页 / 下一页</span><kbd>←</kbd><kbd>→</kbd></div>
            <div class="key"><span>分步演示</span><kbd>空格</kbd><kbd>PageDown</kbd></div>
          </template>
          <div class="key"><span>退出全屏</span><kbd>Esc</kbd></div>
        </RailCard>
      </template>
    </template>
  </PageShell>
</template>

<style scoped>
.crumbs, .headline, .turn, .turn a, .lesson, .key, .topics { display: flex; align-items: center; gap: var(--soj-sp-8); }
.crumbs, .turn { justify-content: space-between; }
.headline, .topics { flex-wrap: wrap; }
.headline { margin: var(--soj-sp-8) 0 var(--soj-sp-16); gap: var(--soj-sp-6) var(--soj-sp-12); }
h1 { margin: 0; font-size: var(--soj-fs-22); color: var(--soj-heading); overflow-wrap: anywhere; }
.keywords { overflow-wrap: anywhere; }
.headline > span { font-size: var(--soj-fs-13); color: var(--soj-ink-3); }
.headline :deep(button) { margin-left: auto; }
.turn { padding: var(--soj-sp-16) 0; }
.turn a { max-width: 48%; min-width: 0; white-space: nowrap; text-decoration: none; font-size: var(--soj-fs-14); }
.turn span { overflow: hidden; color: var(--soj-ink-2); text-overflow: ellipsis; }
.turn svg, .lesson svg { flex: none; }
.turn .forward { margin-left: auto; }
.turn a:hover span { color: var(--soj-blue); }
.chapter + .chapter { margin-top: var(--soj-sp-16); }
h3 { display: flex; flex-wrap: wrap; align-items: center; gap: var(--soj-sp-6); margin: 0 0 var(--soj-sp-6); font-size: var(--soj-fs-body); color: var(--soj-heading); overflow-wrap: anywhere; }
.lesson { text-decoration: none; padding: var(--soj-sp-10); color: var(--soj-ink-2); border-radius: var(--el-border-radius-small); }
button.lesson { font: inherit; width: 100%; border: none; background: transparent; text-align: left; cursor: pointer; }
.lesson span { flex: 1; overflow-wrap: anywhere; }
.lesson small { color: var(--soj-ink-3); }
.selected, .lesson:hover { color: var(--soj-blue); background: var(--soj-blue-soft); }
.practice { line-height: 1.8; overflow-wrap: anywhere; }
.all, .key { font-size: var(--soj-fs-13); }
.key { color: var(--soj-ink-2); flex-wrap: wrap; }
.key + .key { margin-top: var(--soj-sp-10); }
.key span { margin-right: auto; }
kbd { border: 1px solid var(--soj-line-2); border-radius: var(--el-border-radius-small); padding: var(--soj-sp-2) var(--soj-sp-6); font: inherit; background: var(--soj-surface-3); }
@media (max-width: 600px) {
  .turn span { display: none; }
  h1 { font-size: var(--soj-fs-20); }
}
</style>
