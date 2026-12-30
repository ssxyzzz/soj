<script setup lang="ts">
// 建题/编辑题目共用表单：字段、布局与校验单一来源。
// 布局为单 el-form 跨主/右两列（统一校验与 payload），卡片只是字段分组容器：
// 主列三卡 = 题目身份（标题 · 题目类型 · 状态[隐藏 / 标重复]）/ 分类（知识点·标签·难度
// 页签三合一，直接点选）/ 题面；
// 右列三卡 = 发布（含完成度清单）/ 测试数据 / 评测参数；<992px 折单列。
// 视觉基准 private_doc/preview/soj-problem-form-redesign.html。
// 提交动作 emit 给调用方——新增 = POST /problems 一次交齐；
// 编辑 = statement / meta / testdata 分步（编辑模式的 zip 为可选的整包替换）。
import { computed, reactive, ref } from 'vue'
import { UploadFilled } from '@element-plus/icons-vue'
import type { UploadUserFile } from 'element-plus'
import { ElMessage } from 'element-plus'

import { downloadFile } from '@/api/download'
import { problemApi } from '@/api'

import MdEditor from '@/components/MdEditor.vue'
import ObjectiveEditor from '@/components/ObjectiveEditor.vue'
import PageCrumbs from '@/components/PageCrumbs.vue'
import type { CrumbItem } from '@/utils/crumbs'
import PageShell from '@/components/PageShell.vue'
import TierBadge from '@/components/TierBadge.vue'
import TagFilter from '@/components/problem/TagFilter.vue'
import { useLevelsStore } from '@/stores/levels'
import { useMetaTreeStore } from '@/stores/metaTree'
import { useTagTreeStore } from '@/stores/tagtree'
import { MAX_CONTENT_BYTES, contentBytes } from '@/utils/md'
import { useUserStore } from '@/stores/user'
import type { ObjectiveKind, ObjectiveQuestionDraft } from '@/types'

export interface ProblemFormPayload {
  meta_tag_ids?: number[] // 标签树节点（2026-10-25 双树）
  title: string
  type: 'default' | 'objective' | 'function' | 'interactive' // 题目类型（v0.9）：客观题走 question；函数题带 driver/template（v0.9.1）；交互题带 interactor（v0.9.2）
  difficulty: number // 难度 1–10（v0.11，缺省 D3）
  time_limit_ms: number
  memory_limit_mb: number
  compare: string
  float_tolerance: number
  statement: string
  file_io_name: string
  tag_ids: number[]
  challenge_time_sec: number // 挑战时长秒（v0.23；0 = 按难度×5min 默认）
  video_url: string // 答案解析视频链接（v0.23；B 站/直链 mp4，可空）
  stage: string | null // 已暂存数据 zip 的凭据（v0.97.15 选包即传，确认时引用；null = 无新数据）
  checker: File | null
  questions: ObjectiveQuestionDraft[] | null
  driver: File | null // 函数题驱动器（v0.9.1）
  template: File | null // 函数题学生端模板（可选）
  interactor: File | null // 交互题交互器（v0.9.2）
  hidden: boolean // 隐藏：无权限的用户看不到本题（建题即隐藏 / 编辑页随保存切换）
  duplicate: boolean // 标重复：重复题，学生端不可见（与隐藏同构，可同时为真）
}

const props = withDefaults(
  defineProps<{
    mode: 'create' | 'edit'
    crumbs?: CrumbItem[]
    saving?: boolean
    confirmText?: string // 管理卡主按钮文案（确认创建/确认修改）
    initial?: Partial<Omit<ProblemFormPayload, 'zip' | 'checker' | 'question'>> & {
      questions?: {
        stem?: string
        kind: ObjectiveKind
        options?: string[]
        answer?: number[]
        blanks?: { accept: string[]; case_sensitive?: boolean }[]
        explanation?: string
        score?: number
      }[]
      meta_tag_ids?: number[] // 标签树节点（2026-10-25 双树，编辑回填）
    }
    fileIOHint?: { input: string; output: string } // 编辑模式：现行文件 IO 实际文件名
    pid?: number // 编辑模式：题目 ID（「下载数据」按钮拼下载地址用）
    hasData?: boolean // 编辑模式：题目已配置测试数据（绿勾提示 + 「下载数据」入口）
  }>(),
  {
    saving: false,
    confirmText: '确认创建',
    initial: () => ({}),
    fileIOHint: undefined,
    pid: undefined,
    crumbs: undefined,
    hasData: false,
  },
)

const emit = defineEmits<{
  (e: 'submit', p: ProblemFormPayload): void
  (e: 'cancel'): void
}>()

// initial 仅在挂载时读取一次；编辑页以路由承载，重进即重挂
const userStore = useUserStore()

// 下载数据：有「下载数据」权限位且已有题目（编辑模式）时展示于测试数据卡头右侧
const canDownloadData = computed(() => !!props.pid && userStore.can('problem.data.download'))

async function downloadData() {
  if (!props.pid) return
  // 兜底名与服务端 Content-Disposition 同格式（problem - ID - 标题.zip）
  await downloadFile(`/problems/${props.pid}/testdata/download`, `problem - ${props.pid} - ${form.title || 'untitled'}.zip`)
}

