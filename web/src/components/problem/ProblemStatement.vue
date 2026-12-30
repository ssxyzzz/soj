<script setup lang="ts">
import { computed, ref } from 'vue'
import { problemApi } from '@/api'
import { useUserStore } from '@/stores/user'
import FavoriteStar from './FavoriteStar.vue'
// 题面（v3-full 重制）：不再套白卡、直接立于画布——面包屑上方由父视图渲染；
// 结构 = kicker PROBLEM + 右上 96px 描边空心题号 + 32/800 标题（pid 胶囊 + 标题 +
// 题型）+ prob-meta 分格条（时间/内存/通过数/收藏/难度/知识点/标签）+ 提示区 + 题面正文。
// 详情页主列、在线编程左栏共用。
import { FileText, Maximize2, Minimize2 } from 'lucide-vue-next'
import CopyButton from '@/components/CopyButton.vue'
import MdView from '@/components/MdView.vue'
import TierBadge from '@/components/TierBadge.vue'
import { useImmersiveMode } from '@/composables/useImmersiveMode'
import { useMetaTreeStore } from '@/stores/metaTree'
import { useTagTreeStore } from '@/stores/tagtree'
import { fmtMem, fmtSec } from '@/utils/format'
import type { ProblemDetail } from '@/types'

// 题面专注模式（v0.79）：限制条右端展开/收起钮，点击铺满浏览器视口（隐导航栏+右栏卡片）
const { focused: stmtFocus, toggle: toggleStmtFocus } = useImmersiveMode()

const props = defineProps<{
  problem: ProblemDetail
  hideFavorite?: boolean
  fileIo?: boolean
}>()

const tagStore = useTagTreeStore()
tagStore.ensure()

const metaStore = useMetaTreeStore()
metaStore.ensure()

// 客观题（v0.9.3）：整卷题型摘要徽章（全同型给具体类型，混合给「客观题」）
const isObjective = computed(() => props.problem.type === 'objective')
const objectiveLabel = computed(() => {
  const qs = props.problem.questions ?? []
  if (!qs.length) return '客观题'
  const kinds = new Set(qs.map((q) => q.kind))
  if (kinds.size > 1) return `客观题 · ${qs.length} 题`
  const map: Record<string, string> = { single: '单选题', multiple: '多选题', judge: '判断题', blank: '填空题' }
  return map[qs[0].kind] ?? '客观题'
})

// 客观题直接判分，交互题通过管道通信，两者都不使用场次的文件读写设置。
const ioFiles = computed(() => {
  if (!props.fileIo || isObjective.value || props.problem.type === 'interactive') return []
  return [
    { label: '输入文件', name: props.problem.file_io_input || 'problem.in' },
    { label: '输出文件', name: props.problem.file_io_output || 'problem.out' },
  ]
})

// 函数题/交互题徽章（v0.9.1/v0.9.2）
const kindLabel = computed(() => {
  if (props.problem.type === 'objective') return objectiveLabel.value
  if (props.problem.type === 'function') return '函数题'
  if (props.problem.type === 'interactive') return '交互题'
  return ''
})

const user = useUserStore()
const savingStar = ref(false)
const emit = defineEmits<{ favorite: [id: number, value: boolean] }>()
async function toggleStar() {
  if (savingStar.value) return
  const { id } = props.problem
  savingStar.value = true
  try {
    const { favorited } = await problemApi.toggleFavorite(id)
    if (id === props.problem.id) emit('favorite', id, favorited)
  } catch {
    // 失败时保持原状态，错误由请求层提示。
  } finally {
    savingStar.value = false
  }
}

// 知识点（prob-meta 元信息条格）：格内只露「知识点」label 保一行，悬停立即浮层
// 平铺全量 chips（2026-11-01：原格内平铺/展开随名字变长挤成两行，撤）；chip 挂
// 五级层级色与题库列表 FitTags 统一
const metaTags = computed(() =>
  (props.problem.tags ?? []).map((id) => ({ id, name: tagStore.nameOf(id), lv: tagStore.levelOf(id) })),
)

// 标签（标签树：地区/赛事/题库/年份，格内同知识点收敛、悬停浮层平铺；
// 2026-11-01「来源」更名「标签」）
const labelTags = computed(() =>
  (props.problem.meta_tags ?? []).map((id) => ({ id, name: metaStore.nameOf(id) })),
)

</script>

