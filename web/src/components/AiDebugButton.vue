<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

import { aiTutorApi, type AiDebugSource } from '@/api'
import MdView from '@/components/MdView.vue'
import { useUserStore } from '@/stores/user'
import type { Submission } from '@/types'
import { isQueueStatus } from '@/utils/format'

const props = defineProps<{ submission: Submission; source?: AiDebugSource }>()
const user = useUserStore()
const sid = computed(() => {
  const s = props.submission
  return user.token && s.code && !s.is_objective && s.status && s.status !== 'Accepted' && !isQueueStatus(s.status)
    ? s.id : 0
})
const canRequest = computed(() =>
  !!props.source || props.submission.user_id === user.uid || user.can('submission.view.all'),
)
const status = ref<Awaited<ReturnType<typeof aiTutorApi.status>>>()
const content = ref('')
const show = ref(false)
const busy = ref(false)
const name = computed(() => status.value?.name || 'AI')
const cost = computed(() => {
  const s = status.value
  if (!s) return ''
  if (s.free) return s.daily_left === -1 ? '' : '1 次'
  return `${s.debug_price} ${user.jadeCurrency || '玉'}`
})
const costLabel = computed(() => cost.value ? `（${cost.value}）` : '')
const exhausted = computed(() => status.value?.daily_left === 0)
const buttonTitle = computed(() => {
  if (content.value) return '免费查看，不消耗玉或次数'
  if (props.submission.user_id !== user.uid && !exhausted.value) return '由你发起分析，你和提交者均可免费回看'
  return undefined
})
const buttonText = computed(() => {
  if (content.value) return '查看找 bug 结果'
  if (exhausted.value) return '找 bug（今日次数已用完）'
  return `${name.value} 找 bug${costLabel.value}`
})

// 只在展开一份代码时查历史。等待历史返回再开放付费按钮，切换账号或提交时丢弃旧响应。
let revision = 0
watch([sid, () => user.uid, canRequest], async ([id, , request], _, onCleanup) => {
  const current = ++revision
  onCleanup(() => { revision++ })
  status.value = undefined
  content.value = ''
  show.value = false
  busy.value = false
  if (!id) return
  try {
    const [result, info] = await Promise.all([
      aiTutorApi.result(id),
      request ? aiTutorApi.status(props.submission.problem_id).catch(() => undefined) : undefined,
    ])
    if (current !== revision) return
    content.value = result.content_html
    status.value = info
  } catch {
    // 查历史失败时保留拦截器提示，不能当作从未分析过。
  }
}, { immediate: true })

async function generate() {
  const id = sid.value
  const uid = user.uid
  const current = revision
  const info = status.value
  if (!id || !info?.enabled || busy.value || exhausted.value) return
  const action = content.value ? '重新生成' : '分析'
  busy.value = true
  try {
    if (!info.free) {
      const sharing = props.submission.user_id === uid ? '' : '提交者也可以免费查看结果。'
      const question = content.value
        ? `花 ${cost.value}重新生成提交 #${id} 的分析？`
        : `花 ${cost.value}让 ${name.value} 分析提交 #${id} 的代码并给出修正建议？`
      await ElMessageBox.confirm(
        question + sharing,
        `${name.value} 找 bug`,
        { confirmButtonText: `${cost.value}${action}`, cancelButtonText: '再想想', type: 'info' },
      )
    }
    if (current !== revision) return
    show.value = true
    const result = await aiTutorApi.debug(id, props.source)
    if (uid === user.uid) user.setJade(result.balance, user.jadeCurrency || '玉')
    if (current !== revision) return
    content.value = result.content_html
    if (info.daily_left && info.daily_left > 0) info.daily_left--
    ElMessage.success('分析完成')
  } catch {
    // 取消确认不调用 AI，重新生成失败时仍可查看之前的结果。
    if (current === revision && !content.value) show.value = false
  } finally {
    if (current === revision) busy.value = false
  }
}
</script>

<template>
  <el-button
    v-if="content || status?.enabled"
    link
    type="warning"
    size="small"
    :loading="busy"
    :disabled="!content && exhausted"
    :title="buttonTitle"
    @click="content ? show = true : generate()"
  >
    ✦ {{ buttonText }}
  </el-button>
  <el-dialog v-model="show" :title="`找 bug · #${sid}`" :show-close="false" width="960" top="6vh" append-to-body>
    <template #header>
      <div class="debug-head">
        <span class="debug-title">✦ {{ name }} · 找 bug · #{{ sid }}</span>
        <span class="debug-actions">
          <el-button v-if="status?.enabled" size="small" type="warning" :disabled="exhausted" :loading="busy" @click="generate">
            {{ exhausted ? '今日次数已用完' : `重新生成${costLabel}` }}
          </el-button>
          <el-button size="small" @click="show = false">关闭</el-button>
        </span>
      </div>
    </template>
    <div v-loading="busy" class="debug-body">
      <MdView v-if="content" :html="content" variant="compact" />
    </div>
  </el-dialog>
</template>

<style scoped>
.debug-head,
.debug-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--soj-sp-8);
}

.debug-title {
  font-size: var(--soj-fs-16);
  font-weight: var(--soj-fw-bold);
  color: var(--soj-heading);
}

.debug-body {
  min-height: 160px;
  max-height: 64vh;
  overflow: auto;
}
</style>