const form = reactive({
  title: props.initial.title ?? '',
  type: (props.initial.type === 'objective'
    ? 'objective'
    : props.initial.type === 'function'
      ? 'function'
      : props.initial.type === 'interactive'
        ? 'interactive'
        : 'default') as 'default' | 'objective' | 'function' | 'interactive',
  difficulty: props.initial.difficulty ?? 3,
  meta_tag_ids: props.initial.meta_tag_ids ?? [],
  time_limit_ms: props.initial.time_limit_ms ?? 1000,
  memory_limit_mb: props.initial.memory_limit_mb ?? 256,
  compare: props.initial.compare ?? 'exact',
  float_tolerance: props.initial.float_tolerance ?? 0.0001,
  file_io_name: props.initial.file_io_name ?? '',
  tag_ids: props.initial.tag_ids ?? [],
  challenge_time_sec: props.initial.challenge_time_sec ?? 0,
  video_url: props.initial.video_url ?? '',
  hidden: props.initial.hidden ?? false,
  duplicate: props.initial.duplicate ?? false,
})

// 题面拆出主表单 reactive（v0.65 输入热路径）：整段 markdown 每击键写入 form.statement
// 会令整个 39KB 表单（tooltip/上传卡/标签选择器全量）逐键重渲——独立 ref 后每次
// 击键只触发题面就绪徽标两处 computed，表单其余子树静默；校验/保存处合并读取
const statement = ref(props.initial.statement ?? '')

// 时限输入以秒为单位（站点展示口径统一用 s），提交/存储仍为毫秒
const timeLimitSec = computed({
  get: () => form.time_limit_ms / 1000,
  set: (sec: number) => {
    form.time_limit_ms = Math.round(sec * 1000)
  },
})

const tagStore = useTagTreeStore()
tagStore.ensure()
// 难度档展示名（默认与等级名相同，root 后台可改；选择器不再用 D1~D10 描述）
const levels = useLevelsStore()
levels.ensure()
// 标签树（分类页签「标签」与卡底摘要的名字解析）
const metaStore = useMetaTreeStore()
metaStore.ensure()
// 空树时展示「管理员尚未配置标签树」占位
const tagTreeEmpty = computed(() => !tagStore.nodes.length)
// 标签必填（建题同标题必填口径）；空树无从选择不拦截，编辑存量无标签题也不强制补挂
const tagsRequired = computed(() => props.mode === 'create' && !tagTreeEmpty.value)

// 分类页签：知识点 / 标签 / 难度 三合一入口，一次只展开一个选择器
const catTab = ref<'knowledge' | 'meta' | 'difficulty'>('knowledge')

const knowledgeNames = computed(() => form.tag_ids.map((id) => tagStore.nameOf(id)))
const metaNames = computed(() => form.meta_tag_ids.map((id) => metaStore.nameOf(id)))
const difficultyName = computed(() => levels.difficultyNameOf(form.difficulty))
// 难度提示（2026-10-26）：读后台「难度等级」逐档说明（与题库说明卡同源），不再本地写死；空档不显示
const difficultyHint = computed(() => levels.difficultyNoteOf(form.difficulty))

// 标签卡片流点选回调：整体替换 tag_ids（数组顺序即点选顺序）
function onTagsChange(ids: number[]) {
  form.tag_ids = ids
}

// 标签打标点选回调（2026-10-25 双树）：整体替换 meta_tag_ids
function onMetaTagsChange(ids: number[]) {
  form.meta_tag_ids = ids
}

// 题目类型下拉回调：创建后不可更改（编辑模式 select 禁用）
function changeType(v: string) {
  form.type =
    v === 'objective' || v === 'function' || v === 'interactive' ? v : 'default'
}

// 发布卡完成度清单（只做展示，拦截仍以 payload() 校验为准）
const catReady = computed(() => !tagsRequired.value || form.tag_ids.length > 0)
const statementReady = computed(() =>
  form.type === 'objective' ? objQuestions.value.length > 0 : !!statement.value.trim(),
)
const statementNote = computed(() =>
  form.type === 'objective'
    ? `客观题 · 小题 ${objQuestions.value.length} 道`
    : statement.value.trim()
      ? `题面已编辑（约 ${statement.value.length} 字）`
      : '题面未填写',
)

const fileList = ref<UploadUserFile[]>([])
const checkerList = ref<UploadUserFile[]>([])
const driverList = ref<UploadUserFile[]>([])
const templateList = ref<UploadUserFile[]>([])
const interactorList = ref<UploadUserFile[]>([])

function oneFile(files: UploadUserFile[]): File | null {
  const f = files[0]
  return (f?.raw as File) ?? null
}

function onCheckerChange(_file: UploadUserFile, files: UploadUserFile[]) {
  checkerList.value = files.slice(-1)
}

function onCheckerRemove(_file: UploadUserFile, files: UploadUserFile[]) {
  checkerList.value = files
}

function checkerFile(): File | null {
  const f = checkerList.value[0]
  return (f?.raw as File) ?? null
}

// ---- 数据 zip 暂存上传（v0.97.15）：选包即传、确认才生效 ----
// 大包直传曾把建题/编辑请求拖成分钟级整页遮罩（生产 22MB 包实测白屏卡死）；
// 剥离出提交路径后上传自带实时进度、页面全程可操作，确认只剩秒级落库。
const zipUp = reactive({
  state: 'idle' as 'idle' | 'uploading' | 'done' | 'error',
  pct: 0,
  stage: '', // 服务端暂存凭据（确认时随表单提交）
  name: '',
  size: 0,
  err: '',
})
let zipUpSeq = 0 // 换包重传时作废旧响应（慢链路上先选 A 再换 B，A 的迟到结果不覆盖 B）

function onZipChange(_file: UploadUserFile, files: UploadUserFile[]) {
  // 只保留最新选择的一个 zip，选定即上传暂存
  fileList.value = files.slice(-1)
  startZipStage()
}

