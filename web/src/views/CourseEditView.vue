<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { isAxiosError } from 'axios'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import {
  Archive, BookOpen, Download, FileCode2, FilePenLine, GripVertical,
  Pencil, Plus, Presentation, Upload,
} from 'lucide-vue-next'
import { ElMessage, ElMessageBox } from 'element-plus'

import { courseApi, type Course, type Lesson, type Preview, type StagedLesson } from '@/api/courses'
import CopyButton from '@/components/CopyButton.vue'
import PageShell from '@/components/PageShell.vue'
import PageCrumbs from '@/components/PageCrumbs.vue'
import ProblemPicker from '@/components/ProblemPicker.vue'
import RailCard from '@/components/RailCard.vue'
import TagFilter from '@/components/problem/TagFilter.vue'
import CoursePlayer from '@/components/course/CoursePlayer.vue'
import CourseItemMenu from '@/components/course/CourseItemMenu.vue'
import StudyRailLink from '@/components/study/StudyRailLink.vue'
import CourseDifficultySelect from '@/components/course/CourseDifficultySelect.vue'
import { useTagTreeStore } from '@/stores/tagtree'
import { lessonSize } from '@/utils/courseProgress'
import type { PickedProblem } from '@/types'

const router = useRouter()
const route = useRoute()
const tags = useTagTreeStore()
void tags.ensure()
const course = ref<Course>()
const lessonCount = computed(() => course.value?.chapters.reduce((sum, ch) => sum + ch.lessons.length, 0) ?? 0)
const saved = ref('')
const dirty = computed(() => !!course.value && JSON.stringify(course.value) !== saved.value)
const names = ref<Record<number, string>>({})
const saving = ref(false)
const failed = ref(false)
const editing = ref<Lesson>()
const chapter = ref(0)
const open = ref(false)
const picking = ref(false)
const selected = ref<PickedProblem[]>([])
const uploadName = ref('')
const preview = shallowRef<Preview>()
const transfer = shallowRef<AbortController>()
const parsing = computed(() => !!transfer.value)
const uploadPct = ref(0)
const invalidUpload = ref(false)
const unmatched = ref<string[]>([])
let sequence = 0
function clearUpload() {
  transfer.value?.abort()
  transfer.value = undefined
  preview.value = undefined
  uploadName.value = ''
  uploadPct.value = 0
}
watch(open, visible => { if (!visible) clearUpload() }, { flush: 'sync' })
onBeforeUnmount(clearUpload)
watch(() => route.params.id, async id => {
  const seq = ++sequence
  open.value = false
  failed.value = false
  course.value = undefined
  try {
    const data = await courseApi.detail(Number(id))
    if (seq !== sequence) return
    course.value = data.course
    names.value = data.problems
    saved.value = JSON.stringify(data.course)
  } catch { if (seq === sequence) failed.value = true }
}, { immediate: true })

async function confirm(message: string, destructive = false) {
  return ElMessageBox.confirm(message, destructive ? '删除课程' : '请确认', {
    type: 'warning', confirmButtonText: destructive ? '删除课程' : '确认', cancelButtonText: '取消',
    confirmButtonType: destructive ? 'danger' : 'primary',
  }).then(() => true, () => false)
}
onBeforeRouteLeave(() => !dirty.value || confirm('有未保存的课程修改，确定离开吗？'))
async function save(next: Course, staged?: StagedLesson) {
  if (saving.value) return
  const seq = sequence
  saving.value = true
  try {
    const result = await courseApi.save(next, staged)
    if (seq !== sequence) return
    course.value = result
    saved.value = JSON.stringify(course.value)
    ElMessage.success(course.value.published ? '课程已发布' : '草稿已保存')
    open.value = false
  } catch (err) {
    // 目录校验失败时保留已上传的课件，只有凭据失效才要求重新选文件。
    if (seq === sequence && staged && isAxiosError(err) && err.response?.status === 410) {
      clearUpload()
      invalidUpload.value = true
    }
  } finally { saving.value = false }
}
async function publish() {
  const c = course.value!
  if (!c.published && await confirm('保存并发布课程，所有登录学生均可访问。')) {
    await save({ ...c, published: true })
  }
}
async function remove() {
  if (await confirm('永久删除整门课程及所有课件？此操作无法撤销。', true)) {
    await courseApi.delete(course.value!)
    course.value = undefined
    await router.replace('/courses')
  }
}