<template>
  <div class="statement">
    <div class="prob-head">
      <span class="soj-big-no" aria-hidden="true">{{ problem.id }}</span>
      <div class="kicker">PROBLEM</div>
      <h1 class="prob-title">
        <span class="pid mono">P{{ problem.id }}</span>
        <span class="t">{{ problem.title }}</span>
        <el-tag v-if="kindLabel" size="small" class="kind-tag ptype-tag">{{ kindLabel }}</el-tag>
      </h1>
    </div>

    <!-- v3 prob-meta 分格条：时限/内存/通过数/难度/知识点/标签（难度在知识点左）。
         知识点/标签格只露 label，窄屏按主列宽度分行，悬停立即浮层平铺全量 chips
         （2026-11-01：原格内平铺/展开随名字变长把分格条挤成两行，撤） -->
    <div class="soj-prob-meta">
      <template v-if="!isObjective">
        <div class="cell">时间 <b class="mono">{{ fmtSec(problem.time_limit_ms) }}</b></div>
        <div class="cell">内存 <b class="mono">{{ fmtMem(problem.memory_limit_kb) }}</b></div>
        <!-- 赛时隐藏成绩（v0.87）服务端不下发 submit_count：整格隐藏（同难度格口径），非 0/0 假象 -->
        <div v-if="problem.submit_count != null" class="cell">
          <b class="mono">{{ problem.accepted_count ?? 0 }}</b> 通过 ／
          <b class="mono">{{ problem.submit_count }}</b> 提交
        </div>
      </template>
      <div v-else class="cell">客观题 · <b>{{ problem.questions?.length ?? 0 }}</b> 小题</div>
      <FavoriteStar
        v-if="user.token && !hideFavorite && !problem.locked && problem.favorite != null"
        cell :active="problem.favorite" :busy="savingStar" @toggle="toggleStar"
      />
      <!-- 赛时隐藏难度（hideMeta）时服务端不下发 difficulty，整格隐藏而非按 D3 兜底 -->
      <div v-if="problem.difficulty != null" class="cell diff-cell">
        <TierBadge :tier="problem.difficulty" kind="difficulty" />
      </div>
      <div v-if="metaTags.length" class="cell">
        <el-tooltip placement="top" effect="light">
          <template #content>
            <div class="tag-pop">
              <span
                v-for="t in metaTags"
                :key="t.id"
                class="soj-tagchip meta-chip"
                :class="`lv-${t.lv}`"
              >{{ t.name }}</span>
            </div>
          </template>
          <span class="tag-brief">知识点</span>
        </el-tooltip>
      </div>
      <div v-if="labelTags.length" class="cell">
        <el-tooltip placement="top" effect="light">
          <template #content>
            <div class="tag-pop">
              <span v-for="t in labelTags" :key="t.id" class="soj-tagchip meta-chip src-chip">{{ t.name }}</span>
            </div>
          </template>
          <span class="tag-brief">标签</span>
        </el-tooltip>
      </div>
      <button
        type="button"
        class="focus-btn"
        :title="stmtFocus ? '退出专注模式 (Esc)' : '专注模式：铺满显示题面'"
        :aria-label="stmtFocus ? '退出专注模式' : '进入专注模式'"
        @click="toggleStmtFocus"
      >
        <component :is="stmtFocus ? Minimize2 : Maximize2" :size="16" />
      </button>
      <div v-if="ioFiles.length" class="file-io">
        <span class="io-title"><FileText :size="16" aria-hidden="true" />文件读写</span>
        <div class="io-files">
          <div v-for="file in ioFiles" :key="file.label + file.name" class="io-file">
            <span>{{ file.label }}</span>
            <code class="mono">{{ file.name }}</code>
            <CopyButton
              class="io-copy" :text="file.name"
              :aria-label="`复制${file.label}名`" :success-msg="`${file.label}名已复制`"
            />
          </div>
        </div>
      </div>
    </div>

    <!-- 交互题（v0.9.2）：交互方式说明（选手不读输入文件，通过 stdin/stdout 与交互器通信）；
         ptype-alert = 题型徽章同族浅青（main.css） -->
    <el-alert
      v-if="problem.type === 'interactive'"
      type="info"
      :closable="false"
      class="statement-alert ptype-alert"
      show-icon
      title="本题为交互题：通过标准输入输出与评测器交互"
      description="评测器会实时读取你的输出并回应，按题面约定的协议交替读写；不要使用文件读写。仅支持 C / C++。"
    />
    <!-- 尚未上传测试数据的编程题保留独立提示。 -->
    <el-alert
      v-if="!isObjective && problem.has_cases === false"
      type="warning"
      :closable="false"
      class="statement-alert notice-alert"
      show-icon
      title="本题暂无测试数据，不可提交"
    />
    <MdView :html="problem.description_html ?? ''" annotatable />
  </div>
</template>

<style scoped>
/* v0.79 专注模式钮：限制条最右端（用户圈点位）——margin-left:auto 顶到条尾，
   左分隔线与 cell+cell 同族；hover 浅蓝底提示可点 */
.focus-btn {
  margin-left: auto;
  align-self: stretch;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 46px;
  flex: 0 0 auto;
  border: none;
  border-left: 1px solid var(--soj-line);
  background: transparent;
  color: var(--soj-ink-2);
  cursor: pointer;
  transition: all 0.18s;
}

.focus-btn:hover {
  color: var(--soj-blue);
  background: var(--soj-blue-soft);
}

.statement { container: statement / inline-size; }