function onZipRemove(_file: UploadUserFile, files: UploadUserFile[]) {
  fileList.value = files
  zipUpSeq++ // 作废在途响应；已暂存文件留给服务端 TTL 清扫
  zipUp.state = 'idle'
  zipUp.stage = ''
}

function startZipStage() {
  const f = fileList.value[0]?.raw as File | undefined
  if (!f) return
  const seq = ++zipUpSeq
  zipUp.state = 'uploading'
  zipUp.pct = 0
  zipUp.err = ''
  zipUp.name = f.name
  problemApi
    .stageTestdata(f, (pct) => {
      if (seq === zipUpSeq) zipUp.pct = pct
    })
    .then((r) => {
      if (seq !== zipUpSeq) return
      zipUp.state = 'done'
      zipUp.stage = r.stage
      zipUp.name = r.name
      zipUp.size = r.size
    })
    .catch((e: unknown) => {
      if (seq !== zipUpSeq) return
      // 失败详情已由全局拦截器 toast；内联常驻文案取后端具体原因
      //（axios 对 HTTP 4xx 的 e.message 只有泛化状态码，真消息在 response.data.message）
      zipUp.state = 'error'
      const resp = (e as { response?: { data?: { message?: string } } }).response
      zipUp.err = resp?.data?.message || (e instanceof Error ? e.message : '上传失败')
    })
}

function fmtMB(bytes: number): string {
  return bytes >= 1048576 ? `${(bytes / 1048576).toFixed(1)} MB` : `${Math.max(1, Math.round(bytes / 1024))} KB`
}

// ---- 客观题整卷草稿（v0.9.3）：小题列表由 ObjectiveEditor 维护，这里只存数组 ----
const objQuestions = ref<ObjectiveQuestionDraft[]>([])
const objEditor = ref<{ validate: () => string | null } | null>(null)

// 编辑回填：整卷完整定义（编辑者门槛下 questions_full）
const initQs = props.initial.questions
if (initQs && initQs.length) {
  objQuestions.value = initQs.map((q) => ({
    stem: q.stem ?? '',
    kind: q.kind,
    options: q.options?.length ? [...q.options] : q.kind === 'judge' ? ['对', '错'] : ['', '', '', ''],
    answer: [...(q.answer ?? [])],
    blanks: (q.blanks ?? []).map((b) => ({ accept: [...b.accept], case_sensitive: !!b.case_sensitive })),
    explanation: q.explanation ?? '',
    score: q.score ?? 0,
  }))
}

// 客观题的分值：新增小题默认等分（父组件校验前会提示补全）
function ensureObjectiveScores() {
  const list = objQuestions.value
  if (!list.length) return
  if (list.every((q) => (q.score || 0) === 0)) {
    const base = 100 / list.length
    list.forEach((q, i) => {
      q.score = i === list.length - 1 ? 100 - Math.floor(base) * (list.length - 1) : Math.floor(base)
    })
  }
}

// 校验并收集表单载荷；不合法时弹提示并返回 null
function payload(): ProblemFormPayload | null {
  if (!form.title.trim()) {
    ElMessage.warning('请填写标题')
    return null
  }
  if (tagsRequired.value && form.tag_ids.length === 0) {
    ElMessage.warning('请至少选择一个知识点')
    return null
  }
  // 客观题的题面是「整题说明（可选）」，不强制填写；必填项转由小题列表承担（下方 validate）
  if (form.type !== 'objective' && !statement.value.trim()) {
    ElMessage.warning('请填写题面')
    return null
  }
  if (contentBytes(statement.value) > MAX_CONTENT_BYTES) {
    ElMessage.error('题面过长（上限 256KB）')
    return null
  }
  // 数据 zip 可选：未选则创建暂无数据的题目（详情页提示 + 禁提交），数据后续编辑页补齐
  if (zipUp.state === 'uploading') {
    ElMessage.warning(`数据包还在上传中（${zipUp.pct}%），请等它传完再确认`)
    return null
  }
  const stage = zipUp.state === 'done' ? zipUp.stage : null
  let questions: ObjectiveQuestionDraft[] | null = null
  if (form.type === 'objective') {
    ensureObjectiveScores()
    const err = objEditor.value?.validate()
    if (err) {
      ElMessage.warning(err)
      return null
    }
    questions = objQuestions.value.map((q) => ({ ...q }))
  }
  const driver = oneFile(driverList.value)
  const interactor = oneFile(interactorList.value)
  if (form.type === 'function' && props.mode === 'create' && !driver && !stage) {
    ElMessage.warning('函数题需要上传 driver.cpp（含 main、调用学生实现的函数）')
    return null
  }
  if (form.type === 'interactive' && props.mode === 'create' && !interactor && !stage) {
    ElMessage.warning('交互题需要上传 interactor.cpp（读输入文件、与选手双向通信、退出码 0 = 通过）')
    return null
  }
  return {
    ...form,
    title: form.title.trim(),
    statement: statement.value,
    file_io_name: form.file_io_name.trim(),
    tag_ids: [...form.tag_ids],
    meta_tag_ids: [...form.meta_tag_ids],
    stage,
    checker: checkerFile(),
    questions,
    driver,
    template: oneFile(templateList.value),
    interactor,
  }
}

function onSubmitClick() {
  const p = payload()
  if (p) emit('submit', p)
}
</script>