function edit(i: number, l?: Lesson) {
  chapter.value = i
  invalidUpload.value = false
  editing.value = l ? { ...l, tags: [...l.tags], problems: [...l.problems] }
    : { id: 'new', title: '', tags: [], problems: [], pages: 0 }
  clearUpload()
  unmatched.value = []
  open.value = true
}
async function parse(file?: File) {
  if (!file || !open.value || parsing.value || saving.value) return
  invalidUpload.value = true
  clearUpload()
  unmatched.value = []
  const lesson = editing.value!
  const limit = /\.html$/i.test(file.name) ? 12 : 5
  if (!/\.(zip|html)$/i.test(file.name) || file.size > limit * 1024 * 1024) {
    ElMessage.warning('请选择 HTML（最多 12 MiB）或 ZIP（最多 5 MiB）')
    return
  }
  const controller = new AbortController()
  transfer.value = controller
  uploadName.value = file.name
  try {
    const data = await courseApi.preview(file, controller.signal, pct => {
      if (transfer.value === controller) uploadPct.value = pct
    })
    if (controller.signal.aborted) return
    if (!data.stage) {
      ElMessage.error('课件未能暂存，请刷新页面后重试')
      return
    }
    // 服务端已校验单页原件，直接交给现有沙箱预览。ZIP 需要服务器内联资源。
    if (/\.html$/i.test(file.name)) {
      try {
        data.pages[0].html = await file.text()
      } catch {
        if (!controller.signal.aborted) ElMessage.error('读取课件失败，请重新选择文件')
        return
      }
    }
    await tags.ensure()
    if (controller.signal.aborted || lesson !== editing.value) return
    invalidUpload.value = false
    preview.value = data
    if (lesson.id === 'new') {
      lesson.title = data.title
      lesson.problems = [...new Set(data.problems ?? [])]
      const ids = new Map([...tags.idNames].map(([id, name]) => [name, id]))
      const wanted = data.tags ?? []
      lesson.tags = [...new Set(wanted.flatMap(name => ids.has(name) ? [ids.get(name)!] : []))]
      unmatched.value = wanted.filter(name => !ids.has(name))
    }
    lesson.pages = data.pages.length
  } catch {
    // The API interceptor already shows the precise file or page error.
  } finally {
    if (transfer.value === controller) {
      transfer.value = undefined
      if (!preview.value) uploadName.value = ''
    }
  }
}
function choose(e: Event) {
  const input = e.target as HTMLInputElement
  void parse(input.files?.[0])
  input.value = ''
}
function pick() {
  selected.value = editing.value!.problems.map(id => ({ id, title: names.value[id] || `P${id}` }))
  picking.value = true
}
function usePicked() {
  if (selected.value.length > 20) return ElMessage.warning('最多选择 20 道练习')
  editing.value!.problems = selected.value.map(p => p.id)
  selected.value.forEach(p => { names.value[p.id] = p.title })
  picking.value = false
}
async function applyLesson() {
  const l = editing.value!
  if (parsing.value || saving.value || invalidUpload.value) return
  if (l.id === 'new' && !preview.value) return ElMessage.warning('请先上传课件')
  if (!l.title.trim()) return ElMessage.warning('请输入课时名称')
  if (course.value!.published && !(await confirm('保存后修改会立即对学生生效，确定继续吗？'))) return
  const next: Course = JSON.parse(JSON.stringify(course.value))
  const lessons = next.chapters[chapter.value].lessons
  if (l.id === 'new') lessons.push(l)
  else lessons.splice(lessons.findIndex(old => old.id === l.id), 1, l)
  await save(next, preview.value ? { target: l.id, stage: preview.value.stage } : undefined)
}
async function addChapter() {
  const chapters = course.value!.chapters
  chapters.push({ title: '', difficulty: 0, lessons: [] })
  await nextTick()
  const input = document.getElementById('chapter-name-' + (chapters.length - 1))
  input?.focus({ preventScroll: true })
  input?.scrollIntoView({ block: 'nearest' })
}
function reorder<T>(items: T[], from: number, to: number) {
  if (from >= 0 && to >= 0 && from < items.length && to < items.length) items.splice(to, 0, ...items.splice(from, 1))
}
type DragPosition = { chapter: number; index?: number }
let drag: DragPosition | undefined
const target = ref<DragPosition>()
function highlight(chapter: number, index?: number) {
  if (!drag) return
  if (drag.index === undefined) index = undefined
  if (target.value?.chapter === chapter && target.value.index === index) return
  target.value = { chapter, index }
}
function endDrag() {
  drag = undefined
  target.value = undefined
}
function drop(i: number, j?: number) {
  const list = course.value!.chapters
  if (!drag) return
  if (drag.index === undefined) reorder(list, drag.chapter, i)
  else {
    const [l] = list[drag.chapter].lessons.splice(drag.index, 1)
    list[i].lessons.splice(j ?? list[i].lessons.length, 0, l)
  }
  endDrag()
}
// 选中的端点优先，越过另一端时将其一起移到新档位。
function setBound(bound: 'difficulty_min' | 'difficulty_max', value: number) {
  const c = course.value!
  c[bound] = value
  if (c.difficulty_min > c.difficulty_max) c.difficulty_min = c.difficulty_max = value
}

