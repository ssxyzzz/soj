<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RouterLink, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'

import { CalendarDays, ClipboardList, GripVertical, LockKeyhole, Pin, Plus, UsersRound } from 'lucide-vue-next'
import TierBadge from '@/components/TierBadge.vue'
import StudyMark from '@/components/study/StudyMark.vue'
import StudyToolbar from '@/components/study/StudyToolbar.vue'
import { classApi } from '@/api'
import PageShell from '@/components/PageShell.vue'
import RailCard from '@/components/RailCard.vue'
import { useUserStore } from '@/stores/user'
import { fmtDay } from '@/utils/format'
import { studySummary } from '@/utils/study'
import { useStudyFilters } from '@/composables/useStudyFilters'
import type { ClassCard } from '@/types'

const router = useRouter()
const userStore = useUserStore()

const list = ref<ClassCard[]>([])
const loading = ref(true)
const filters = [
  { value: 'joined', label: '我的班级' },
  { value: 'all', label: '全部班级' },
]
const { scope, query } = useStudyFilters(filters.map(f => f.value), 'joined')
const invite = ref<{ focus: () => void }>()
function focusInvite() {
  invite.value?.focus()
  document.getElementById('class-invite')?.scrollIntoView({ block: 'center' })
}
const joinedCount = computed(() => list.value.filter(c => c.joined).length)
const shown = computed(() => {
  const q = query.value.trim().toLowerCase()
  return list.value.filter(c => {
    if (scope.value === 'joined' && !c.joined) return false
    return c.name.toLowerCase().includes(q)
  })
})
const showCreate = ref(false)
const creating = ref(false)
const createForm = reactive({ name: '', intro: '', private: false })
const joinCode = ref('')
const joining = ref(false)

// 置顶与拖拽排序（2026-10-26 v0.22）：个人视角 marks（POST /me/classes/marks 持久化）——
// 仅已入班的卡可置顶/拖动；置顶优先（置顶组内按 pins 序），置顶卡不可拖出置顶组、
// 非置顶卡不可拖入置顶组，组内互相拖动随意；拖完（drop/dragend）整序落库。
const pins = ref<number[]>([])
const dragId = ref<number | null>(null)
const armedId = ref<number | null>(null)

const isPinned = (id: number) => pins.value.includes(id)

function saveMarks() {
  const order = list.value.filter((c) => c.joined).map((c) => c.id)
  const p = list.value.filter((c) => c.joined && isPinned(c.id)).map((c) => c.id)
  pins.value = p
  classApi.saveMarks(p, order).catch(load)
}

function togglePin(c: ClassCard) {
  const i = pins.value.indexOf(c.id)
  if (i >= 0) pins.value.splice(i, 1)
  else pins.value.unshift(c.id) // 新置顶排置顶组最前
  resort()
  saveMarks()
}

// 置顶组按 pins 序在前；非置顶保持原相对顺序（稳定排序）
function resort() {
  const idx = new Map(pins.value.map((id, i) => [id, i] as const))
  list.value = [...list.value].sort((a, b) => {
    const pa = idx.has(a.id) ? 0 : 1
    const pb = idx.has(b.id) ? 0 : 1
    if (pa !== pb) return pa - pb
    if (pa === 0) return (idx.get(a.id) ?? 0) - (idx.get(b.id) ?? 0)
    return 0
  })
}

// 拖拽仅从六点手柄发起（避免整卡误拖/文本不可选）：手柄 mousedown 挂 armed，卡片才 draggable
function armDrag(c: ClassCard) {
  if (c.joined) armedId.value = c.id
}
function disarm() {
  armedId.value = null
}

function onDragstart(c: ClassCard, e: DragEvent) {
  if (armedId.value !== c.id || !c.joined) {
    e.preventDefault()
    return
  }
  dragId.value = c.id
  e.dataTransfer?.setData('text/plain', String(c.id))
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}