<template>
  <!-- 单 el-form 跨主/右两列：卡片只是字段分组容器，校验与 payload 统一
      （el-form 校验上下文走 provide/inject，跨 PageShell 插槽不断） -->
  <el-form v-loading="saving" class="pf" label-position="top">
    <PageShell>
      <template #standalone>
        <PageCrumbs :items="crumbs ?? [{ label: '题库', to: '/problems' }, { label: '新增题目' }]" />
      </template>
      <div class="pf-main">
        <!-- ① 题目身份 -->
        <el-card class="form-card">
          <div class="card-head">
            <span class="card-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><circle cx="12" cy="12" r="9" /><path d="M12 8v4l2.5 2.5" /></svg>
            </span>
            <div class="card-head-text"><div class="card-title">题目身份</div></div>
          </div>

          <div class="identity-row">
            <el-form-item label="标题" required class="identity-title">
              <el-input v-model="form.title" maxlength="64" show-word-limit placeholder="64 字符以内" />
            </el-form-item>

            <el-form-item class="identity-type">
              <template #label>
                <TipLabel
                  label="题目类型"
                  tip="传统题=编程评测；客观题=选择/填空；函数题=补全函数；交互题=双向通信。创建后不可更改"
                />
              </template>
              <el-select
                :model-value="form.type"
                :disabled="mode === 'edit'"
                class="identity-type-select"
                @change="changeType"
              >
                <el-option value="default" label="传统题（编程）" />
                <el-option value="objective" label="客观题（选择/填空）" />
                <el-option value="function" label="函数题（补全实现）" />
                <el-option value="interactive" label="交互题（双向通信）" />
              </el-select>
            </el-form-item>

            <el-form-item class="identity-state">
              <template #label>
                <TipLabel
                  label="状态"
                  tip="都不勾 = 公开。隐藏：无权限的用户看不到本题（备题用）；标重复：重复题，学生端不可见。两者可同时勾选，保存后生效"
                />
              </template>
              <div class="state-checks">
                <el-checkbox v-model="form.hidden">隐藏</el-checkbox>
                <el-checkbox v-model="form.duplicate">标重复</el-checkbox>
              </div>
            </el-form-item>
          </div>
        </el-card>

        <!-- ② 分类：知识点 / 标签 / 难度 三合一，页签切换直接点选 -->
        <el-card class="form-card">
          <div class="card-head">
            <span class="card-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M20 12l-8.5 8.5a2 2 0 01-2.8 0L3 14.8a2 2 0 010-2.8L11.5 3.5H17l3 3z" /><circle cx="15.5" cy="8.5" r="1.3" /></svg>
            </span>
            <div class="card-head-text">
              <div class="card-title">
                <TipLabel label="分类" tip="知识点 / 难度影响推荐与经验；标签用于筛选与试卷打印" />
              </div>
            </div>
          </div>

          <div class="cat-tabs">
            <button type="button" class="cat-tab" :class="{ on: catTab === 'knowledge' }" @click="catTab = 'knowledge'">
              <span v-if="tagsRequired" class="req">*</span>知识点
              <span v-if="form.tag_ids.length" class="n">{{ form.tag_ids.length }}</span>
            </button>
            <button type="button" class="cat-tab" :class="{ on: catTab === 'meta' }" @click="catTab = 'meta'">
              标签
              <span v-if="form.meta_tag_ids.length" class="n">{{ form.meta_tag_ids.length }}</span>
            </button>
            <button type="button" class="cat-tab" :class="{ on: catTab === 'difficulty' }" @click="catTab = 'difficulty'">
              难度
              <span class="n">{{ difficultyName }}</span>
            </button>
          </div>

          <div class="cat-pane">
            <template v-if="catTab === 'knowledge'">
              <div v-if="!tagTreeEmpty" class="tag-bar">
                <TagFilter :selected="form.tag_ids" @change="onTagsChange" />
              </div>
              <span v-else class="dim">管理员尚未配置知识树（后台管理 → 知识树）</span>
            </template>
            <template v-else-if="catTab === 'meta'">
              <TagFilter tree="meta" :selected="form.meta_tag_ids" @change="onMetaTagsChange" />
            </template>
            <template v-else>
              <div class="diff-chips">
                <TierBadge
                  v-for="d in 10"
                  :key="d"
                  :tier="d"
                  kind="difficulty"
                  size="md"
                  class="diff-chip"
                  :class="{ sel: form.difficulty === d }"
                  @click="form.difficulty = d"
                />
              </div>
              <div v-if="difficultyHint" class="hint">{{ difficultyHint }}</div>
            </template>
          </div>

          <div class="cat-summary">
            <span class="dim">已选：</span>
            <span v-if="form.tag_ids.length" class="sum-item"><i class="sum-dot" style="background: var(--el-color-primary)" />知识点：{{ knowledgeNames.join(' · ') }}</span>
            <span v-if="form.meta_tag_ids.length" class="sum-item"><i class="sum-dot" style="background: var(--soj-teal-deep)" />标签：{{ metaNames.join(' · ') }}</span>
            <span class="sum-item"><i class="sum-dot" style="background: var(--soj-d3)" />难度：{{ difficultyName }}</span>
          </div>
        </el-card>

        <!-- ③ 题面 -->
        <el-card class="form-card">
          <div class="card-head">
            <span class="card-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M4 6h16M4 12h16M4 18h10" /></svg>
            </span>
            <div class="card-head-text">
              <div class="card-title">
                {{ form.type === 'objective' ? '整卷说明' : '题面' }}
                <span v-if="form.type !== 'objective'" class="req">*</span>
                <TipLabel
                  label=""
                  :tip="form.type === 'objective'
                    ? '可选；小题的题干在下方小题列表里填写'
                    : 'Markdown 编辑，可直接粘贴/拖入图片，公式用 $$…$$' + (pid ? '；zip 附件用工具栏回形针上传，自动插入下载链接' : '；附件（zip）保存题目后可在编辑页上传')"
                />
              </div>
            </div>
          </div>

          <el-form-item>
            <!-- 编辑模式传题号：题面编辑器才出「上传附件」钮（v0.104.11，附件挂在已存在的题上） -->
            <MdEditor v-model="statement" auto-height :attach-pid="pid" />
          </el-form-item>

          <!-- 客观题整卷（v0.9.3）：小题列表（增删/排序 + 每题题干/选项/答案/解析/分值） -->
          <el-form-item v-if="form.type === 'objective'">
            <ObjectiveEditor ref="objEditor" v-model="objQuestions" :pid="pid" />
          </el-form-item>
        </el-card>
      </div>

      <template #aside>
        <div class="pf-aside">
        <!-- 发布 -->
        <el-card class="form-card">
          <div class="card-head">
            <span class="card-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M5 12l5 5L20 7" /></svg>
            </span>
            <div class="card-head-text"><div class="card-title">发布</div></div>
          </div>

          <div class="entry-actions">
            <el-button
              type="primary"
              style="width: 100%"
              :loading="saving"
              :disabled="zipUp.state === 'uploading'"
              @click="onSubmitClick"
            >
              {{ zipUp.state === 'uploading' ? `上传中 ${zipUp.pct}%` : confirmText }}
            </el-button>
            <el-button style="width: 100%" @click="emit('cancel')">取消</el-button>
          </div>

          <div class="pub-check">
            <div class="row">
              <span v-if="form.title.trim() && catReady" class="ok">✓</span>
              <span v-else class="todo">!</span>
              {{ form.title.trim() && catReady ? '标题 / 题型 / 分类已齐' : '标题或知识点待补全' }}
            </div>
            <div class="row">
              <span v-if="statementReady" class="ok">✓</span>
              <span v-else class="todo">–</span>
              {{ statementNote }}
            </div>
            <div v-if="form.type !== 'objective'" class="row">
              <span v-if="hasData || zipUp.state === 'done'" class="ok">✓</span>
              <span v-else class="todo">–</span>
              {{ zipUp.state === 'uploading'
                ? `数据包上传中 ${zipUp.pct}%`
                : hasData
                  ? '已有测试数据，新 zip 可整包替换'
                  : zipUp.state === 'done'
                    ? '新数据已上传，确认后生效'
                    : '测试数据未上传——可先创建' }}
            </div>
          </div>
        </el-card>

        <!-- 测试数据 -->
        <el-card v-if="form.type !== 'objective'" class="form-card">
          <div class="card-head">
            <span class="card-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M21 8v11a2 2 0 01-2 2H5a2 2 0 01-2-2V8m18 0l-2-4H5L3 8m18 0H3m9 4v6m0-6l-3 3m3-3l3 3" /></svg>
            </span>
            <div class="card-head-text">
              <div class="card-title">
                <TipLabel
                  label="测试数据"
                  :tip="mode === 'create'
                    ? '不上传可先创建；数据对平铺或 data/ 目录均可，文件保持原名'
                    : '新 zip 整包替换数据与配置；数据对平铺或 data/ 目录均可，文件保持原名'"
                />
              </div>
            </div>
          </div>

          <!-- 已有数据状态行：绿勾 + 「下载数据」与此行平齐 -->
          <div v-if="hasData" class="data-status">
            <span class="ok">✓</span>已有测试数据
            <el-button
              v-if="canDownloadData"
              type="primary"
              plain
              size="small"
              title="下载该题测试数据包（含造数据脚本等存档文件）"
              @click.stop="downloadData"
            >
              下载数据
            </el-button>
          </div>

          <el-form-item>
            <el-upload
              v-model:file-list="fileList"
              class="zip-upload"
              drag
              accept=".zip"
              :limit="1"
              :auto-upload="false"
              :on-change="onZipChange"
              :on-remove="onZipRemove"
            >
              <div class="zip-hint">
                <span class="zip-badge"><el-icon><UploadFilled /></el-icon></span>
                <p>{{ mode === 'create' ? '拖入 zip 或点击选择' : '拖入新 zip 整包替换' }}</p>
              </div>
            </el-upload>
            <!-- 选包即传（v0.97.15）：进度与结果就在手边；确认前服务器只暂存，页面全程可操作 -->
            <div v-if="zipUp.state === 'uploading'" class="zip-stage">
              <div class="soj-pbar"><i :style="{ width: `${zipUp.pct}%` }" /></div>
              <div class="zip-stage-text">上传中 {{ zipUp.pct }}% · {{ zipUp.name }}</div>
            </div>
            <div v-else-if="zipUp.state === 'done'" class="zip-stage done">
              <span class="ok">✓</span>
              <span>已上传 {{ zipUp.name }}（{{ fmtMB(zipUp.size) }}）——{{ mode === 'create' ? '确认创建后生效' : '确认修改后整包替换' }}</span>
            </div>
            <div v-else-if="zipUp.state === 'error'" class="zip-stage err">
              上传失败：{{ zipUp.err }}——请重新选择 zip 再试
            </div>
          </el-form-item>
        </el-card>

        <!-- 评测参数 -->
        <el-card v-if="form.type !== 'objective'" class="form-card">
          <div class="card-head">
            <span class="card-ico">
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2"><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 3" /></svg>
            </span>
            <div class="card-head-text"><div class="card-title">评测参数</div></div>
          </div>

          <el-form-item label="时限 / 内存">
            <div class="limits">
              <el-input-number v-model="timeLimitSec" :controls="false" :min="0.1" :max="600" :step="0.1" />
              <span class="dim">s</span>
              <!-- 内存上限 4GB，与后端 ProblemLimitsProblem 同口径（v0.103；原 1GB 会把 2GB / 3.8GB 的比赛题夹回去） -->
              <el-input-number v-model="form.memory_limit_mb" :controls="false" :min="16" :max="4096" :step="16" />
              <span class="dim">MB</span>
            </div>
          </el-form-item>

          <el-form-item>
            <div class="field-group">
              <div class="field-label">
                <TipLabel label="文件名（可选）" tip="仅考试启用文件 IO 时生效；留空默认 problem" />
              </div>
              <el-input v-model="form.file_io_name" placeholder="problem" maxlength="32" class="fileio-input" />
              <span v-if="fileIOHint" class="dim fileio-now">
                当前文件IO：{{ fileIOHint.input.replace(/\.in$/, '') }}
              </span>
              <span v-else-if="form.file_io_name.trim()" class="dim fileio-now">
                将使用文件IO：{{ form.file_io_name.trim() }}
              </span>
            </div>
          </el-form-item>

          <el-form-item>
            <template #label>
              <TipLabel
                label="比对模式"
                tip="全文比对：输出与答案完全一致；宽容比对：忽略空白差异，数字允许小误差"
              />
            </template>
            <el-radio-group v-model="form.compare">
              <el-radio-button value="exact">全文比对</el-radio-button>
              <el-radio-button value="tolerant">宽容比对</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item v-if="form.compare === 'tolerant'" label="浮点容差">
            <el-input-number v-model="form.float_tolerance" :min="0.000001" :max="1" :step="0.0001" :precision="6" />
          </el-form-item>

          <el-form-item>
            <template #label>
              <TipLabel
                label="挑战时长（可选）"
                tip="挑战模式的限时；留空按难度默认（难度 × 5 分钟），可配 60–14400 秒"
              />
            </template>
            <div class="limits">
              <el-input-number
                v-model="form.challenge_time_sec"
                :controls="false"
                :min="0"
                :max="14400"
                :step="60"
                placeholder="默认"
              />
              <span class="dim">秒（0 = 按难度默认）</span>
            </div>
          </el-form-item>

          <el-form-item>
            <template #label>
              <TipLabel
                label="视频讲解链接（可选）"
                tip="答案解析卡的视频：B 站视频页链接或 mp4 直链；与题解同门槛（满分可见）"
              />
            </template>
            <el-input
              v-model="form.video_url"
              placeholder="https://www.bilibili.com/video/BV… 或 https://…/solution.mp4"
              maxlength="1024"
            />
          </el-form-item>

          <el-form-item v-if="mode === 'create'">
            <template #label>
              <TipLabel label="自定义校验器（可选）" tip="配置后判题由校验器决定；细节可在题目页调整" />
            </template>
            <el-upload
              v-model:file-list="checkerList"
              accept=".cpp,.cc,.cxx"
              :limit="1"
              :auto-upload="false"
              :on-change="onCheckerChange"
              :on-remove="onCheckerRemove"
            >
              <el-button>选择 checker（.cpp / .cc）</el-button>
            </el-upload>
          </el-form-item>

          <!-- 函数题（v0.9.1）：driver/template 上传（创建模式随表单一次交齐；编辑页走即时上传） -->
          <template v-if="form.type === 'function' && mode === 'create'">
            <el-form-item>
              <template #label>
                <TipLabel label="驱动器 driver.cpp" tip="含 main，调用学生实现的函数；也可放进 zip 根目录" />
              </template>
              <el-upload
                v-model:file-list="driverList"
                accept=".cpp"
                :limit="1"
                :auto-upload="false"
              >
                <el-button>选择 driver.cpp</el-button>
              </el-upload>
            </el-form-item>
            <el-form-item>
              <template #label>
                <TipLabel label="学生模板 template.cpp（可选）" tip="学生提交时编辑器预填的代码" />
              </template>
              <el-upload
                v-model:file-list="templateList"
                accept=".cpp"
                :limit="1"
                :auto-upload="false"
              >
                <el-button>选择 template.cpp</el-button>
              </el-upload>
            </el-form-item>
          </template>

          <!-- 交互题（v0.9.2）：interactor 上传（创建模式随表单；编辑页走即时上传） -->
          <el-form-item v-if="form.type === 'interactive' && mode === 'create'">
            <template #label>
              <TipLabel label="交互器 interactor.cpp" tip="与选手程序双向通信判题；也可放进 zip 根目录" />
            </template>
            <el-upload v-model:file-list="interactorList" accept=".cpp" :limit="1" :auto-upload="false">
              <el-button>选择 interactor.cpp</el-button>
            </el-upload>
          </el-form-item>

          <!-- 编辑页在此注入自定义校验器管理（即时上传/移除，不随保存提交） -->
          <slot name="others-extra" />
        </el-card>

        <slot name="aside-bottom" />
      </div>
      </template>
    </PageShell>
  </el-form>