const brief = computed(() => {
  const c = course.value
  if (!c) return ''
  const range = c.difficulty_min === c.difficulty_max ? `D${c.difficulty_min}` : `D${c.difficulty_min} 至 D${c.difficulty_max}`
  const chapters = c.chapters.map(ch => ch.difficulty ? `${ch.title}（D${ch.difficulty}）` : ch.title)
  return `请使用 $soj-narrated-course 为《${c.title}》制作一节中文有声 HTML 课件，难度 ${range}。\n${c.intro}\n章节：${chapters.join('、')}。\n涉及多个知识点时按工作坊组织，每个知识点和综合例题都包含例题分析、逐行板书、运行对照。先讲后写，安排思考倒计时和可重听的规律。沿用统一模板，校验并实测跳转、音轨和回看。使用米粒分步配音模板，交付含逐步朗读稿和图示的 HTML，不内嵌音频。代码尽量直读，公式按数学方式读，另附讲稿及可重建源码。`
})
</script>

<template>
  <PageShell v-if="course" v-loading="saving" aside-id="study-tools">
    <section class="card basics">
      <div class="head">
        <PageCrumbs :items="[{ label: '课程', to: '/courses' }, { label: course.title || '未命名课程', to: '/courses/' + course.id }, { label: '编辑课程' }]" />
        <StudyRailLink label="课程管理" />
      </div>
      <div class="heading">
        <h1>编辑课程</h1>
        <span class="status" :class="{ published: course.published }">{{ course.published ? '已发布' : '草稿' }}</span>
        <span v-if="dirty" class="unsaved" role="status">尚未保存</span>
      </div>
      <el-form class="teaching-form basic-fields" label-position="top" @submit.prevent>
        <el-form-item label="课程名称">
          <el-input v-model="course.title" placeholder="输入课程名称" maxlength="80" />
        </el-form-item>
        <el-form-item label="课程难度">
          <div class="range-fields">
            <CourseDifficultySelect
              label="起始难度" :model-value="course.difficulty_min"
              @update:model-value="setBound('difficulty_min', $event)"
            />
            <span>至</span>
            <CourseDifficultySelect
              label="结束难度" :model-value="course.difficulty_max"
              @update:model-value="setBound('difficulty_max', $event)"
            />
          </div>
        </el-form-item>
        <el-form-item label="课程简介" class="intro">
          <el-input
            v-model="course.intro" type="textarea" maxlength="500" show-word-limit
            :autosize="{ minRows: 2, maxRows: 6 }" placeholder="介绍适合的学生、学习目标或课程内容（选填）"
          />
        </el-form-item>
      </el-form>
    </section>

    <section class="card outline" aria-label="章节与课时">
      <div class="outline-head">
        <h2>章节与课时</h2>
        <span class="stats">{{ course.chapters.length }} 章 · {{ lessonCount }} 课时</span>
        <el-button
          class="study-icon-button add" :disabled="course.chapters.length >= 40"
          @click="addChapter"
        >
