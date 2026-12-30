<script setup lang="ts">
// 统一选题器（v0.7.3）：创建比赛 / 发起考试 / 布置作业 / 调整题目等六处共用。
// 左列 = 候选多选（搜索框走题库 q 参数：标题/题号/知识点/标签名——命中节点子树计入，
// v0.26.1；TagFilter 标签多选；无分页、搜索驱动、单次 100 条；排除隐藏题维持现口径）；
// 右列 = 已选清单（拖动 ⠿ 排序 / 删除，沿用调整题目弹窗交互）。
// v-model 为带标题的已选数组（保序）；已选中的隐藏题（组织者 edit_problems）原样保留展示。
// 搜索行右侧内嵌「按题号导入」（v0.73）：粘贴题号批量并入已选，去重保序。
// 已选列头「复制已选」（v0.104.2）：已选题号按当前顺序写进剪贴板，粘进「按题号导入」即还原。
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'

import { problemApi } from '@/api'
import CopyButton from '@/components/CopyButton.vue'
import TagFilter from '@/components/problem/TagFilter.vue'
import type { PickedProblem, ProblemListItem } from '@/types'

const props = defineProps<{ modelValue: PickedProblem[] }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: PickedProblem[]): void }>()

const q = ref('')
const tags = ref<number[]>([])
const candidates = ref<ProblemListItem[]>([])
const loading = ref(false)
const dragIndex = ref<number | null>(null)

let debounce: ReturnType<typeof setTimeout> | undefined

async function search() {
  loading.value = true
  try {
    const r = await problemApi.list(1, 100, q.value.trim() || undefined, tags.value)
    // 排除隐藏题/重复题（v0.47 并入重复题；admin/root 视角列表会带上，选题一律不可选）
    candidates.value = r.list.filter((p) => !p.hidden && !p.duplicate)
  } catch {
    candidates.value = []
  } finally {
    loading.value = false
  }
}

// 搜索驱动：输入/标签变化 400ms 防抖后拉候选
watch([q, tags], () => {
  if (debounce) clearTimeout(debounce)
  debounce = setTimeout(search, 400)
})

// 已选 id 集（v0.63 计算一次）：候选行 class/checkbox 两处每行各调一次 isPicked，
// 原每调用重建 Set = O(候选 × 已选)；已选变化才重算。
const pickedSet = computed(() => new Set(props.modelValue.map((p) => p.id)))

function isPicked(id: number): boolean {
  return pickedSet.value.has(id)
}

// 复制已选：只写题号不写标题——标题里的数字（如 [NOIP2003]）会被「按题号导入」的
// 数字提取当成题号；逗号分隔一行，与其占位示例「1001, 1002, 1005」同一写法
const pickedIdsText = computed(() => props.modelValue.map((p) => p.id).join(', '))

function toggle(p: ProblemListItem) {
  const next = [...props.modelValue]
  const i = next.findIndex((x) => x.id === p.id)
  if (i >= 0) next.splice(i, 1)
  else next.push({ id: p.id, title: p.title })
  emit('update:modelValue', next)
}

function removeAt(i: number) {
  const next = [...props.modelValue]
  next.splice(i, 1)
  emit('update:modelValue', next)
}

// 按题号导入（v0.73）：服务端已剔除隐藏/重复题，这里按题号去重保序追加进已选尾部
function mergeImported(items: { id: number; title: string }[]) {
  const next = [...props.modelValue]
  let added = 0
  let dup = 0
  for (const it of items) {
    if (next.some((p) => p.id === it.id)) {
      dup++
      continue
    }
    next.push({ id: it.id, title: it.title })
    added++
  }
  if (!added) {
    ElMessage.warning(`导入的 ${dup} 题均已在已选中`)
    return
  }
  emit('update:modelValue', next)
  ElMessage.success(`已导入 ${added} 题${dup ? `，${dup} 题已在已选中跳过` : ''}`)
}

function onDragStart(i: number) {
  dragIndex.value = i
}

function onDrop(i: number) {
  if (dragIndex.value == null || dragIndex.value === i) return
  const next = [...props.modelValue]
  const [moved] = next.splice(dragIndex.value, 1)
  next.splice(i, 0, moved)
  dragIndex.value = null
  emit('update:modelValue', next)
}

function onDragOver(e: DragEvent) {
  e.preventDefault()
}

onMounted(search)
</script>