</template>

<style scoped>
.obj-options,
.obj-blanks {
  width: 100%;
}

.obj-opt-row,
.obj-blank-row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  margin-bottom: var(--soj-sp-8);
  width: 100%;
}

.obj-blank-idx {
  flex: 0 0 auto;
  color: var(--el-text-color-secondary);
}

.obj-blank-ops {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-16);
}

/* 表单标签不加粗（Ant：标签与正文同字重 400，颜色不降档） */
:deep(.el-form-item__label) {
  font-weight: var(--soj-fw-regular);
  color: var(--el-text-color-primary);
}

/* 主/右两列骨架走 PageShell（容器 1440 + 右列 320 + 窄屏折叠全由它管）；
   这里只管列内排布与副列吸顶 */
.pf-main {
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-20);
}

.pf-aside {
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-20);
  position: sticky;
  top: var(--soj-sticky-top);
}

/* 纵向按钮组 margin 复位已上收 main.css .entry-actions（v0.57） */

/* ---- 卡片头（图标 + 标题 + 副标题，preview 基准样式）---- */
.card-head {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  margin-bottom: var(--soj-sp-16);
}

.card-ico {
  width: 30px;
  height: 30px;
  border-radius: 8px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  display: grid;
  place-items: center;
  flex: none;
}