<Plus :size="16" />添加章节
</el-button>
      </div>
      <section
        v-for="(ch, i) in course.chapters" :key="i" class="chapter"
        :class="{ destination: target?.chapter === i && target.index === undefined }"
        @dragover.prevent="highlight(i)" @drop.prevent="drop(i)"
      >
        <header class="chapter-head">
          <span
            v-if="course.chapters.length > 1" draggable="true" class="grip" title="拖动章节"
            @dragstart="drag = { chapter: i }" @dragend="endDrag"
          ><GripVertical :size="16" /></span>
          <BookOpen v-else :size="18" class="chapter-icon" aria-hidden="true" />
          <label class="chapter-title" title="点击修改章节名称">
            <input
              :id="'chapter-name-' + i" v-model="ch.title" :aria-label="'第 ' + (i+1) + ' 章标题'"
              maxlength="80" placeholder="输入章节名称" @keydown.enter="!$event.isComposing && ($event.target as HTMLInputElement).blur()"
            />
            <Pencil :size="14" aria-hidden="true" />
          </label>
          <span class="stats">{{ ch.lessons.length }} 课时</span>
          <div class="chapter-difficulty">
            <span>难度</span>
            <CourseDifficultySelect v-model="ch.difficulty" :label="'第 ' + (i + 1) + ' 章难度'" inherit />
          </div>
          <el-button
            class="study-icon-button import" type="primary" link :disabled="lessonCount >= 120"
            @click="edit(i)"
          >
<Upload :size="15" />导入课时
</el-button>
          <CourseItemMenu
            v-if="course.chapters.length > 1" kind="章节" :title="ch.title || '未命名章节'" :index="i"
            :count="course.chapters.length" :removable="!ch.lessons.length"
            @move="reorder(course.chapters, i, $event)" @remove="course.chapters.splice(i, 1)"
          />
        </header>
        <div v-if="!ch.lessons.length" class="empty">本章暂无课时，点击“导入课时”添加 HTML 或 ZIP 课件。</div>
        <div
          v-for="(l, j) in ch.lessons" :key="l.id" class="lesson"
          :class="{ destination: target?.chapter === i && target.index === j }"
          @dragover.stop.prevent="highlight(i, j)" @drop.stop.prevent="drop(i, j)"
        >
          <span draggable="true" class="grip" title="拖动课时" @dragstart="drag = { chapter: i, index: j }" @dragend="endDrag">
            <GripVertical :size="16" />
          </span>
          <Presentation :size="17" class="lesson-icon" aria-hidden="true" />
          <RouterLink
            class="clink lesson-name" :to="`/courses/${course.id}/${l.id}`" target="_blank" rel="noopener" :title="'预览 ' + l.title"
          >
{{ l.title }}
</RouterLink>
          <span class="stats">{{ lessonSize(l) }}<template v-if="l.problems.length"> · {{ l.problems.length }} 道练习</template></span>
          <div class="lesson-actions">
            <el-button class="study-icon-button" link type="primary" title="编辑或替换课件" @click="edit(i, l)">
              <FilePenLine :size="15" />编辑
            </el-button>
            <button type="button" class="download" :aria-label="'下载' + l.title" title="下载课件原件" @click="courseApi.download(course.id, l)">
              <Download :size="16" />
            </button>
            <CourseItemMenu
              kind="课时" :title="l.title" :index="j" :count="ch.lessons.length" removable
              @move="reorder(ch.lessons, j, $event)" @remove="ch.lessons.splice(j, 1)"
            />
          </div>
        </div>
      </section>
    </section>

    <template #aside>
      <RailCard title="课程管理" class="aside-card">
        <div class="entry-actions">
          <el-button type="primary" :loading="saving" @click="save(course)">{{ course.published ? '保存课程' : '保存草稿' }}</el-button>
          <el-button v-if="!course.published" :disabled="saving" @click="publish">发布课程</el-button>
          <el-button @click="router.push('/courses/' + course.id)">查看课程</el-button>
          <el-button type="danger" :disabled="saving" @click="remove">删除课程</el-button>
        </div>
      </RailCard>
      <RailCard title="制作课件" class="aside-card">
        <div class="format"><FileCode2 :size="17" /><span>有声或单页课件</span><strong>HTML · 12 MiB</strong></div>
        <div class="format"><Archive :size="17" /><span>多页课件</span><strong>ZIP · 5 MiB</strong></div>
        <p class="study-rail-note">每课导入一个 HTML。分步配音由服务器生成，可在预览中切换音色。源码包无需上传。</p>
        <div class="brief"><CopyButton :text="brief" label="复制 Agent 制作要求" /></div>
      </RailCard>
    </template>
    <el-dialog v-model="open" :title="editing?.id === 'new' ? '导入课时' : '编辑课时'" width="min(1000px, 96vw)" top="4vh" destroy-on-close :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
      <template v-if="editing">
        <label class="drop" @dragover.prevent @drop.prevent="parse($event.dataTransfer?.files[0])">
          <input type="file" accept=".html,.zip" :disabled="parsing || saving" @change="choose" />
          <Upload :size="18" />
          <span>{{ uploadName || (editing.id === 'new' ? '选择或拖入 HTML / ZIP' : '选择文件替换课件，保留标题和关联') }}</span>
          <template v-if="parsing">
            <small role="status">{{ uploadPct < 100 ? `上传中 ${uploadPct}%` : '已上传，服务器校验中…' }}</small>
            <div class="soj-pbar" role="progressbar" aria-label="课件上传进度" :aria-valuenow="uploadPct" aria-valuemin="0" aria-valuemax="100">
              <i :style="{ width: uploadPct + '%' }" />
            </div>
          </template>
          <small v-else-if="preview" role="status">已校验暂存，保存时无需再次上传</small>
          <small v-else>HTML ≤ 12 MiB · ZIP ≤ 5 MiB</small>
        </label>
        <CoursePlayer v-if="preview" :key="preview.stage" :pages="preview.pages" :stage="preview.stage" />
        <el-form label-position="top" class="fields teaching-form">
          <el-form-item label="课时名称"><el-input v-model="editing.title" maxlength="80" /></el-form-item>
          <el-form-item label="知识点">
            <TagFilter :selected="editing.tags" @change="editing.tags = $event" />
            <span v-if="unmatched.length">未匹配，请手动选择：{{ unmatched.join('、') }}</span>
          </el-form-item>
          <el-form-item label="配套练习">
            <el-button @click="pick">选择题目</el-button>
            <span v-for="id in editing.problems" :key="id" class="pid">P{{ id }}</span>
          </el-form-item>
        </el-form>
      </template>
      <template #footer>
        <el-button :disabled="saving" @click="open = false">{{ parsing ? '取消上传' : '取消' }}</el-button>
        <el-button type="primary" :disabled="parsing || invalidUpload || (editing?.id === 'new' && !preview)" :loading="saving" @click="applyLesson">保存课时与课程</el-button>
      </template>
    </el-dialog>
    <el-dialog v-model="picking" title="配套练习" width="min(1080px, 96vw)" destroy-on-close>
      <ProblemPicker v-model="selected" />
      <template #footer><el-button type="primary" @click="usePicked">使用已选题目</el-button></template>
    </el-dialog>
  </PageShell>
  <el-empty v-else-if="failed" description="无法打开课程" />
