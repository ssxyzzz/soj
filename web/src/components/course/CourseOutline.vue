<script setup lang="ts">
import { computed } from 'vue'
import { ArrowRight, BookOpen, CirclePlay, Files, Layers, ListTree, Play } from 'lucide-vue-next'
import type { Course } from '@/api/courses'
import { useTagTreeStore } from '@/stores/tagtree'
import { useUserStore } from '@/stores/user'
import { bookmarks, clockTime, lessonSize, positionFor, positionLabel } from '@/utils/courseProgress'
import PageCrumbs from '@/components/PageCrumbs.vue'
import StudyRailLink from '@/components/study/StudyRailLink.vue'
import TierBadge from '@/components/TierBadge.vue'
import CourseCover from './CourseCover.vue'
import CourseDifficulty from './CourseDifficulty.vue'

const props = defineProps<{ course: Course; manage: boolean }>()
const tags = useTagTreeStore()
const lessons = computed(() => props.course.chapters.flatMap(ch => ch.lessons))
const pageCount = computed(() => lessons.value.reduce((sum, l) => sum + (l.narration ? 0 : l.pages), 0))
const duration = computed(() => lessons.value.reduce((sum, l) => sum + (l.narration?.duration || 0), 0))
const marks = bookmarks(useUserStore().uid)
const resume = computed(() => marks.find(b => lessons.value.some(l =>
  b.lesson === l.id && positionFor([b], l.id, l.narration) > 0,
)))
</script>

<template>
  <header class="card banner">
    <div class="head">
      <PageCrumbs :items="[{ label: '课程', to: '/courses' }, { label: course.title }]" />
      <StudyRailLink v-if="manage" label="课程管理" />
    </div>
    <div class="overview">
      <CourseCover :seed="course.id" />
      <div class="summary">
        <div class="title">
          <h1>{{ course.title }}</h1>
          <CourseDifficulty :course="course" />
          <el-tag v-if="!course.published" size="small" type="warning">草稿</el-tag>
        </div>
        <div class="study-meta">
          <span><ListTree aria-hidden="true" />{{ course.chapters.length }} 章</span>
          <span><Layers aria-hidden="true" />{{ lessons.length }} 课时</span>
          <span v-if="pageCount"><Files aria-hidden="true" />{{ pageCount }} 页课件</span>
          <span v-if="duration">有声讲解约 {{ clockTime(duration) }}</span>
        </div>
      </div>
      <RouterLink v-if="lessons.length" :to="`/courses/${course.id}/${resume?.lesson ?? lessons[0].id}`" class="el-button el-button--primary begin">
        <Play :size="15" fill="currentColor" aria-hidden="true" />{{ resume ? '继续学习' : '开始学习' }}
      </RouterLink>
    </div>
    <p v-if="course.intro">{{ course.intro }}</p>
  </header>
  <el-empty v-if="!lessons.length" description="还没有导入课件">
    <RouterLink v-if="manage" :to="`/courses/${course.id}/edit`" class="tlink">去编辑课程</RouterLink>
  </el-empty>
  <template v-else>
    <section
      v-for="(chapter, index) in course.chapters" :id="'chapter-' + index" :key="index" class="card chapter"
      :aria-label="chapter.title" tabindex="-1"
    >
      <header>
        <BookOpen :size="18" aria-hidden="true" />
        <h2>{{ chapter.title }}</h2>
        <TierBadge v-if="chapter.difficulty" :tier="chapter.difficulty" />
        <span class="chapter-count">{{ chapter.lessons.length }} 课时</span>
      </header>
      <p v-if="!chapter.lessons.length" class="empty">本章暂无课时</p>
      <RouterLink v-for="(l, j) in chapter.lessons" :key="l.id" class="lesson" :to="`/courses/${course.id}/${l.id}`">
        <span class="number">{{ String(j + 1).padStart(2, '0') }}</span>
        <span class="name">{{ l.title }}</span>
        <span class="counts"><span v-if="positionFor(marks, l.id, l.narration)" class="last-time">上次 {{ positionLabel(positionFor(marks, l.id, l.narration), l.narration) }} · </span>{{ lessonSize(l) }}<template v-if="l.problems.length"> · {{ l.problems.length }} 道练习</template></span>
        <CirclePlay class="play" :size="20" aria-hidden="true" />
        <ArrowRight class="arrow" :size="20" aria-hidden="true" />
        <span v-if="l.tags.some(id => tags.nameOf(id) !== l.title)" class="topics">
          {{ l.tags.map(id => tags.nameOf(id)).filter(name => name !== l.title).join(' · ') }}
        </span>
      </RouterLink>
    </section>
  </template>