function onDragover(c: ClassCard, e: DragEvent) {
  if (dragId.value == null || !c.joined || c.id === dragId.value) return
  const from = list.value.findIndex((x) => x.id === dragId.value)
  const to = list.value.findIndex((x) => x.id === c.id)
  if (from < 0 || to < 0) return
  // 置顶优先：置顶卡拖不进非置顶区、非置顶卡拖不进置顶区（跨组直接忽略）
  if (isPinned(list.value[from].id) !== isPinned(c.id)) return
  e.preventDefault()
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
  if (from === to) return
  list.value.splice(to, 0, list.value.splice(from, 1)[0])
}

// drop 与 dragend 都会到这：只提交一次
function commitDrag() {
  if (dragId.value == null) return
  dragId.value = null
  disarm()
  saveMarks()
}

const canCreate = () => userStore.token && userStore.can('class.create')

async function load() {
  loading.value = true
  try {
    list.value = await classApi.list()
    pins.value = list.value.filter((c) => c.pinned).map((c) => c.id)
  } finally {
    loading.value = false
  }
}

async function create() {
  if (!createForm.name.trim()) {
    ElMessage.warning('请输入班级名称')
    return
  }
  creating.value = true
  try {
    const r = await classApi.create(createForm.name.trim(), createForm.intro.trim(), createForm.private)
    ElMessage.success(`班级创建成功，邀请码 ${r.invite_code}`)
    showCreate.value = false
    createForm.name = ''
    createForm.intro = ''
    createForm.private = false
    await load()
    router.push(`/classes/${r.id}`)
  } finally {
    creating.value = false
  }
}

async function joinByCode() {
  if (!joinCode.value.trim()) {
    ElMessage.warning('请输入邀请码')
    return
  }
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    router.push({ path: '/login', query: { redirect: '/classes' } })
    return
  }
  joining.value = true
  try {
    const r = await classApi.joinByCode(joinCode.value.trim())
    ElMessage.success(`已加入「${r.name}」`)
    joinCode.value = ''
    router.push(`/classes/${r.class_id}`)
  } finally {
    joining.value = false
  }
}

const joinTarget = ref<ClassCard | null>(null)
const showJoin = ref(false)
const joinTargetCode = ref('')
const joiningTarget = ref(false)

// 标题链接目标（v0.39 链接化）：与整卡点击同口径
function classHref(c: ClassCard) {
  return `/classes/${c.id}`
}

function openJoin(c: ClassCard) {
  if (!userStore.token) {
    ElMessage.warning('请先登录')
    router.push({ path: '/login', query: { redirect: '/classes' } })
    return
  }
  joinTarget.value = c
  joinTargetCode.value = ''
  showJoin.value = true
}

async function joinTargetSubmit() {
  if (!joinTarget.value) return
  joiningTarget.value = true
  try {
    await classApi.join(joinTarget.value.id, joinTargetCode.value)
    ElMessage.success(`已加入「${joinTarget.value.name}」`)
    showJoin.value = false
    await load()
  } finally {
    joiningTarget.value = false
  }
}

onMounted(load)
</script>