</template>

<style scoped>
.basics, .outline {
  container: editor / inline-size;
  padding: var(--soj-sp-20) var(--soj-sp-24);
}
.heading, .status, .outline-head, .chapter-head, .chapter-title, .lesson-actions,
.grip, .download, .format, .drop {
  display: flex;
  align-items: center;
}
.heading { flex-wrap: wrap; gap: var(--soj-sp-8) var(--soj-sp-12); margin: var(--soj-sp-10) 0 var(--soj-sp-16); }
h1, h2 { margin: 0; line-height: 1.4; color: var(--soj-heading); }
h1 { font-size: var(--soj-fs-22); font-weight: var(--soj-fw-heavy); }
h2 { font-size: var(--soj-fs-18); }
.status {
  gap: var(--soj-sp-6);
  color: var(--soj-warning-deep);
  background: var(--soj-tle-bg);
  font-weight: var(--soj-fw-emphasis);
  font-size: var(--soj-fs-12);
  padding: var(--soj-sp-4) var(--soj-sp-10);
  border-radius: var(--soj-radius-pill);
}
.status::before { content: ''; background: currentColor; width: 6px; height: 6px; border-radius: 50%; }
.status.published { color: var(--soj-success-deep); background: var(--soj-ac-bg); }
.unsaved { color: var(--soj-warning-deep); font-size: var(--soj-fs-13); margin-left: auto; }
.basic-fields {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(330px, 39%);
  gap: var(--soj-sp-16) var(--soj-sp-20);
}
.basic-fields :deep(.el-form-item) { min-width: 0; margin: 0; }
.basic-fields :deep(.el-form-item__label) { margin-bottom: var(--soj-sp-6); }
.intro { grid-column: 1 / -1; }
.intro :deep(.el-textarea__inner) { padding: var(--soj-sp-8) var(--soj-sp-12); padding-right: 72px; line-height: 1.6; }
.range-fields, .chapter-difficulty {
  display: grid;
  align-items: center;
  gap: var(--soj-sp-10);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
}
.range-fields { width: 100%; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); }
.chapter-difficulty { flex: none; margin-left: auto; grid-template-columns: auto 144px; }