.card-ico svg {
  width: 16px;
  height: 16px;
}

.card-title {
  font-size: var(--soj-fs-16);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-heading);
}

.card-head .right {
  margin-left: auto;
}

.req {
  color: var(--el-color-danger);
}

/* 选中页签是实心主蓝底：星号跟页签文字同色（红色落在蓝底上撞色又看不清），未选中照旧 */
.cat-tab.on .req {
  color: inherit;
}

/* ---- 分类页签（知识点 / 标签 / 难度 三合一）---- */
.cat-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: var(--soj-sp-2);
  background: var(--el-fill-color-light);
  border: 1px solid var(--soj-line);
  border-radius: 999px;
  padding: var(--soj-sp-4);
  margin-bottom: var(--soj-sp-14);
}

.cat-tab {
  border: none;
  background: transparent;
  padding: var(--soj-sp-8) var(--soj-sp-16);
  border-radius: 999px;
  font-size: var(--soj-fs-14);
  color: var(--el-text-color-regular);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-8);
  transition: background 0.15s, color 0.15s;
}

.cat-tab:hover {
  color: var(--el-color-primary);
}

.cat-tab.on {
  background: linear-gradient(135deg, var(--soj-blue-hi), var(--soj-blue-lo));
  color: var(--soj-white);
  font-weight: var(--soj-fw-emphasis);
  box-shadow: 0 2px 8px rgb(var(--soj-blue-rgb) / 0.28);
}

