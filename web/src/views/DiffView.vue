<script setup lang="ts">
// 代码对比工具页（v0.47）：双栏贴代码 → @codemirror/merge 分屏/上下 diff，页脚「代码对比」入口。
// 登录后可用（requiresAuth）。v0.83 起显示恒为**原文**（原格式 + 注释保留），「过滤注释/忽略
// 空白」开关只改比对口径——结果区自 v0.104.12 抽成共用组件 MergeDiffView（代码查重对照弹窗
// 同款），归一 / 坐标映射 / 懒加载链路都在组件内；本页只管输入与选项。
import { computed, nextTick, ref, watch } from 'vue'

import { ElMessage } from 'element-plus'

import CodeEditor from '@/components/CodeEditor.vue'
import MergeDiffView from '@/components/MergeDiffView.vue'
import { languageOptions } from '@/utils/code'

const lang = ref('cpp')
const filterComments = ref(true)
// 忽略空白（v0.83）：同算法两份代码一份格式化一份压缩时整篇标差淹没真差异——字面量外
// 行内空白移除后仅剩内容差异。Python 缩进即语法禁用（watch 里联动回落）
const ignoreWs = ref(true)
const mode = ref<'split' | 'unified'>('split')
const srcA = ref('') // 参考代码（标程 / 正确版本）
const srcB = ref('') // 待比代码（学生 / 待查版本）
const compared = ref(false) // 首次「开始对比」后展示结果卡
const resultCard = ref<HTMLDivElement>()
const diffView = ref<InstanceType<typeof MergeDiffView>>()

function compare() {
  if (!srcA.value.trim() || !srcB.value.trim()) {
    ElMessage.warning('两侧代码都要填写')
    return
  }
  // 首次：结果卡挂载，组件自带构建；之后：文本可能改过，显式重比
  const first = !compared.value
  compared.value = true
  void nextTick().then(() => {
    if (!first) diffView.value?.rebuild()
    resultCard.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  })
}

function swap() {
  ;[srcA.value, srcB.value] = [srcB.value, srcA.value]
  if (compared.value) void nextTick().then(() => diffView.value?.rebuild())
}

function clearAll() {
  srcA.value = ''
  srcB.value = ''
  compared.value = false // 结果卡连同组件卸载（组件自毁视图）
}

// python3 切换时禁用忽略空白：缩进即语法，行首缩进移除会把不同逻辑错误等价——
// 已开则回落为关（提示一次），开关置灰
const wsDisabled = computed(() => lang.value === 'python3')
watch(wsDisabled, (d) => {
  if (d && ignoreWs.value) {
    ignoreWs.value = false
    ElMessage.info('Python 缩进即语法，不支持忽略空白')
  }
})
</script>

<template>
  <div class="page">
    <div class="page-head">
      <div class="kicker">CODE DIFF</div>
      <h1 class="page-title">代码对比<small>贴入两份代码查看差异；开关只改比对口径，差异区始终显示原文</small></h1>
    </div>

    <!-- 输入卡：工具栏 + 双栏编辑器 -->
    <div class="card tool-card">
      <div class="toolbar">
        <el-select v-model="lang" class="lang-sel">
          <el-option v-for="o in languageOptions" :key="o.value" :label="o.label" :value="o.value" />
        </el-select>
        <el-switch v-model="filterComments" active-text="过滤注释" />
        <el-tooltip content="移除缩进与运算符旁空格再比对（字符串内空格保留）；Python 缩进即语法不可用" placement="top">
          <span>
            <el-switch v-model="ignoreWs" :disabled="wsDisabled" active-text="忽略空白" />
          </span>
        </el-tooltip>
        <el-radio-group v-model="mode">
          <el-radio-button value="split">分屏对比</el-radio-button>
          <el-radio-button value="unified">上下对比</el-radio-button>
        </el-radio-group>
        <span class="tb-spacer"></span>
        <el-button @click="swap">交换左右</el-button>
        <el-button @click="clearAll">清空</el-button>
        <el-button type="primary" @click="compare">开始对比</el-button>
      </div>
      <div class="inputs">
        <div class="input-col">
          <div class="input-label">参考代码（标程 / 正确版本）</div>
          <CodeEditor v-model="srcA" :language="lang" height="300px" :autocomplete="false" placeholder="贴入参考代码…" />
        </div>
        <div class="input-col">
          <div class="input-label">待比代码（学生 / 待查版本）</div>
          <CodeEditor v-model="srcB" :language="lang" height="300px" :autocomplete="false" placeholder="贴入待比代码…" />
        </div>
      </div>
    </div>

    <!-- 结果卡：首次对比后出现；高度收口，长代码靠相同段折叠 + 区内滚动 -->
    <div v-if="compared" ref="resultCard" class="card tool-card result-card">
      <div class="result-head">
        <span class="result-title">差异结果</span>
        <span class="result-hint">{{
          [
            ignoreWs && !wsDisabled ? '忽略空白：空白差异不高亮' : '',
            filterComments ? '过滤注释：纯注释差异不高亮' : '',
            ignoreWs || filterComments ? '显示原文' : '原文对比：空白与注释差异同样标出',
          ]
            .filter(Boolean)
            .join('，')
        }}</span>
      </div>
      <MergeDiffView
        ref="diffView"
        :a="srcA"
        :b="srcB"
        :lang="lang"
        :mode="mode"
        :strip-comments="filterComments"
        :ignore-ws="ignoreWs && !wsDisabled"
      />
    </div>
  </div>
</template>

<style scoped>
.tool-card {
  padding: var(--soj-sp-20);
}

/* toolbar 形态收编全局 .toolbar（flex/wrap/gap/mb），本地只留增量 */

.lang-sel {
  width: 128px;
}

.tb-spacer {
  flex: 1;
}

.inputs {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--soj-sp-16);
  margin-top: var(--soj-sp-16);
}

.input-label {
  font-size: var(--soj-fs-14);
  font-weight: var(--soj-fw-emphasis);
  color: var(--soj-ink-2);
  margin-bottom: var(--soj-sp-8);
}

/* <992px 折单列（与 PageShell 双列折叠同断点口径） */
@media (max-width: 992px) {
  .inputs {
    grid-template-columns: 1fr;
  }
}

.result-card {
  margin-top: var(--soj-sp-16);
}

.result-head {
  display: flex;
  align-items: baseline;
  gap: var(--soj-sp-12);
  margin-bottom: var(--soj-sp-12);
}

.result-title {
  font-size: var(--soj-fs-16);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
}

.result-hint {
  font-size: var(--soj-fs-small);
  color: var(--soj-ink-3);
}
</style>