.outline { margin-top: var(--soj-sp-16); }
.outline-head { gap: var(--soj-sp-12); flex-wrap: wrap; margin-bottom: var(--soj-sp-16); }
.stats { flex: none; font-size: var(--soj-fs-13); color: var(--soj-ink-3); font-variant-numeric: tabular-nums; white-space: nowrap; }
.add { margin-left: auto; height: 34px; padding-inline: var(--soj-sp-14); }
.chapter {
  border: 1px solid var(--soj-line-2);
  border-radius: var(--el-border-radius-base);
  overflow: hidden;
}
.chapter.destination { border-color: var(--soj-blue); }
.chapter + .chapter { margin-top: var(--soj-sp-16); }
.chapter-head {
  gap: var(--soj-sp-12);
  padding: var(--soj-sp-10) var(--soj-sp-16);
  background: var(--soj-surface-2);
}
.chapter-icon { flex: none; color: var(--soj-blue); }
.chapter-title {
  cursor: text;
  min-width: 0;
  gap: var(--soj-sp-8);
  border-radius: var(--el-border-radius-small);
  padding: var(--soj-sp-4) var(--soj-sp-8);
  margin-left: calc(-1 * var(--soj-sp-8));
  color: var(--soj-ink-3);
}
.chapter-title input {
  field-sizing: content;
  width: auto;
  min-width: 2em;
  max-width: min(100%, 32em);
  text-overflow: ellipsis;
  font-family: inherit;
  font-weight: var(--soj-fw-bold);
  font-size: var(--soj-fs-body);
  line-height: 24px;
  padding: 0;
  border: 0;
  outline: none;
  color: var(--soj-heading);
  background: transparent;
}
.chapter-title input::placeholder { color: var(--soj-ink-3); font-weight: var(--soj-fw-regular); }
.chapter-title svg { flex: none; }
.chapter-title:hover { color: var(--soj-blue); background: var(--soj-blue-soft); }
.chapter-title:focus-within { flex: 1; background: var(--soj-card); box-shadow: 0 0 0 1px var(--soj-blue); }
.chapter-title:focus-within input { flex: 1; max-width: none; }
.chapter-title:focus-within svg { display: none; }
.chapter-head .import { flex: none; margin-left: var(--soj-sp-6); min-height: 32px; }
.chapter-head .stats { color: var(--soj-ink-3); }
.empty, .lesson { border-top: 1px solid var(--soj-line); padding: var(--soj-sp-12) var(--soj-sp-16); }
.empty { text-align: center; padding-block: var(--soj-sp-24); color: var(--soj-ink-3); font-size: var(--soj-fs-14); line-height: 1.6; }
.lesson {
  display: grid;
  grid-template-columns: 18px 18px minmax(0, 1fr) auto auto;
  align-items: center;
  gap: var(--soj-sp-4) var(--soj-sp-12);
}
.lesson.destination { box-shadow: inset 3px 0 var(--soj-blue); background: var(--soj-blue-soft); }
.lesson:hover, .lesson:focus-within { background: color-mix(in srgb, var(--soj-blue) 2%, var(--soj-card)); }
.grip { flex: none; cursor: grab; color: var(--soj-ink-3); opacity: .68; width: 18px; min-height: 30px; justify-content: center; }
.grip:active { cursor: grabbing; }
.grip:hover { color: var(--soj-blue); opacity: 1; }
.lesson-icon { color: var(--soj-blue); }
a.lesson-name { justify-self: start; color: var(--soj-heading); font-size: var(--soj-fs-body); font-weight: var(--soj-fw-emphasis); line-height: 1.5; overflow-wrap: anywhere; }
.lesson-name:hover, .lesson-name:focus-visible { color: var(--soj-blue); }
.lesson-actions { gap: var(--soj-sp-6); padding-left: var(--soj-sp-12); }
.lesson-actions .el-button { margin-right: var(--soj-sp-4); min-height: 32px; }
.download { cursor: pointer; justify-content: center; width: 32px; height: 32px; padding: 0; border: none; border-radius: var(--el-border-radius-small); color: var(--soj-ink-3); background: transparent; }
.download:hover, .download:focus-visible { color: var(--soj-blue); background: var(--soj-blue-soft); }

