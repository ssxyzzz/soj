<script setup lang="ts">
// AI 助教配置 + 调用审计面板（v0.33-③/④，root）：供应商多档（GLM/DeepSeek 预设快捷
// 填充 + 自定义 OpenAI 兼容）、key 只写不回显（留空 = 不改）、启用档切换、计费参数
//（每日上限/定价锚说明/等级折扣两档）、调用审计表（tokens/费用/成败）。
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { adminApi } from '@/api'

// Base URL 输入框的占位提示。放在脚本常量里而不直接写在模板属性上（v0.104.1）：vue-tsc 3 对
// 「作用域插槽里的元素属性值含 //」会误报插槽参数未定义（TS2304），与代码本身无关；挪出来即过
const baseUrlHint = 'https://…（OpenAI 兼容根地址）'

interface ProviderRow {
  name: string
  base_url: string
  api_key: string // 发送时空串 = 不改；回显侧只有 has_key
  model: string
  has_key?: boolean
}

const loading = ref(false)
const saving = ref(false)
const providers = ref<ProviderRow[]>([])
const active = ref('')
const dailyLimit = ref(5)
const staffDailyLimit = ref(20) // 特权层（教师/管理员）每日上限，0 = 不限；root 恒不限
const tutorName = ref('小玉')

// 预设快捷填充（点击填入 BaseURL + 推荐模型；key 仍需手填）
const presets: Record<string, { base_url: string; model: string }> = {
  GLM: { base_url: 'https://open.bigmodel.cn/api/paas/v4', model: 'glm-4.6' },
  DeepSeek: { base_url: 'https://api.deepseek.com', model: 'deepseek-chat' },
}

function addProvider(preset?: string) {
  const p = preset ? presets[preset] : { base_url: '', model: '' }
  providers.value.push({
    name: preset ?? '',
    base_url: p.base_url,
    api_key: '',
    model: p.model,
    has_key: false,
  })
}

function removeProvider(i: number) {
  if (providers.value[i]?.name === active.value) active.value = ''
  providers.value.splice(i, 1)
}

async function load() {
  loading.value = true
  try {
    const r = await adminApi.aiConfig()
    providers.value = (r.providers ?? []).map((p) => ({ ...p, api_key: '' }))
    active.value = r.active ?? ''
    dailyLimit.value = r.daily_limit ?? 5
    staffDailyLimit.value = r.staff_daily_limit ?? 20
    tutorName.value = r.tutor_name ?? '小玉'
  } finally {
    loading.value = false
  }
}

async function save() {
  if (active.value && !providers.value.some((p) => p.name === active.value)) {
    ElMessage.warning('启用档不存在')
    return
  }
  saving.value = true
  try {
    await adminApi.aiSaveConfig({
      providers: providers.value.map((p) => ({
        name: p.name, base_url: p.base_url, api_key: p.api_key, model: p.model,
      })),
      active: active.value,
      daily_limit: dailyLimit.value,
      staff_daily_limit: staffDailyLimit.value,
      tutor_name: tutorName.value.trim(),
    })
    ElMessage.success('AI 配置已保存')
    await load()
    await loadCalls()
  } finally {
    saving.value = false
  }
}

// ---- 调用审计（v0.51 游标分页：aiCalls 只增不减，页号 skip 深翻页线性放大弃用）----
interface AiCallRow {
  id: number; uid: number; pid: number; kind: string; tokens: number
  prompt_chars: number; cost: number; provider: string; model: string
  ok: boolean; err: string; at: string
}
const calls = ref<AiCallRow[]>([])
const callTotal = ref(0)
const pageCursors = ref<string[]>(['']) // 各页起点游标，pageCursors[0]='' 即首页
const pageIdx = ref(0)
const nextCursor = ref('') // 当前页响应的下一页游标；空 = 末页

async function loadCalls(idx = 0) {
  if (idx < 0 || pageCursors.value[idx] === undefined) return
  pageIdx.value = idx
  try {
    const r = await adminApi.aiCalls(pageCursors.value[idx])
    calls.value = r.list
    callTotal.value = r.total
    nextCursor.value = r.next_cursor
    // 首次翻到的页登记其下一页起点（回翻不覆盖已登记游标）
    if (pageCursors.value[idx + 1] === undefined && r.next_cursor) {
      pageCursors.value[idx + 1] = r.next_cursor
    }
  } catch {
    /* 静默 */
  }
}

// 类型名对齐学生端 AiTutorPanel 现行两级（理解题目/算法思路）；hint3 为旧三级方案遗留，仅旧审计行回退显示
const kindText: Record<string, string> = { hint1: '理解题目', hint2: '算法思路', hint3: '实现要点（旧）', debug: '找 bug' }

