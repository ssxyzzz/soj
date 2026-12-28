<script setup lang="ts">
// 代码查重对照弹窗（v0.104.12）：两份提交并排——头部两人 + 提交时间（早的一侧标「早 N 分钟」）+
// 两方向相似度 + 最长相同片段；正文复用 MergeDiffView（分屏 / 上下，比对口径忽略注释与空白差异，
// 差异区显示代码原文）；开关「变量名归一」把两侧换成服务端算好的改名文本（v1、v2…，标准库名保留）
// ——改了变量名的抄写在这个视图下零差异。底部每侧「取消成绩」（危险幽灵钮，持权限位才出，原因
// 预填「与 XX 的提交相似度 N%」可改）+「提交详情」（复用评测详情弹窗）。只列不罚：处置仍走取消成绩。
import { computed, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

import { simApi, submissionApi } from '@/api'
import MergeDiffView from '@/components/MergeDiffView.vue'
import SubStatus from '@/components/SubStatus.vue'
import SubmissionDetailDialog from '@/components/SubmissionDetailDialog.vue'
import { useUserStore } from '@/stores/user'
import type { SimPairData, SimPairSide, SimScopeQuery } from '@/types'
import { fmtDate } from '@/utils/format'

const props = defineProps<{
  modelValue: boolean
  scope: SimScopeQuery
  a: number // 提交号（顺序不限；弹窗内按提交时间排左右）
  b: number
}>()
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'cancelled', sid: number): void // 某侧成绩已取消（页面据此标记代表提交）
}>()

const userStore = useUserStore()
const show = computed({ get: () => props.modelValue, set: (v) => emit('update:modelValue', v) })
const loading = ref(false)
const pair = ref<SimPairData | null>(null)
const normalized = ref(false)
const mode = ref<'split' | 'unified'>('split')
const cancelling = ref(0)
const showDetail = ref(false)
const detailId = ref<number | null>(null)

// 左 = 提交早的那份；「早 N 分钟」挂在早的一侧
const early = computed<SimPairSide | null>(() =>
  pair.value ? (pair.value.a.at <= pair.value.b.at ? pair.value.a : pair.value.b) : null,
)
const late = computed<SimPairSide | null>(() =>
  pair.value ? (early.value === pair.value.a ? pair.value.b : pair.value.a) : null,
)
const lead = computed(() => {
  if (!early.value || !late.value) return ''
  const mins = Math.floor((new Date(late.value.at).getTime() - new Date(early.value.at).getTime()) / 60000)
  return mins >= 1 ? `早 ${mins} 分钟` : '同一分钟内'
})
const simPct = computed(() => Math.round((pair.value?.match.sim ?? 0) * 100))
const verbatimPct = computed(() => Math.round((pair.value?.match.verbatim ?? 0) * 100))
const earlyPct = computed(() => {
  if (!pair.value || !early.value) return 0
  return Math.round(((early.value === pair.value.a ? pair.value.match.sim_a : pair.value.match.sim_b) ?? 0) * 100)
})
const latePct = computed(() => {
  if (!pair.value || !late.value) return 0
  return Math.round(((late.value === pair.value.a ? pair.value.match.sim_a : pair.value.match.sim_b) ?? 0) * 100)
})
const leftText = computed(() => (normalized.value ? early.value?.renamed : early.value?.code) ?? '')
const rightText = computed(() => (normalized.value ? late.value?.renamed : late.value?.code) ?? '')

async function load() {
  pair.value = null
  if (!props.a || !props.b) return
  loading.value = true
  try {
    pair.value = await simApi.pair(props.scope, props.a, props.b)
  } catch {
    // 拦截器已提示（结果过期 / 不在本次范围）
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.a, props.b] as const,
  ([open]) => {
    if (open) {
      normalized.value = false
      void load()
    }
  },
  { immediate: true },
)

const canScoreCancel = computed(() => userStore.can('submission.score.cancel'))

