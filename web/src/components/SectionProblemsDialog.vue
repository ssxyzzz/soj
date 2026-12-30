<script setup lang="ts">
// 题单编辑器「节点题目管理」大弹窗（2026-11-01 重构批）：
// 双栏 = 候选（搜索 + 知识点标签 + 难度徽章）/ 已选（拖拽排序 + 删除撤销）；
// ◀上一节/下一节▶ 按大纲顺序切节点（到头禁用，用户拍板），搜索词与筛选跨节点保留，
// 候选勾选切节即清空（2026-12-02 用户拍板：勾选是给本节挑的题，带到别的节会落错节）。
// 已挂本题单其他节点的题不再锁死（2026-12-02 用户直拍「候选题目应当可以解除之前挂载的章节，
// 方便调整到新章节」）：候选行给「移到本节」链接，双击 / 勾选后批量加入同样生效——加入即搬移，
// 从原节点摘下落到当前节点末尾，同题多节仍不从交互上产生（历史多处挂载一并收到这里）；
// 搬移 toast 5 秒可撤销（原节点原次序放回）。
// 标题/描述编辑只留大纲就地编辑（用户拍板「只留一处」），本弹窗专注题目管理。
// 草稿直接改父页面传入的 chs 引用，变更即 emit('dirty')；保存仍由大纲页整体 PATCH。
import { computed, h, onMounted, ref, watch } from 'vue'
import { ElButton, ElMessage } from 'element-plus'

import PageCrumbs from '@/components/PageCrumbs.vue'
import { outlineTitle } from '@/utils/listDraft'
import { problemApi } from '@/api'
import TagFilter from '@/components/problem/TagFilter.vue'
import TierBadge from '@/components/TierBadge.vue'
import type { ListEntryDraft, PickedProblem, ProblemListItem } from '@/types'

const props = defineProps<{
  chs: ListEntryDraft[] // 草稿引用（直接改）
  nodeKey: string | null // 'ch:i' | 'sec:i-j'；null = 关闭
}>()

const emit = defineEmits<{
  (e: 'update:nodeKey', v: string): void
  (e: 'close'): void
  (e: 'locate-chapter', index: number): void
  (e: 'dirty'): void
}>()

// ---- 可管理节点扁平化（prev/next 顺序 = 大纲顺序；不混挂：有子节的章无独立题目入口） ----
interface ManageableNode {
  key: string
  node: ListEntryDraft
  chapter: string
  chapterIndex: number
  label: string // 跨节标记短标签（如 1.2 变量计算 / 第2章 分支）
}

const flat = computed<ManageableNode[]>(() => {
  const out: ManageableNode[] = []
  props.chs.forEach((c, ci) => {
    const chapter = `第${ci + 1}章 ${outlineTitle(String(ci + 1), c.title) || '未命名'}`
    if (c.children.length) {
      c.children.forEach((s, si) => {
        const no = `${ci + 1}.${si + 1}`
        const label = `${no} ${outlineTitle(no, s.title) || '未命名'}`
        out.push({
          key: `sec:${ci}-${si}`,
          node: s,
          chapter,
          chapterIndex: ci,
          label,
        })
      })
    } else {
      out.push({
        key: `ch:${ci}`,
        node: c,
        chapter,
        chapterIndex: ci,
        label: chapter,
      })
    }
  })
  return out
})

const idx = computed(() => flat.value.findIndex((n) => n.key === props.nodeKey))
const node = computed(() => (idx.value >= 0 ? flat.value[idx.value].node : null))
const crumbs = computed(() => {
  const current = flat.value[idx.value]
  if (!current) return [{ label: '管理题目' }]
  const parent = { label: '编辑题单', select: () => emit('close') }
  const chapter = { label: current.chapter, select: () => emit('locate-chapter', current.chapterIndex) }
  return current.key.startsWith('sec:') ? [parent, chapter, { label: current.label }] : [parent, chapter]
})

function step(dir: -1 | 1) {
  const j = idx.value + dir
  if (j < 0 || j >= flat.value.length) return
  emit('update:nodeKey', flat.value[j].key)
}

// ---- 全题单挂载索引：pid → 除当前节点外的挂载节点（大纲序）——跨节标记与搬移的依据 ----
const elsewhereIndex = computed(() => {
  const m = new Map<number, ManageableNode[]>()
  for (const n of flat.value) {
    if (n.node === node.value) continue
    for (const p of n.node.problems) {
      const arr = m.get(p.id) ?? []
      if (!arr.includes(n)) arr.push(n) // 同一节点内的历史重复挂载只记一次，摘除时按题号全清
      m.set(p.id, arr)
    }
  }
  return m
})