.cat-tab .n {
  font-size: var(--soj-fs-small);
  border-radius: 999px;
  padding: var(--soj-sp-2) var(--soj-sp-8);
  font-weight: var(--soj-fw-bold);
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
}

.cat-tab.on .n {
  background: color-mix(in srgb, var(--soj-card) 85%, transparent);
  color: var(--el-color-primary);
}

.cat-pane {
  min-width: 0;
}

/* 卡底已选摘要：三路状态常驻可见 */
.cat-summary {
  margin-top: var(--soj-sp-14);
  padding-top: var(--soj-sp-12);
  border-top: 1px dashed var(--soj-line-2);
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-6);
  font-size: var(--soj-fs-13);
}

.sum-item {
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-6);
  background: var(--el-fill-color-light);
  border: 1px solid var(--soj-line);
  border-radius: 999px;
  padding: var(--soj-sp-4) var(--soj-sp-12);
  color: var(--el-text-color-regular);
}

.sum-dot {
  width: 7px;
  height: 7px;
  border-radius: 2px;
  transform: rotate(45deg);
  display: inline-block;
}

/* 难度十档胶囊（题库「难度」筛选同款，TierBadge 色随档位；单选） */
.diff-chips {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-8);
}

.diff-chip {
  cursor: pointer;
  transition:
    transform 0.15s,
    box-shadow 0.15s,
    background-color 0.15s,
    border-color 0.15s;
}

.diff-chip:hover {
  transform: translateY(-1px);
}

.diff-chip.sel.diff-tag {
  background: var(--dc-sel, color-mix(in srgb, var(--dc) 20%, var(--soj-card))); /* 选中底同题库筛选：传奇 / 极境走 main.css 的 --dc-sel（v0.102.2） */
  border-color: var(--dc-sel-line, var(--dc));
  box-shadow: inset 0 0 0 var(--dc-sel-ring, 1px) var(--dc-sel-line, var(--dc));
}

.hint {
  font-size: var(--soj-fs-small);
  color: var(--el-text-color-secondary);
  margin-top: var(--soj-sp-8);
  line-height: 1.6;
}

/* 发布卡完成度清单 */
.pub-check {
  margin: var(--soj-sp-14) 0 var(--soj-sp-2);
  display: grid;
  gap: var(--soj-sp-8);
}

.pub-check .row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-13);
  color: var(--el-text-color-regular);
}

.pub-check .ok {
  width: 17px;
  height: 17px;
  border-radius: 50%;
  background: var(--el-color-success-light-8);
  color: var(--el-color-success);
  display: grid;
  place-items: center;
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  flex: none;
}

.pub-check .todo {
  width: 17px;
  height: 17px;
  border-radius: 50%;
  border: 1.5px dashed var(--el-text-color-secondary);
  color: var(--el-text-color-secondary);
  display: grid;
  place-items: center;
  font-size: var(--soj-fs-12);
  flex: none;
}

/* 标签栏：与题库筛选区同底色/圆角/内距 */
.tag-bar {
  box-sizing: border-box;
  width: 100%;
  padding: var(--soj-sp-8) var(--soj-sp-12);
  background: var(--el-fill-color-light);
  border-radius: var(--el-border-radius-base);
}

.field-group {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 0;
}