async function cancelScore(side: SimPairSide) {
  const other = side === early.value ? late.value : early.value
  if (!other || cancelling.value) return
  let reason = ''
  try {
    const { value } = await ElMessageBox.prompt(
      `确定取消 #${side.sid} 的成绩吗？得分归零、状态「成绩已取消」，榜单/进度/经验同步回退；可随时点「恢复成绩」找回。`,
      '取消成绩',
      {
        confirmButtonText: '取消成绩',
        confirmButtonType: 'danger',
        cancelButtonText: '再想想',
        type: 'warning',
        inputValue: `与 ${other.uname} 的提交 #${other.sid} 相似度 ${simPct.value}%`,
        inputPlaceholder: '取消原因（可选，学生端可见）',
      },
    )
    reason = (value ?? '').trim()
  } catch {
    return
  }
  cancelling.value = side.sid
  try {
    await submissionApi.scoreCancel(side.sid, reason)
    side.score_cancelled = true
    ElMessage.success(`#${side.sid} 成绩已取消`)
    emit('cancelled', side.sid)
  } catch {
    // 拦截器已提示
  } finally {
    cancelling.value = 0
  }
}

function openDetail(sid: number) {
  detailId.value = sid
  showDetail.value = true
}
</script>

<template>
  <el-dialog v-model="show" width="1200" top="4vh" append-to-body @closed="pair = null">
    <template #header>
      <div class="pair-title">
        <span>代码对照</span>
        <span class="mono dim">#{{ a }} · #{{ b }}</span>
      </div>
    </template>

    <div v-loading="loading" class="pair-body">
      <template v-if="early && late && pair">
        <div class="pair-head">
          <div class="side">
            <div class="who">
              <b>{{ early.uname }}</b>
              <span class="mono dim">#{{ early.sid }}</span>
              <el-tag size="small" type="warning">{{ lead }}</el-tag>
              <el-tag v-if="early.score_cancelled" size="small" type="info">成绩已取消</el-tag>
            </div>
            <div class="meta">
              <SubStatus :status="early.status" />
              <span>{{ fmtDate(early.at) }}</span>
              <span>{{ early.lang }} · {{ early.lines }} 行</span>
            </div>
          </div>

          <div class="metrics">
            <div class="big">{{ simPct }}<small>%</small></div>
            <div class="lbl">相似度</div>
            <div class="tags">
              <el-tag v-if="verbatimPct >= 90" type="danger" size="small">逐字相同</el-tag>
              <el-tag v-else-if="simPct >= 50 && verbatimPct < 50" type="warning" size="small">改了变量名</el-tag>
              <el-tag v-if="pair.match.pivot_only" type="info" size="small">大组抽样</el-tag>
            </div>
            <div class="sub dim">
              原文一致度 {{ verbatimPct }}% · 最长相同片段 {{ pair.match.longest_lines }} 行 · 相同 {{ pair.match.chains }} 段
            </div>
            <div class="sub dim">相同片段覆盖：{{ early.uname }} {{ earlyPct }}% · {{ late.uname }} {{ latePct }}%</div>
          </div>

          <div class="side right">
            <div class="who">
              <el-tag v-if="late.score_cancelled" size="small" type="info">成绩已取消</el-tag>
              <span class="mono dim">#{{ late.sid }}</span>
              <b>{{ late.uname }}</b>
            </div>
            <div class="meta">
              <span>{{ late.lang }} · {{ late.lines }} 行</span>
              <span>{{ fmtDate(late.at) }}</span>
              <SubStatus :status="late.status" />
            </div>
          </div>
        </div>

        <div class="toolbar">
          <el-radio-group v-model="mode">
            <el-radio-button value="split">分屏对比</el-radio-button>
            <el-radio-button value="unified">上下对比</el-radio-button>
          </el-radio-group>
          <el-switch v-model="normalized" active-text="变量名归一" />
          <span class="dim hint">比对口径：忽略注释与空白差异；归一后两侧变量统一成 v1、v2…，改了变量名的抄写零差异</span>
        </div>

        <!-- 文本切换（原文 ⇄ 归一）用 key 重挂载：组件只在挂载 / 显式 rebuild 时构建；
             归一后两侧往往整篇相同，关掉相同段折叠才看得见「并排一致」 -->
        <MergeDiffView
          :key="normalized ? 'normalized' : 'raw'"
          :a="leftText"
          :b="rightText"
          :lang="early.lang"
          :mode="mode"
          :collapse="!normalized"
          strip-comments
          ignore-ws
          height="calc(100vh - 440px)"
          min-height="240px"
        />

        <div class="pair-foot">
          <div class="foot-side">
            <el-button
              v-if="canScoreCancel && !early.score_cancelled"
              type="danger"
              plain
              size="small"
              :loading="cancelling === early.sid"
              @click="cancelScore(early)"
            >
              取消成绩
            </el-button>
            <el-button size="small" @click="openDetail(early.sid)">提交详情</el-button>
          </div>
          <div class="foot-side right">
            <el-button size="small" @click="openDetail(late.sid)">提交详情</el-button>
            <el-button
              v-if="canScoreCancel && !late.score_cancelled"
              type="danger"
              plain
              size="small"
              :loading="cancelling === late.sid"
              @click="cancelScore(late)"
            >
              取消成绩
            </el-button>
          </div>
        </div>
      </template>
      <el-empty v-else-if="!loading" description="没有可对照的代码——结果可能已过期，请重新扫描" :image-size="60" />
    </div>
  </el-dialog>

  <SubmissionDetailDialog v-model="showDetail" :submission-id="detailId" />