function inCurrent(pid: number): boolean {
  return !!node.value?.problems.some((p) => p.id === pid)
}

function mountedElsewhere(pid: number): ManageableNode[] {
  return elsewhereIndex.value.get(pid) ?? []
}

// ---- 候选搜索（同 ProblemPicker 口径：q 走题库检索、排除隐藏/重复题；搜索词跨节点保留） ----
const q = ref('')
const tags = ref<number[]>([])
const candidates = ref<ProblemListItem[]>([])
const loading = ref(false)
let debounce: ReturnType<typeof setTimeout> | undefined

async function search() {
  loading.value = true
  try {
    const r = await problemApi.list(1, 100, q.value.trim() || undefined, tags.value)
    candidates.value = r.list.filter((p) => !p.hidden && !p.duplicate)
  } catch {
    candidates.value = []
  } finally {
    loading.value = false
  }
}

watch([q, tags], () => {
  if (debounce) clearTimeout(debounce)
  debounce = setTimeout(search, 400)
})

onMounted(search)

// ---- 候选多选 + 加入（双击行 = 单题直接加入，最高频动作一步完成） ----
// 只有一道闸：已在当前节点的题不可再加。已挂他节的题可加，但加入 = 搬移。
// 候选行的跨节状态一次算齐（模板不再逐行重复扫草稿）
const rows = computed(() =>
  candidates.value.map((p) => ({ p, here: inCurrent(p.id), els: mountedElsewhere(p.id) })),
)

const selIds = ref(new Set<number>())