<template>
  <PageShell aside-id="study-tools">
    <div class="page-head">
      <div class="head">
        <div class="kicker">Classes</div>
        <StudyRailLink label="邀请码加入" />
      </div>
      <h1 class="page-title">
        班级<small>我的班级 {{ joinedCount }} 个 · 全部班级 {{ list.length }} 个</small>
      </h1>
    </div>
    <StudyToolbar v-model="scope" v-model:query="query" :filters="filters" label="班级范围" :matches="shown.length" placeholder="搜索班级名称" />
    <div v-loading="loading" class="classes">
      <el-empty v-if="!loading && scope === 'joined' && !joinedCount" description="你还没有加入班级" :image-size="70">
        <div class="button-row">
          <el-button size="small" @click="query = ''; scope = 'all'">查看全部班级</el-button>
          <el-button size="small" type="primary" @click="focusInvite">邀请码加入</el-button>
        </div>
      </el-empty>
      <el-empty v-else-if="!loading && !shown.length" :description="list.length ? '没有符合条件的班级' : '暂时没有班级，可使用邀请码加入'" :image-size="70">
        <el-button v-if="list.length" size="small" @click="query = ''; scope = 'all'">查看全部班级</el-button>
      </el-empty>
      <article
        v-for="c in shown"
        :key="c.id"
        class="card study-card classroom"
        :class="{ dragging: dragId === c.id }"
        :draggable="armedId === c.id"
        @dragstart="onDragstart(c, $event)"
        @dragover="onDragover(c, $event)"
        @drop="commitDrag"
        @dragend="commitDrag"
        @click="router.push(classHref(c))"
      >
        <div class="class-head">
          <div class="identity">
            <StudyMark kind="class" />
            <h2><RouterLink :to="classHref(c)" :title="c.name" class="clink" draggable="false" @click.stop>{{ c.name }}</RouterLink></h2>
            <TierBadge v-if="c.difficulty" class="class-tier" :tier="c.difficulty" />
          </div>
          <div class="identity-tags">
            <span v-if="c.private" class="private"><LockKeyhole :size="12" />私密</span>
            <span v-if="c.joined" class="joined">我的班级</span>
            <el-button v-else type="primary" link size="small" @click.stop="openJoin(c)">加入班级</el-button>
          </div>
          <button
            v-if="c.joined" type="button"
            class="pin-btn" :class="{ on: isPinned(c.id) }"
            :aria-pressed="isPinned(c.id)" :aria-label="`${isPinned(c.id) ? '取消置顶' : '置顶'}${c.name}`"
            :title="isPinned(c.id) ? '取消置顶' : '置顶'"
            @click.stop="togglePin(c)"
          >
            <Pin :size="17" />
          </button>
        </div>
        <p class="class-intro">{{ studySummary(c.intro) || '暂无简介' }}</p>
        <div class="class-foot">
          <div class="study-meta">
            <span><UsersRound aria-hidden="true" />{{ c.member_count }} 名成员</span>
            <span><ClipboardList aria-hidden="true" />{{ c.assignment_count }} 份作业</span>
            <time :datetime="c.created_at" title="创建日期"><CalendarDays aria-hidden="true" />{{ fmtDay(c.created_at) }}</time>
          </div>
          <span
            v-if="c.joined" class="study-grip" title="拖动调整班级顺序"
            @mousedown="armDrag(c)" @mouseup="disarm" @click.stop
          ><GripVertical :size="17" /></span>
        </div>
      </article>
    </div>

    <template #aside>
      <RailCard v-if="canCreate()" title="班级管理" class="aside-card">
        <el-button type="primary" class="rail-action study-icon-button" @click="showCreate = true"><Plus :size="16" />创建班级</el-button>
      </RailCard>
      <RailCard id="class-invite" title="邀请码加入" class="aside-card">
        <form class="invite-form" @submit.prevent="joinByCode">
          <el-input ref="invite" v-model="joinCode" placeholder="输入 4 位邀请码" aria-label="班级邀请码" maxlength="4" />
          <el-button :loading="joining" native-type="submit">加入</el-button>
        </form>
        <p class="study-rail-note">请向老师索取邀请码，私密班级也可凭码加入。</p>
      </RailCard>
      <RailCard title="班级说明" class="aside-card">
        <p class="study-rail-note">加入班级后可查看作业、考试和课堂 PK。私密班级仅对成员和有查看权限的用户可见。</p>
        <p class="study-rail-note">点击图钉可置顶常用班级，拖动右下角的手柄可在同组内排序。</p>
      </RailCard>
    </template>

    <el-dialog
      v-model="showJoin"
      :title="`加入 ${joinTarget?.name ?? ''}`"
      width="460"
      @closed="joinTarget = null"
    >
      <el-input v-model="joinTargetCode" aria-label="邀请码" placeholder="输入老师提供的 4 位邀请码" maxlength="4" @keyup.enter="joinTargetSubmit" />
      <template #footer>
        <el-button @click="showJoin = false">取消</el-button>
        <el-button type="primary" :loading="joiningTarget" @click="joinTargetSubmit">加入</el-button>
      </template>
    </el-dialog>
  </PageShell>

  <el-dialog v-model="showCreate" title="创建班级" width="560">
    <el-form label-position="top">
      <el-form-item label="班级名称" required>
        <el-input v-model="createForm.name" maxlength="64" placeholder="如：初二 3 班信息组" />
      </el-form-item>
      <el-form-item label="班级简介">
        <el-input v-model="createForm.intro" type="textarea" :rows="3" placeholder="选填" />
      </el-form-item>
      <el-form-item label="可见性">
        <el-radio-group v-model="createForm.private">
          <el-radio-button :value="false">公开</el-radio-button>
          <el-radio-button :value="true">私密</el-radio-button>
        </el-radio-group>
        <p class="visibility-note">{{ createForm.private ? '私密班级仅对成员可见，学生凭邀请码加入。' : '公开班级会出现在班级列表中，学生凭邀请码加入。' }}</p>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="showCreate = false">取消</el-button>
      <el-button type="primary" :loading="creating" @click="create">创建</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.classes {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 360px), 1fr));
  gap: var(--soj-sp-16);
}