</template>

<style scoped>
.banner { padding: var(--soj-sp-16) var(--soj-sp-24) var(--soj-sp-20); }
.overview { display: grid; grid-template-columns: 96px minmax(0,1fr) auto; align-items: center; gap: var(--soj-sp-16); margin-top: var(--soj-sp-16); }
.title, .chapter header, .begin { display: flex; align-items: center; gap: var(--soj-sp-10); }
.title { flex-wrap: wrap; }
h1, h2 { margin: 0; color: var(--soj-heading); overflow-wrap: anywhere; line-height: 1.4; }
h1 { font-size: var(--soj-fs-22); font-weight: var(--soj-fw-heavy); }
h2 { flex: 1; min-width: 0; font-size: var(--soj-fs-16); }
.study-meta { margin-top: var(--soj-sp-6); }
a, a:hover { text-decoration: none; }
.begin { height: 40px; gap: var(--soj-sp-6); padding-inline: var(--soj-sp-20); }
p { color: var(--soj-ink-2); line-height: 1.75; margin: var(--soj-sp-14) 0 0; white-space: pre-line; overflow-wrap: anywhere; }
.chapter { margin-top: var(--soj-sp-16); padding: 0; overflow: hidden; scroll-margin-top: var(--soj-sticky-top); container: chapter / inline-size; }
.chapter header, .lesson, .empty { padding: var(--soj-sp-16) var(--soj-sp-24); }
.chapter header { background: color-mix(in srgb, var(--soj-blue) 3%, var(--soj-card)); color: var(--soj-blue); }
.chapter-count, .counts, .topics, .number { color: var(--soj-ink-3); font-size: var(--soj-fs-13); font-variant-numeric: tabular-nums; }
.empty { margin: 0; }
.lesson {
  border-top: 1px solid var(--soj-line);
  display: grid;
  grid-template-columns: 1.6em minmax(0, 1fr) auto auto;
  align-items: center;
  gap: var(--soj-sp-4) var(--soj-sp-16);
  color: var(--soj-heading);
  font-size: var(--soj-fs-body);
  line-height: 1.5;
}
.name { font-weight: var(--soj-fw-emphasis); overflow-wrap: anywhere; }
.topics { grid-column: 2; overflow-wrap: anywhere; }
.last-time, .play, .arrow { color: var(--soj-blue); }
.arrow, .lesson:is(:hover, :focus-visible) .play { display: none; }
.lesson:is(:hover, :focus-visible) .arrow { display: block; }
.lesson:is(:hover, :focus-visible) { background: var(--soj-blue-soft); color: var(--soj-blue); }
@container chapter (max-width: 500px) {
  .chapter header, .lesson { padding: var(--soj-sp-14) var(--soj-sp-16); }
  .lesson { grid-template-columns: 1.4em minmax(0, 1fr) auto; column-gap: var(--soj-sp-8); }
  .counts { grid-area: 2 / 2; }
  .play, .arrow { grid-area: 1 / 3 / 3; }
}
@media (max-width: 600px) {
  .banner { padding: var(--soj-sp-16); }
  .overview { grid-template-columns: 64px minmax(0,1fr); gap: var(--soj-sp-12); }
  h1 { font-size: var(--soj-fs-20); }
  .begin { grid-column: 1 / -1; }
  .study-meta { gap: var(--soj-sp-4) var(--soj-sp-8); }
}
</style>