function toggleSel(id: number) {
  if (inCurrent(id)) return
  const next = new Set(selIds.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selIds.value = next
}

function clearSel(id: number) {
  if (!selIds.value.has(id)) return
  const next = new Set(selIds.value)
  next.delete(id)
  selIds.value = next
}

// 可加入的勾选数：勾选跨搜索词保留，已不在候选列表或已进当前节点的勾不算数
const selCount = computed(() => rows.value.filter((r) => !r.here && selIds.value.has(r.p.id)).length)

// 切节即清空勾选（2026-12-02 用户拍板）：nodeKey 一变就清——上一节 / 下一节、关闭、重开都算，
// 重开到别的节也不带旧勾。此前跨节点保留，上一节勾了没加的题会随「加入所选」落进下一节
watch(() => props.nodeKey, () => {
  selIds.value = new Set()
})

// 一次搬移的还原信息：落到当前节点的条目（按引用找回）+ 各原挂载位（节点 / 位置标签 / 下标 / 条目）
interface Move {
  pid: number
  title: string
  entry: PickedProblem
  back: { node: ListEntryDraft; label: string; index: number; entry: PickedProblem }[]
}

// 加入的唯一出口（「移到本节」链接 / 双击 / 批量加入三条来路）：已在当前节点的题跳过；
// 未挂本题单的题直接追加；已挂他节的题先把原节点的挂载全部摘下（倒序逐个 splice、记下原下标），
// 第一条原样搬来（保留挂载时的字段）。纯加入不打扰，有搬移才弹可撤销 toast。
function commit(pids: number[]) {
  const cur = node.value
  if (!cur) return
  let changed = false
  const moves: Move[] = []
  for (const pid of pids) {
    if (inCurrent(pid)) continue
    const srcs = mountedElsewhere(pid)
    if (!srcs.length) {
      const c = candidates.value.find((p) => p.id === pid)
      if (!c) continue
      cur.problems.push({ id: c.id, title: c.title })
      changed = true
      continue
    }
    const back: Move['back'] = []
    for (const n of srcs) {
      // 倒序逐个 splice 不串位，节点内按原下标升序记；各节点按大纲序依次追加
      const here: Move['back'] = []
      for (let i = n.node.problems.length - 1; i >= 0; i--) {
        if (n.node.problems[i].id !== pid) continue
        here.unshift({ node: n.node, label: n.label, index: i, entry: n.node.problems.splice(i, 1)[0] })
      }
      back.push(...here)
    }
    const first = back[0]
    if (!first) continue
    cur.problems.push(first.entry)
    changed = true
    moves.push({ pid, title: first.entry.title, entry: first.entry, back })
  }
  if (!changed) return
  emit('dirty')
  if (!moves.length) return
  const one = moves.length === 1 ? moves[0] : null
  // 原位置标签去重后全部点名（历史多处挂载一次摘干净，toast 不只报第一处）
  const from = [...new Set(moves.flatMap((m) => m.back.map((b) => b.label)))].join('」「')
  undoable(
    one ? `已把 #${one.pid} ${one.title} 从「${from}」移到本节` : `已把 ${moves.length} 题从「${from}」移到本节`,
    () => {
      // 逆序还原：先从当前节点摘掉搬来的条目（用户若已手动删了就不动），再各回各位
      for (const m of [...moves].reverse()) {
        const i = cur.problems.indexOf(m.entry)
        if (i >= 0) cur.problems.splice(i, 1)
        for (const b of m.back) b.node.problems.splice(Math.min(b.index, b.node.problems.length), 0, b.entry)
      }
      emit('dirty')
    },
  )
}

// 单题加入 / 搬移：双击的两次 click 已把勾选切了一轮，落定后清掉这题的勾，免得带进批量
function addPicked(p: ProblemListItem) {
  if (inCurrent(p.id)) return
  clearSel(p.id)
  commit([p.id])
}

function addSelected() {
  const pids = rows.value.filter((r) => !r.here && selIds.value.has(r.p.id)).map((r) => r.p.id)
  selIds.value = new Set()
  commit(pids)
}

function mountTip(r: (typeof rows.value)[number]): string {
  const where = r.els.map((n) => n.label).join('」「')
  return r.here
    ? `本题单内还挂在「${where}」（历史重复挂载），本节已有、不能再加`
    : `已挂载于「${where}」，移到本节后原位置即移除（可撤销）`
}

// ---- 已选：拖拽排序 + 删除撤销（toast 5s 内可撤销，保存前有效） ----
const dragIndex = ref<number | null>(null)

function onDragStart(i: number) {
  dragIndex.value = i
}

function onDragOver(e: DragEvent) {
  e.preventDefault()
}

function onDrop(i: number) {
  if (dragIndex.value == null || dragIndex.value === i || !node.value) return
  const next = [...node.value.problems]
  const [moved] = next.splice(dragIndex.value, 1)
  next.splice(i, 0, moved)
  node.value.problems = next
  dragIndex.value = null
  emit('dirty')
}

// 5 秒可撤销提示（删题 / 搬移共用）。撤销回调在闭包里记牢节点：toast 存活期间切到别的
// 节点再点「撤销」，也要落回原来的节点——此前删题撤销读的是「当前节点」，切节后点会插进别的节
function undoable(text: string, undo: () => void) {
  const msg = ElMessage({
    message: h('span', null, [
      `${text} `,
      h(
        ElButton,
        {
          link: true,
          type: 'primary',
          size: 'small',
          onClick: () => {
            undo()
            msg.close()
          },
        },
        () => '撤销',
      ),
    ]),
    duration: 5000,
  })
}

function removeAt(i: number) {
  const cur = node.value
  if (!cur) return
  const removed = cur.problems[i]
  cur.problems.splice(i, 1)
  emit('dirty')
  undoable(`已移除 #${removed.id} ${removed.title}`, () => {
    cur.problems.splice(Math.min(i, cur.problems.length), 0, removed)
    emit('dirty')
  })
}
</script>

<template>
  <el-dialog
    :model-value="!!nodeKey"
    width="1080px"
    top="4vh"
    @update:model-value="(v: boolean) => !v && emit('close')"
  >
    <template #header>
      <div class="section-nav">
        <PageCrumbs :items="crumbs" />
        <TipLabel tip="已挂其他章节或小节的题可点「移到本节」移入，误删可撤销" />
      </div>
    </template>
    <div class="spd-nav">
      <el-button size="small" :disabled="idx <= 0" @click="step(-1)">上一节</el-button>
      <span class="spd-pos mono">{{ idx + 1 }} / {{ flat.length }}</span>
      <el-button size="small" :disabled="idx < 0 || idx >= flat.length - 1" @click="step(1)">下一节</el-button>
    </div>

    <div class="spd-search">
      <el-input v-model="q" placeholder="搜索标题、题号、知识点或标签" clearable />
      <TagFilter :selected="tags" @change="(ids: number[]) => (tags = ids)" />
    </div>

    <div class="spd-cols">
      <div class="spd-col">
        <div class="col-head spd-cand-head">
          <TipLabel label="候选题目" tip="双击可加入单题，也可以勾选多题后点击「加入所选」。" />
          <el-button size="small" type="primary" plain :disabled="!selCount" @click="addSelected">
            加入所选{{ selCount ? ` (${selCount})` : '' }}
          </el-button>
        </div>
        <div v-loading="loading" class="spd-list">
          <div
            v-for="r in rows"
            :key="r.p.id"
            class="spd-row"
            :class="{ picked: r.here, sel: selIds.has(r.p.id) }"
            @click="toggleSel(r.p.id)"
            @dblclick="addPicked(r.p)"
          >
            <el-checkbox
              :model-value="r.here || selIds.has(r.p.id)"
              :disabled="r.here"
              @click.stop
              @change="toggleSel(r.p.id)"
            />
            <span class="spd-title">#{{ r.p.id }} {{ r.p.title }}</span>
            <!-- 已挂他节：直给搬移入口，tooltip 交代原位置与后果 -->
            <el-tooltip v-if="r.els.length && !r.here" :content="mountTip(r)" placement="top">
              <el-button class="move" size="small" type="primary" link @click.stop="addPicked(r.p)">
                移到本节
              </el-button>
            </el-tooltip>
            <!-- 当前节点与别处同时挂着（历史重复挂载）：本节已有不能再加，只标注 -->
            <el-tooltip v-else-if="r.els.length" :content="mountTip(r)" placement="top">
              <span class="mounted-tag">已挂</span>
            </el-tooltip>
            <TierBadge v-if="r.p.difficulty" :tier="r.p.difficulty" kind="difficulty" />
          </div>
          <el-empty v-if="!loading && !candidates.length" description="没有匹配的题目" :image-size="40" />
        </div>
      </div>

      <div class="spd-col">
        <div class="col-head">已选 {{ node?.problems.length ?? 0 }} 题（拖动 ⠿ 排序）</div>
        <div class="spd-list">
          <div
            v-for="(p, i) in node?.problems ?? []"
            :key="p.id"
            class="spd-row picked"
            draggable="true"
            @dragstart="onDragStart(i)"
            @drop="onDrop(i)"
            @dragover="onDragOver"
          >
            <span class="drag">⠿</span>
            <span class="t-no mono">{{ i + 1 }}</span>
            <span class="spd-title">#{{ p.id }} {{ p.title }}</span>
            <el-tag v-if="p.hidden" size="small" type="danger">隐藏题</el-tag>
            <el-button class="del" size="small" type="danger" link @click="removeAt(i)">删除</el-button>
          </div>
          <el-empty v-if="node && !node.problems.length" description="从候选题目中选择要添加的题目" :image-size="40" />
        </div>
      </div>
    </div>

    <template #footer>
      <el-button type="primary" @click="emit('close')">完成</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.section-nav {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-6);
}

