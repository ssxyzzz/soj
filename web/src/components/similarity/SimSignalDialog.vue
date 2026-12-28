<script setup lang="ts">
// 线索弹窗（v0.104.12）：某生某题一行的线索依据——每条线索的说明 + 证据行，下方是该份提交的代码
// （CodePane 只读窗）。只给线索不给判定：弹窗头部写明「线索只是迹象」。「提交突变」可一键与同题
// 上一份对照；「同源组」列出组内其他成员、点人即对照（对照走 SimPairDialog，由页面统一挂载）。
// 代码按提交号回库取（simApi.code：只认本次结果池内的提交号）。
import { computed, ref, watch } from 'vue'

import { simApi } from '@/api'
import CodePane from '@/components/CodePane.vue'
import SubStatus from '@/components/SubStatus.vue'
import type { SimHint, SimHintCode, SimPairSide, SimRep, SimScopeQuery } from '@/types'
import { fmtDate } from '@/utils/format'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    scope: SimScopeQuery
    rep: SimRep | null
    hints: SimHint[]
    group?: SimRep[] // 该提交所在相似组的成员（含本人），「同源组」线索用
  }>(),
  { group: () => [] },
)
const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'compare', a: number, b: number): void // 请页面打开对照弹窗（本弹窗自行关闭让位）
  (e: 'tab', name: 'groups'): void // 请页面切到「相似组」页签
}>()

const show = computed({ get: () => props.modelValue, set: (v) => emit('update:modelValue', v) })
const loading = ref(false)
const side = ref<SimPairSide | null>(null)

// 线索标签色：文字类（惯用语 / 风格）琥珀、时间类（突变 / 即过 / 速通）红、同源组灰
function tagType(code: SimHintCode): 'danger' | 'warning' | 'info' {
  if (code === 'group') return 'info'
  return code === 'markers' || code === 'style' ? 'warning' : 'danger'
}

// 证据行「L12: 文本」→ 行号 + 文本；其它原样
const lineRe = /^L(\d+):\s?(.*)$/
function evidenceOf(lines: string[] | undefined): { ln: string; text: string }[] {
  return (lines ?? []).map((l) => {
    const m = lineRe.exec(l)
    return m ? { ln: `L${m[1]}`, text: m[2] } : { ln: '', text: l }
  })
}

const others = computed(() => props.group.filter((m) => m.sid !== props.rep?.sid))

async function load() {
  side.value = null
  const sid = props.rep?.sid
  if (!sid) return
  loading.value = true
  try {
    side.value = (await simApi.code(props.scope, sid)).a
  } catch {
    // 拦截器已提示（结果过期 / 不在本次范围）
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.rep?.sid] as const,
  ([open]) => {
    if (open) void load()
  },
  { immediate: true },
)

function compare(a: number, b: number) {
  show.value = false
  emit('compare', a, b)
}
</script>

<template>
  <el-dialog v-model="show" width="860" top="6vh" append-to-body>
    <template #header>
      <div v-if="rep" class="sig-title">
        <span>线索依据</span>
        <span class="who">
          <b>{{ rep.uname }}</b>
          <span class="mono dim">#{{ rep.sid }}</span>
          <span class="dim">题 {{ rep.pid }} · {{ rep.lang }} · {{ rep.lines }} 行 · {{ fmtDate(rep.at) }}</span>
          <SubStatus :status="rep.status" />
        </span>
      </div>
    </template>

    <div v-if="rep" v-loading="loading" class="sig-body">
      <el-alert type="info" :closable="false" show-icon title="线索只是迹象，不是判定">
        初学者写法趋同、习惯写注释的学生也可能命中。是否代写 / 抄袭请结合代码对照与本人以往提交判断；
        系统不会自动处罚，处置走「取消成绩」。
      </el-alert>

      <div v-for="h in hints" :key="h.code" class="hint">
        <div class="hint-head">
          <el-tag :type="tagType(h.code)" size="small">{{ h.title }}</el-tag>
          <span class="detail">{{ h.detail }}</span>
        </div>
        <ul v-if="h.evidence?.length" class="ev">
          <li v-for="(e, i) in evidenceOf(h.evidence)" :key="i">
            <span v-if="e.ln" class="ln mono">{{ e.ln }}</span>
            <span>{{ e.text }}</span>
          </li>
        </ul>
        <div class="hint-actions">
          <el-button v-if="h.code === 'jump' && rep.prev_sid" size="small" type="primary" plain @click="compare(rep.sid, rep.prev_sid)">
            与上一份 #{{ rep.prev_sid }} 对照
          </el-button>
          <template v-if="h.code === 'group'">
            <button v-for="m in others" :key="m.sid" type="button" class="member" @click="compare(rep.sid, m.sid)">
              {{ m.uname }} <span class="mono">#{{ m.sid }}</span>
            </button>
            <el-button size="small" link type="primary" @click="show = false; emit('tab', 'groups')">在相似组里查看</el-button>
          </template>
          <router-link v-if="h.code === 'style'" :to="`/users/${rep.uid}`" target="_blank" class="profile">
            查看该生主页与提交记录
          </router-link>
        </div>
      </div>

      <div class="section-title code-title">这份代码</div>
      <CodePane v-if="side" :code="side.code" :language="side.lang" height="420px" />
      <div v-else-if="!loading" class="dim">代码读取失败——结果可能已过期，请重新扫描。</div>
    </div>
  </el-dialog>
</template>

<style scoped>
.sig-title {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: var(--soj-sp-12);
}

.sig-title .who {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-regular);
  color: var(--soj-ink-2);
}

.sig-body {
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-14);
  min-height: 160px;
}

.hint {
  padding: var(--soj-sp-12) var(--soj-sp-14);
  border: 1px solid var(--soj-line);
  border-radius: var(--soj-radius-card);
  background: var(--soj-surface-2);
}

.hint-head {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: var(--soj-sp-10);
}

.detail {
  font-size: var(--soj-fs-14);
  color: var(--soj-ink);
}

.ev {
  margin: var(--soj-sp-10) 0 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-4);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-2);
}

.ev li {
  display: flex;
  gap: var(--soj-sp-8);
  line-height: 1.6;
}

.ev .ln {
  flex: none;
  min-width: 44px;
  color: var(--soj-teal);
}

.hint-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-8);
  margin-top: var(--soj-sp-10);
}

.hint-actions:empty {
  display: none;
}

/* 组内成员胶囊：点人即对照 */
.member {
  border: 1px solid var(--soj-blue-line);
  border-radius: var(--soj-radius-pill);
  background: var(--soj-blue-soft);
  color: var(--soj-blue-deep);
  padding: var(--soj-sp-2) var(--soj-sp-10);
  font: inherit;
  font-size: var(--soj-fs-13);
  cursor: pointer;
}

.member:hover {
  background: var(--soj-blue);
  color: var(--soj-white);
}

.member .mono {
  opacity: 0.8;
}

.profile {
  font-size: var(--soj-fs-13);
  color: var(--soj-blue);
}

.code-title {
  margin-bottom: calc(var(--soj-sp-10) * -1);
}
</style>