.field-label {
  font-weight: var(--soj-fw-regular);
  color: var(--el-text-color-primary);
  margin-bottom: var(--soj-sp-8);
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-4);
}

/* 文件名输入限宽（右列单列排布） */
.fileio-input {
  max-width: 280px;
}

.fileio-now {
  white-space: nowrap; /* 防止提示文字换行 */
  font-size: var(--soj-fs-small);
  margin-top: var(--soj-sp-6);
}

.limits {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  flex-wrap: nowrap; /* 时限与内存一行排布 */
}

/* 纯填空框（去加减按钮）并限宽，保证两个框加单位在右列一行放下 */
.limits :deep(.el-input-number) {
  width: 90px;
}

.zip-upload {
  width: 100%;
}

/* 通栏已上收 main.css .el-upload-dragger（v0.57）；虚线加深是本组件特例 */
.zip-upload :deep(.el-upload-dragger) {
  /* 虚线加深到可见（EP 默认太淡）+ 悬停主蓝 */
  border: 1.5px dashed rgb(var(--soj-blue-rgb) / 0.38);
}

.zip-upload :deep(.el-upload-dragger:hover) {
  border-color: var(--el-color-primary);
}

/* 拖放区上传图标徽章（预览基准样式）：一眼可识别「这里是传 zip 的地方」 */
.zip-badge {
  width: 40px;
  height: 40px;
  margin: 0 auto var(--soj-sp-8);
  border-radius: 10px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  display: grid;
  place-items: center;
}

.zip-badge .el-icon {
  font-size: var(--soj-fs-22);
}

.zip-hint p:first-of-type {
  font-size: var(--soj-fs-14);
  color: var(--el-text-color-primary);
}

/* 暂存上传状态区（v0.97.15）：进度条（全局 .soj-pbar）/ 完成绿勾 / 失败红字，
   跟在拖放区正下方——进度永远在视口可及处，不再沉到页底 */
.zip-stage {
  margin-top: var(--soj-sp-10);
}

.zip-stage-text {
  margin-top: var(--soj-sp-6);
  font-size: var(--soj-fs-13);
  color: var(--el-text-color-regular);
}

.zip-stage.done {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-6);
  font-size: var(--soj-fs-13);
  color: var(--el-color-success);
}

.zip-stage.done .ok {
  width: 17px;
  height: 17px;
  border-radius: 50%;
  background: var(--el-color-success-light-8);
  color: var(--el-color-success);
  display: grid;
  place-items: center;
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  flex: none;
}

.zip-stage.err {
  font-size: var(--soj-fs-13);
  color: var(--el-color-danger);
  line-height: 1.6;
}

/* 已有测试数据状态行：绿勾与「下载数据」按钮同一行 */
.data-status {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-13);
  color: var(--el-text-color-regular);
  margin-bottom: var(--soj-sp-12);
}

.data-status .ok {
  width: 17px;
  height: 17px;
  border-radius: 50%;
  background: var(--el-color-success-light-8);
  color: var(--el-color-success);
  display: grid;
  place-items: center;
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
  flex: none;
}

.data-status .el-button {
  margin-left: auto;
}

/* ---- 题目身份：标题 + 类型下拉 + 状态同一行（标题吃剩余宽度，类型与状态定宽）。
   行宽放不下三格时「状态」整格折到下一行——标题框保持不小于 240px（占位提示与字数
   计数放得下），不被后两格挤扁；折行的行距仍走 el-form-item 自带的下外边距 ---- */
.identity-row {
  display: flex;
  flex-wrap: wrap;
  gap: 0 var(--soj-sp-16);
}

.identity-title {
  flex: 1 1 240px;
  min-width: 0;
}

.identity-type {
  flex: 0 0 auto;
}

.identity-type-select {
  width: 200px;
}

.identity-state {
  flex: 0 0 auto;
}

/* 状态格外壳与左邻输入框 / 下拉同款：控件主档高、12 圆角、hairline 描边、卡底，两个复选框
   装在里面——尺寸全走全站点位，三主题自动跟随。EP 复选框裸放是 32 高、14 字、14 方格，
   比左邻矮一档、分量偏轻（v0.104.3 验收反馈）；方格提到 16 配正文档字，左内距 12 与
   下拉文字起点对齐 */
.state-checks {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-20);
  height: var(--el-component-size);
  padding: 0 var(--soj-sp-12);
  box-sizing: border-box;
  background: var(--el-fill-color-blank);
  border-radius: var(--el-border-radius-base);
  box-shadow: 0 0 0 1px var(--el-border-color) inset;
}

.state-checks :deep(.el-checkbox) {
  --el-checkbox-input-width: 16px;
  --el-checkbox-input-height: 16px;
  height: auto;
  margin-right: 0;
}

.state-checks :deep(.el-checkbox__label) {
  padding-left: var(--soj-sp-8);
  font-size: var(--soj-fs-body);
  line-height: 1;
}

/* 类型下拉字号对齐主档 15px（EP 2.8 重写版 select 写死 14px；min-height 40 已随
   v0.73.2 上收 main.css 全站 .el-select__wrapper 规则，此处不再重复） */
.identity-type-select :deep(.el-select__wrapper) {
  font-size: var(--soj-fs-body);
}

@media (max-width: 640px) {
  .identity-row {
    flex-direction: column;
    gap: 0;
  }

  .identity-title {
    flex-basis: auto; /* 纵向排列时基准值落在高度上，复位回按内容 */
  }
}

@media (max-width: 992px) {
  /* 列折叠由 PageShell 自理；此处只复位副列吸顶 */
  .pf-aside {
    position: static;
  }
}
</style>