.spd-nav {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-12);
  margin-bottom: var(--soj-sp-10);
}

.spd-pos {
  color: var(--el-text-color-secondary);
  font-size: var(--soj-fs-13);
}

.spd-search {
  margin-bottom: var(--soj-sp-10);
}

.spd-cols {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--soj-sp-14);
  min-width: 0;
}

.spd-col {
  min-width: 0;
}

.col-head {
  display: flex;
  align-items: center;
  min-height: 34px;
  color: var(--soj-heading);
  font-weight: var(--soj-fw-emphasis);
  font-size: var(--soj-fs-14);
  margin-bottom: var(--soj-sp-6);
}

.spd-cand-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--soj-sp-8);
}

.spd-list {
  height: 460px;
  overflow-y: auto;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--el-border-radius-base);
  background: var(--el-bg-color);
}

.spd-row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  padding: var(--soj-sp-8) var(--soj-sp-12);
  cursor: pointer;
  border-bottom: 1px solid var(--el-fill-color);
}

.spd-row:hover {
  background: var(--el-fill-color-light);
}

.spd-row.picked {
  background: var(--el-color-primary-light-9);
}

.spd-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.move {
  flex: none;
}

.mounted-tag {
  flex: none;
  font-size: var(--soj-fs-12);
  color: var(--el-text-color-secondary);
  background: var(--el-fill-color);
  border-radius: 999px;
  padding: var(--soj-sp-2) var(--soj-sp-8);
}

.drag {
  color: var(--el-text-color-placeholder);
  cursor: grab;
}

.t-no {
  width: 32px;
  color: var(--el-text-color-secondary);
}

.del {
  flex: none;
}
@media (max-width: 720px) {
  .spd-cols { grid-template-columns: minmax(0, 1fr); }
  .spd-list { height: min(34vh, 280px); }
  .spd-cand-head { flex-wrap: wrap; }
  .spd-row { padding-inline: var(--soj-sp-8); }
  .spd-nav { justify-content: space-between; gap: var(--soj-sp-4); }
  .spd-title { white-space: normal; overflow-wrap: anywhere; }
}
</style>