</template>

<style scoped>
.pair-title {
  display: flex;
  align-items: baseline;
  gap: var(--soj-sp-12);
}

.pair-body {
  min-height: 200px;
}

/* 头部三格：两人分列两端，指标居中 */
.pair-head {
  display: grid;
  grid-template-columns: 1fr auto 1fr;
  gap: var(--soj-sp-16);
  align-items: center;
  margin-bottom: var(--soj-sp-14);
}

.side .who {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-16);
  color: var(--soj-heading);
}

.side .meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-10);
  margin-top: var(--soj-sp-6);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-2);
}

.side.right .who,
.side.right .meta {
  justify-content: flex-end;
}

.metrics {
  text-align: center;
  padding: var(--soj-sp-10) var(--soj-sp-20);
  border: 1px dashed var(--soj-line-2);
  border-radius: var(--soj-radius-card);
  background: var(--soj-surface-2);
  min-width: 260px;
}

.big {
  font-size: var(--soj-fs-34);
  font-weight: var(--soj-fw-heavy);
  line-height: 1.1;
  color: var(--soj-blue-deep);
  font-variant-numeric: tabular-nums;
}

.big small {
  font-size: var(--soj-fs-16);
  margin-left: var(--soj-sp-2);
}

.lbl {
  font-size: var(--soj-fs-small);
  color: var(--soj-ink-3);
}

.tags {
  display: flex;
  justify-content: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-6);
  margin-top: var(--soj-sp-8);
}

.tags:empty {
  display: none;
}

.sub {
  font-size: var(--soj-fs-small);
  margin-top: var(--soj-sp-4);
}

.hint {
  font-size: var(--soj-fs-small);
}

/* 底部动作：左右各管自己那一侧 */
.pair-foot {
  display: flex;
  justify-content: space-between;
  gap: var(--soj-sp-12);
  margin-top: var(--soj-sp-12);
}

.foot-side {
  display: flex;
  gap: var(--soj-sp-8);
}

@media (max-width: 768px) {
  .pair-head {
    grid-template-columns: 1fr;
  }

  /* 窄屏：指标格不再撑最小宽（320px 下会顶出弹窗 3px），内容自然换行 */
  .metrics {
    min-width: 0;
    padding: var(--soj-sp-10) var(--soj-sp-12);
  }

  .side.right .who,
  .side.right .meta {
    justify-content: flex-start;
  }

  .pair-foot {
    flex-direction: column;
  }

  .foot-side.right {
    justify-content: flex-end;
  }
}
</style>