.format { gap: var(--soj-sp-8); color: var(--soj-ink-2); font-size: var(--soj-fs-14); }
.format svg { color: var(--soj-blue); }
.format strong { margin-left: auto; font-size: var(--soj-fs-12); letter-spacing: .04em; color: var(--soj-ink-3); }
.format + .format { margin-top: var(--soj-sp-12); }
.format + p { margin-top: var(--soj-sp-14); }
.brief { border-top: 1px solid var(--soj-line); margin-top: var(--soj-sp-12); padding-top: var(--soj-sp-12); }
.brief :deep(.el-button) { padding: 0; }
.fields { margin-top: var(--soj-sp-16); }
.pid { margin-left: var(--soj-sp-8); }
.drop {
  flex-wrap: wrap;
  gap: var(--soj-sp-8);
  cursor: pointer;
  position: relative;
  background: var(--soj-blue-soft);
  color: var(--soj-blue);
  padding: var(--soj-sp-20);
  justify-content: center;
  border: 1px dashed var(--soj-blue-line);
  border-radius: var(--el-border-radius-base);
  margin-bottom: var(--soj-sp-16);
  overflow-wrap: anywhere;
}
.drop input { position: absolute; width: 1px; height: 1px; opacity: 0; }
.drop .soj-pbar { flex-basis: 100%; }
.drop span { min-width: 0; }
.drop:focus-within { outline: 2px solid var(--soj-blue); }

@media (max-width: 600px) {
  .basics, .outline { padding: var(--soj-sp-16); }
}
@container editor (max-width: 620px) {
  .basic-fields { grid-template-columns: minmax(0,1fr); gap: var(--soj-sp-12); }
  .range-fields { gap: var(--soj-sp-6); }
  .chapter-head {
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr) auto;
    gap: var(--soj-sp-6);
    padding: var(--soj-sp-8) var(--soj-sp-12);
  }
  .chapter-title { justify-self: start; max-width: 100%; }
  .chapter-title:focus-within { justify-self: stretch; }
  .chapter-difficulty { grid-area: 2 / 1 / 3 / 3; margin: 0; grid-template-columns: auto minmax(0, 144px); justify-content: start; }
  .chapter-head .import { grid-area: 2 / 3; justify-self: end; margin: 0; }
  .chapter-head .stats { display: none; }
  .chapter-head :deep(.el-dropdown) { grid-area: 1 / 3; justify-self: end; }
}
@container editor (max-width: 540px) {
  .chapter-head .grip { width: 14px; }
  .chapter-title { gap: var(--soj-sp-4); }
  .chapter-title:focus-within { margin-left: 0; }
  .lesson { padding: var(--soj-sp-10) var(--soj-sp-8); grid-template-columns: 16px minmax(0,1fr) auto; column-gap: var(--soj-sp-8); }
  .lesson-icon { display: none; }
  .lesson-name { grid-column: 2; display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  .lesson .stats { grid-column: 2; }
  .lesson-actions { grid-area: 1 / 3 / 3; padding: 0; gap: 0; }
  .lesson .grip { grid-row: 1 / 3; }
  .outline-head { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--soj-sp-4); }
  .outline-head .stats { grid-column: 1; }
  .add { grid-area: 1 / 2 / 3; }
  .lesson-actions .el-button :deep(svg) { display: none; }
}
@container editor (max-width: 345px) {
  .chapter-head .import :deep(svg), .chapter-difficulty > span { display: none; }
  .chapter-difficulty { grid-template-columns: minmax(0, 144px); }
  .chapter-title { margin-left: 0; padding-inline: var(--soj-sp-4); }
  .lesson-actions .el-button { margin-right: 0; }
  .lesson { column-gap: var(--soj-sp-4); }
}
@container editor (max-width: 280px) {
  .chapter-title svg { display: none; }
}
</style>