/* 题号单占一列，标题换行时也不会压到描边。 */
.prob-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  column-gap: var(--soj-sp-16);
  padding: var(--soj-sp-6) 0 var(--soj-sp-16);
}

.prob-title {
  margin: 0;
  font-size: var(--soj-fs-prob-title);
  font-weight: var(--soj-fw-heavy);
  letter-spacing: -0.6px;
  line-height: 1.3;
  color: var(--soj-heading);
  display: flex;
  align-items: center;
  gap: var(--soj-sp-14);
  flex-wrap: wrap;
}

/* v3 .pid：mono 主蓝浅底胶囊 */
.pid {
  flex: 0 0 auto;
  font-size: var(--soj-fs-16);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-blue);
  background: var(--soj-blue-soft);
  padding: 4px 12px;
  border-radius: 10px;
}

.prob-title .t {
  min-width: 0;
  overflow-wrap: anywhere;
  text-wrap: balance;
}

.kind-tag {
  flex: 0 0 auto;
}

@container statement (max-width: 840px) {
  .prob-head { grid-template-columns: minmax(0, 1fr); }
  .soj-big-no { display: none; }

  .soj-prob-meta .cell,
  .soj-prob-meta .focus-btn {
    min-height: 44px;
    box-sizing: border-box;
    justify-content: center;
    padding: var(--soj-sp-8) var(--soj-sp-6);
    border: 0;
    box-shadow: 1px 0 var(--soj-line), 0 1px var(--soj-line);
  }

  .soj-prob-meta .cell { flex: 1 0 112px; }
  .soj-prob-meta .fav-btn.cell, .soj-prob-meta .focus-btn { flex: 0 0 50px; width: auto; }
}

@container statement (max-width: 520px) {
  .prob-title {
    gap: var(--soj-sp-8);
    font-size: var(--soj-fs-22);
    letter-spacing: normal;
  }

  .pid { font-size: var(--soj-fs-14); }
  .prob-title .t { flex: 1 1 180px; }
  .soj-prob-meta { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .soj-prob-meta .focus-btn, .soj-prob-meta .fav-btn.cell { width: 100%; }
  .soj-prob-meta .cell { gap: var(--soj-sp-4); flex-wrap: wrap; }
  .soj-prob-meta .focus-btn:nth-child(odd) { grid-column: 1 / -1; }
}

.file-io {
  box-sizing: border-box;
  flex: 0 0 100%;
  grid-column: 1 / -1;
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-items: center;
  gap: var(--soj-sp-8) var(--soj-sp-24);
  min-width: 0;
  border-top: 1px solid var(--soj-line);
  padding: var(--soj-sp-10) var(--soj-sp-20);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-2);
}

/* 两个文件按实际名称宽度整组换行，单个文件名过长才在内部折行。 */
.io-files {
  display: flex;
  flex-wrap: wrap;
  gap: var(--soj-sp-8) var(--soj-sp-24);
  min-width: 0;
}

.io-title, .io-file {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
  min-width: 0;
}

.io-title { color: var(--soj-heading); font-weight: var(--soj-fw-emphasis); }
.io-title svg { color: var(--soj-blue); }
.io-file > span, .io-copy { flex: none; }
.io-copy { min-width: 44px; }
.io-file code {
  min-width: 0;
  padding: var(--soj-sp-2) var(--soj-sp-8);
  border-radius: var(--el-border-radius-small);
  background: var(--soj-blue-soft);
  color: var(--soj-blue-deep);
  font-weight: var(--soj-fw-emphasis);
  line-height: 1.5;
  overflow-wrap: anywhere;
  user-select: all;
}

@container statement (max-width: 600px) {
  .file-io {
    column-gap: var(--soj-sp-16);
    padding-inline: var(--soj-sp-12);
  }
}

@container statement (max-width: 340px) {
  .file-io { grid-template-columns: minmax(0, 1fr); }
}

.statement-alert { margin-top: var(--soj-sp-16); }

.meta-chip {
  height: 20px;
  cursor: default;
  flex: none;
  /* 五级层级色（--lv 由全局 .lv-N 注入）：与题库列表 FitTags 统一（修复⑰） */
  color: var(--lv);
  background: var(--lv-bg);
  border-color: var(--lv-border);
}

/* 悬停浮层（el-tooltip light 内容）：全量 chips 平铺，样式同格内原展开态；
   格内只露 label 不占宽，浮层随内容自适应换行（2026-11-01） */
.tag-pop {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  max-width: min(360px, 80vw);
}

/* 浮层 chip 提到 13px 档（全局 soj-tagchip 12px 偏小，2026-11-01 反馈；只提浮层，
   题库列表等可点击筛选 chip 不动） */
.tag-pop .meta-chip {
  font-size: var(--soj-fs-13);
}

/* 标签 chips：单色中性（石墨蓝），与知识树五级色区分（2026-10-25 双树） */
.src-chip {
  color: var(--soj-ink-2);
  background: var(--soj-surface-2);
  border-color: var(--soj-line-2);
}
</style>