onMounted(() => {
  load()
  loadCalls()
})
</script>

<template>
  <AdminCard v-loading="loading" title="AI 助教" tip="没有可用供应商时，学生端不显示 AI 助教入口。API Key 留空时保留已保存的密钥。">
    <template #tools>
      <el-button @click="addProvider('GLM')">+ GLM</el-button>
      <el-button @click="addProvider('DeepSeek')">+ DeepSeek</el-button>
      <el-button @click="addProvider()">+ 自定义</el-button>
    </template>
    <template #actions>
      <el-button type="primary" :loading="saving" @click="save">保存设置</el-button>
    </template>

    <h3 class="section-title">模型供应商</h3>
    <el-table :data="providers" size="small" empty-text="还没有供应商——用上方 GLM / DeepSeek 预设快速添加">
      <el-table-column label="启用" width="60">
        <template #default="{ row }">
          <el-radio v-model="active" :value="row.name"><span /></el-radio>
        </template>
      </el-table-column>
      <el-table-column label="配置名称" width="140">
        <template #default="{ row }"><el-input v-model="row.name" maxlength="32" placeholder="如 glm / ds" /></template>
      </el-table-column>
      <el-table-column label="接口地址" min-width="230">
        <template #default="{ row }"><el-input v-model="row.base_url" :placeholder="baseUrlHint" /></template>
      </el-table-column>
      <el-table-column label="API Key" width="190">
        <template #default="{ row }">
          <el-input
            v-model="row.api_key" type="password" show-password
            :placeholder="row.has_key ? '已配置（留空不改）' : 'sk-…'"
          />
        </template>
      </el-table-column>
      <el-table-column label="模型" width="160">
        <template #default="{ row }"><el-input v-model="row.model" placeholder="glm-4.6 / deepseek-chat" /></template>
      </el-table-column>
      <el-table-column label="操作" width="70">
        <template #default="{ $index }">
          <el-button size="small" link type="danger" @click="removeProvider($index)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>

    <h3 class="section-title">使用与计费</h3>
    <AdminForm>
      <SettingRow label="助教名称" hint="学生看到的助教名称，最多 12 个字。">
        <el-input v-model="tutorName" maxlength="12" />
      </SettingRow>
      <SettingRow label="学生每日上限" unit="次" hint="每名学生每天获取提示和查找错误的次数合并计算。">
        <el-input-number v-model="dailyLimit" :min="1" :max="100" />
      </SettingRow>
      <SettingRow label="教师与管理员每日上限" unit="次" hint="免费使用，填 0 不限。超级管理员不受限制。">
        <el-input-number v-model="staffDailyLimit" :min="0" :max="1000" />
      </SettingRow>
      <SettingRow label="计费规则" tip="两级提示按约 1∶2 分配，基础价格向下取整，每次至少 1 玉。等级折扣在此基础上计算。" wide>
        两级提示合计为题解价的 70%，查错为 90%。
      </SettingRow>
    </AdminForm>

    <h3 class="section-title">调用审计</h3>
    <el-table :data="calls" size="small" empty-text="还没有 AI 调用">
      <el-table-column prop="at" label="时间" width="140" />
      <el-table-column prop="uid" label="用户" width="70" />
      <el-table-column prop="pid" label="题目" width="70" />
      <el-table-column label="类型" width="80">
        <template #default="{ row }">{{ kindText[row.kind] ?? row.kind }}</template>
      </el-table-column>
      <el-table-column prop="tokens" label="Token 数" width="90" />
      <el-table-column prop="prompt_chars" label="素材字符" width="90" />
      <el-table-column label="费用" width="70">
        <template #default="{ row }">{{ row.cost }} 玉</template>
      </el-table-column>
      <el-table-column prop="provider" label="供应商" width="90" />
      <el-table-column label="结果" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <el-tag v-if="row.ok" type="success" size="small" effect="plain">成功</el-tag>
          <el-tag v-else type="danger" size="small" effect="plain">失败</el-tag>
          <span v-if="row.err" class="dim" style="margin-left: var(--soj-sp-6)">{{ row.err }}</span>
        </template>
      </el-table-column>
    </el-table>
    <!-- 审计记录用游标翻页，只能前后移动。 -->
    <div v-if="callTotal > 20" class="pager audit-pager button-row">
      <span class="dim">共 {{ callTotal }} 条</span>
      <el-button size="small" :disabled="pageIdx === 0" @click="loadCalls(pageIdx - 1)">上一页</el-button>
      <el-button size="small" :disabled="!nextCursor" @click="loadCalls(pageIdx + 1)">下一页</el-button>
    </div>
  </AdminCard>
</template>

<style scoped>
.audit-pager {
  align-items: center;
  flex-wrap: wrap;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-13);
}
</style>