.classes .el-empty { grid-column: 1 / -1; }
.classroom {
  padding: var(--soj-sp-16) var(--soj-sp-20);
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: var(--soj-sp-12);
  container-type: inline-size;
}

.class-head, .class-foot, .identity, .identity-tags, .identity-tags > span {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
}

.class-head, .class-foot {
  position: relative;
  flex-wrap: wrap;
}

.class-head { flex-wrap: nowrap; }
.class-tier { flex: none; }
.class-head:has(.pin-btn), .class-foot:has(.study-grip) { padding-right: var(--soj-sp-32); }
.identity { min-width: 0; gap: var(--soj-sp-10); }
.identity .study-mark { width: 34px; height: 34px; }
.identity h2 {
  font-size: var(--soj-fs-20);
  color: var(--soj-heading);
  font-weight: var(--soj-fw-heavy);
  margin: 0;
  line-height: 1.4;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.identity-tags {
  flex: none;
  margin-left: auto;
  flex-wrap: wrap;
  gap: var(--soj-sp-6);
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-emphasis);
  overflow-wrap: anywhere;
}

.identity-tags > span {
  gap: var(--soj-sp-4);
  border-radius: var(--soj-radius-pill);
  padding: var(--soj-sp-4) var(--soj-sp-8);
}

.private { color: var(--soj-warning-deep); background: var(--soj-tle-bg); }
.joined { color: var(--soj-blue-deep); background: var(--soj-blue-soft); }
.pin-btn, .study-grip {
  position: absolute;
  right: 0;
  top: 50%;
  transform: translateY(-50%);
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  padding: 0;
}

.pin-btn {
  border-radius: var(--el-border-radius-base);
  color: var(--soj-ink-3);
  background: transparent;
  border: 0;
  cursor: pointer;
}

.pin-btn:hover, .pin-btn.on { color: var(--soj-blue); background: var(--soj-blue-soft); }
.pin-btn.on svg { fill: currentColor; }
.pin-btn svg { transform: rotate(35deg); }
.class-intro {
  font-size: var(--soj-fs-14);
  color: var(--soj-ink-2);
  line-height: 1.65;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
  overflow: hidden;
  overflow-wrap: anywhere;
  margin: 0;
}

.class-intro:empty { display: none; }
.class-foot { margin-top: auto; min-height: 24px; }
.study-meta { gap: var(--soj-sp-4) var(--soj-sp-14); }
.study-meta > * { gap: var(--soj-sp-4); white-space: nowrap; }
.study-meta svg { width: 14px; height: 14px; }

.invite-form { display: flex; align-items: center; gap: var(--soj-sp-8); margin-bottom: var(--soj-sp-10); }
.invite-form .el-input { min-width: 0; }
.visibility-note {
  flex-basis: 100%;
  margin: var(--soj-sp-6) 0 0;
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  line-height: 1.6;
}

@media (max-width: 600px) {
  .classroom { padding: var(--soj-sp-16); }
}

@container (max-width: 330px) {
  .class-head { flex-wrap: wrap; }
  .identity { width: 100%; }
  .pin-btn { top: 17px; }
  .identity-tags { margin-left: 0; }
  .study-meta { gap: var(--soj-sp-4) var(--soj-sp-10); }
}
</style>