<template>
  <div class="picker">
    <div class="picker-search">
      <el-input v-model="q" placeholder="搜索标题、题号、知识点或标签" clearable />
      <!-- actions 插槽（v0.73.1）：宿主按需并入搜索行右侧按钮组（作业两处放从题单复制，与按题号导入并排） -->
      <slot name="actions" />
      <ImportByIdsDialog @import="mergeImported" />
    </div>
    <div class="picker-tags">
      <TagFilter :selected="tags" @change="(ids: number[]) => (tags = ids)" />
    </div>
    <div class="picker-cols">
      <div class="picker-col">
        <div class="col-head">候选题目（点击选择）</div>
        <div v-loading="loading" class="cand-list">
          <div
            v-for="p in candidates"
            :key="p.id"
            class="cand-row"
            :class="{ picked: isPicked(p.id) }"
            @click="toggle(p)"
          >
            <el-checkbox :model-value="isPicked(p.id)" @click.stop @change="toggle(p)" />
            <span class="cand-title">#{{ p.id }} {{ p.title }}</span>
          </div>
          <el-empty v-if="!loading && !candidates.length" description="没有匹配的题目" :image-size="40" />
        </div>
      </div>
      <div class="picker-col">
        <div class="col-head picked-head">
          <span>已选 {{ modelValue.length }} 题<span class="picked-hint">（拖动 ⠿ 排序）</span></span>
          <CopyButton
            :text="pickedIdsText"
            label="复制已选"
            :success-msg="`已复制 ${modelValue.length} 个题号`"
            :disabled="!modelValue.length"
          />
        </div>
        <div class="picked-list">
          <div
            v-for="(p, i) in modelValue"
            :key="p.id"
            class="adjust-row"
            draggable="true"
            @dragstart="onDragStart(i)"
            @drop="onDrop(i)"
            @dragover="onDragOver"
          >
            <span class="drag-handle">⠿</span>
            <span class="adjust-order">{{ i + 1 }}</span>
            <span class="adjust-title">#{{ p.id }} {{ p.title }}</span>
            <el-tag v-if="p.hidden" size="small" type="danger">隐藏题</el-tag>
            <el-tag v-if="p.duplicate" size="small" type="info">重复题</el-tag>
            <el-button size="small" type="danger" link @click="removeAt(i)">删除</el-button>
          </div>
          <el-empty v-if="!modelValue.length" description="从候选题目中选择要添加的题目" :image-size="40" />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* 定宽约束（与建题页 .tag-bar 同款解法）：标签树的每级行靠 width:100% + 自身横移实现，
   外层必须是「钉死的宽度」——缺了它，弹窗内的 flex/grid 祖先会按内容最小宽被撑开，
   标签行溢出弹窗边框。width/min-width/box-sizing 三件套与 ProblemForm .tag-bar 一致 */
.picker {
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
}

.picker-tags {
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: var(--soj-sp-8) var(--soj-sp-12);
  background: var(--el-fill-color-light);
  border-radius: var(--el-border-radius-base);
}

.picker :deep(.tag-flow),
.picker :deep(.tag-canvas),
.picker :deep(.tag-row) {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  box-sizing: border-box;
}

.picker-search {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  margin-bottom: var(--soj-sp-8);
}

.picker-search :deep(.el-input) {
  flex: 1;
  min-width: 0;
}

.picker-cols {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--soj-sp-12);
  margin-top: var(--soj-sp-8);
  min-width: 0;
}

.picker-col {
  min-width: 0;
}

/* 列头统一 flex + 与 small 档按钮等高：已选列头带「复制已选」后两列列头仍同高，两个列表上缘对齐 */
.col-head {
  display: flex;
  align-items: center;
  min-height: 24px;
  color: var(--el-text-color-secondary);
  font-size: var(--soj-fs-small);
  margin-bottom: var(--soj-sp-6);
}

.picked-head {
  justify-content: space-between;
  gap: var(--soj-sp-8);
}

/* 列头恒一行：文字让位出省略号、不换行撑高（撑高会让两列列表上缘错位） */
.picked-head > span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.picked-head > .el-button {
  flex: none;
}

/* 窄屏两列各只有一百多像素，排序提示让位给计数与「复制已选」 */
@media (max-width: 640px) {
  .picked-hint {
    display: none;
  }
}

.cand-list,
.picked-list {
  height: 320px;
  overflow-y: auto;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--el-border-radius-base);
  background: var(--el-bg-color);
}

.cand-row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  padding: var(--soj-sp-6) var(--soj-sp-12);
  cursor: pointer;
  border-bottom: 1px solid var(--el-fill-color);
}

.cand-row:hover {
  background: var(--el-fill-color-light);
}

.cand-row.picked {
  background: var(--el-color-primary-light-9);
}

.cand-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.adjust-row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  padding: var(--soj-sp-6) var(--soj-sp-12);
  border-bottom: 1px solid var(--el-fill-color);
  cursor: grab;
  background: var(--el-bg-color);
}

.adjust-row:hover {
  background: var(--el-fill-color-light);
}

.drag-handle {
  color: var(--el-text-color-placeholder);
  cursor: grab;
}

.adjust-order {
  width: 32px;
  color: var(--el-text-color-secondary);
}

.adjust-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* 班级作业、考试和课堂 PK 在窄屏下保留完整题名与操作。 */
@media (max-width: 720px) {
  .picker-search { flex-wrap: wrap; }
  .picker-search .el-input { flex-basis: 100%; }
  .picker-cols { grid-template-columns: minmax(0, 1fr); }
  .cand-list, .picked-list { height: min(32vh, 260px); }
  .cand-title, .adjust-title { white-space: normal; overflow-wrap: anywhere; }
  .adjust-row { padding-inline: var(--soj-sp-6); gap: var(--soj-sp-6); }
}
</style>
