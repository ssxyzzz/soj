<script setup lang="ts">
// 等级面板（v0.11，root）：用户等级（名称/阈值）与难度等级（名称/双轨说明）双页签，
// 切换同题目管理的知识树/标签树 el-tabs 形制（2026-10-26 拆分）。
// 两个页签共用一份配置、任一侧保存都整体提交——后端 /admin/levelconfig 本就整体覆盖。
// 难度说明双轨（v0.95）：学生说明（题库说明卡/建题提示展示）+ AI 整理说明（详细知识点与
// 难度锚点 ≤2000 字，仅作 AI 整理判读素材、学生端不可见；空档回退学生说明）。
// 十阶档数与色轴固定不开放改。特效开关字段（effects_*）在配置里保留但 UI 已隐藏——
// v0.21 改版（2026-10-25）等级徽章回归实色炫彩版，特效链恒开、开关不再消费。
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { adminApi } from '@/api'
import { DEFAULT_LEVEL_NAMES, useLevelsStore } from '@/stores/levels'

const levels = useLevelsStore()

// 页签（2026-10-26 拆分）：user = 用户等级，difficulty = 难度等级
const lvTab = ref<'user' | 'difficulty'>('user')

const form = reactive({
  names: [...DEFAULT_LEVEL_NAMES],
  difficulty_names: [...DEFAULT_LEVEL_NAMES],
  difficulty_notes: Array.from({ length: 10 }, () => ''),
  difficulty_ai_notes: Array.from({ length: 10 }, () => ''),
  thresholds: [200, 600, 1400, 3000, 6200, 12600, 25400, 51000, 102200] as number[],
  effects_enabled: true,
  effects_tiers: Array.from({ length: 10 }, () => true),
})
const saving = ref(false)

onMounted(async () => {
  try {
    const { config } = await adminApi.getLevelConfig()
    form.names = [...config.names]
    form.difficulty_names = [...(config.difficulty_names?.length === 10 ? config.difficulty_names : config.names)]
    form.difficulty_notes = [...(config.difficulty_notes?.length === 10 ? config.difficulty_notes : Array.from({ length: 10 }, () => ''))]
    form.difficulty_ai_notes = [...(config.difficulty_ai_notes?.length === 10 ? config.difficulty_ai_notes : Array.from({ length: 10 }, () => ''))]
    form.thresholds = [...config.thresholds]
    form.effects_enabled = config.effects_enabled
    form.effects_tiers = [...config.effects_tiers]
  } catch {
    // 加载失败保留默认值展示
  }
})

async function save() {
  if (form.names.some((n) => !n.trim()) || form.difficulty_names.some((n) => !n.trim())) {
    ElMessage.warning('等级名称与难度名称均不能为空')
    return
  }
  for (let i = 1; i < form.thresholds.length; i++) {
    if (form.thresholds[i] <= form.thresholds[i - 1]) {
      ElMessage.warning('升级阈值需严格递增（累计经验）')
      return
    }
  }
  saving.value = true
  try {
    await adminApi.saveLevelConfig({
      names: form.names.map((n) => n.trim()),
      difficulty_names: form.difficulty_names.map((n) => n.trim()),
      difficulty_notes: form.difficulty_notes,
      difficulty_ai_notes: form.difficulty_ai_notes,
      thresholds: form.thresholds,
      effects_enabled: form.effects_enabled,
      effects_tiers: [...form.effects_tiers],
    })
    ElMessage.success('等级配置已保存')
    await levels.reload() // 刷新全局共享配置：排名/顶栏徽章名称即时跟随
  } finally {
    saving.value = false
  }
}

// 等级名旁的预览 chip（v0.21 实色炫彩版：与站点徽章同款特效链，Lv.3 起挂 fx）
function chipClass(i: number): Record<string, boolean> {
  const cls: Record<string, boolean> = { 'ulv-tag': true, [`ulv-${i + 1}`]: true }
  if (i + 1 >= 3) cls[`ulv-fx${i + 1}`] = true
  return cls
}

// 难度名预览 chip（与题库难度徽章同款静态浅色胶囊）
function diffChipClass(i: number): Record<string, boolean> {
  return { 'diff-tag': true, [`diff-${i + 1}`]: true }
}
</script>

<template>
  <el-tabs v-model="lvTab" class="admin-tabs">
    <el-tab-pane name="user" label="用户等级" />
    <el-tab-pane name="difficulty" label="难度等级" />
  </el-tabs>

  <AdminCard v-if="lvTab === 'user'" class="settings-card" title="用户等级">
    <template #actions>
      <el-button type="primary" :loading="saving" @click="save">保存设置</el-button>
    </template>

    <h3 class="section-title"><TipLabel label="等级名称" tip="可自定义 1 到 10 级的名称，左侧徽章显示对应的等级颜色。" /></h3>
    <div class="names-grid">
      <div v-for="(label, i) in form.names" :key="i" class="name-cell">
        <span class="tier-chip" :class="chipClass(i)">Lv.{{ i + 1 }}</span>
        <el-input v-model="form.names[i]" maxlength="12" :placeholder="DEFAULT_LEVEL_NAMES[i]" />
      </div>
    </div>

    <h3 class="section-title"><TipLabel label="升级阈值" tip="升级所需的累计经验。1 级固定为 0，后续各级必须逐级提高。题目每提高一个难度等级，经验翻倍。" /></h3>
    <div class="thresholds-grid">
      <div class="threshold-cell">
        <span class="tier-chip" :class="chipClass(0)">Lv.1</span>
        <el-input-number :model-value="0" disabled :controls="false" class="threshold-value" />
      </div>
      <div v-for="(t, i) in form.thresholds" :key="i" class="threshold-cell">
        <span class="tier-chip" :class="chipClass(i + 1)">Lv.{{ i + 2 }}</span>
        <el-input-number v-model="form.thresholds[i]" :min="1" :step="50" :controls="false" class="threshold-value" />
      </div>
    </div>
  </AdminCard>

  <AdminCard v-else class="settings-card" title="难度等级">
    <template #actions>
      <el-button type="primary" :loading="saving" @click="save">保存设置</el-button>
    </template>

    <h3 class="section-title"><TipLabel label="难度名称" tip="这些名称会显示在题库徽章、筛选器和建题表单中，可独立于用户等级修改。" /></h3>
    <div class="names-grid">
      <div v-for="(label, i) in form.difficulty_names" :key="i" class="name-cell">
        <span class="tier-chip" :class="diffChipClass(i)">{{ form.difficulty_names[i] }}</span>
        <el-input v-model="form.difficulty_names[i]" maxlength="12" :placeholder="DEFAULT_LEVEL_NAMES[i]" />
      </div>
    </div>

    <h3 class="section-title"><TipLabel label="学生可见的难度说明" tip="显示在题库和建题页面。每档最多 100 字，留空则隐藏。" /></h3>
    <div class="notes-list">
      <div v-for="i in 10" :key="i" class="note-cell">
        <span class="tier-chip" :class="diffChipClass(i - 1)">{{ form.difficulty_names[i - 1] }}</span>
        <el-input
          v-model="form.difficulty_notes[i - 1]"
          maxlength="100"
          :placeholder="`第 ${i} 档说明（留空不显示）`"
        />
      </div>
    </div>

    <!-- AI 整理说明（v0.95 双轨拆分）：详细知识点与难度锚点，仅作 AI 整理判读素材，学生端不可见 -->
    <h3 class="section-title"><TipLabel label="AI 难度判断参考" tip="仅用于 AI 整理题库，学生不可见。每档最多 2000 字，留空时使用学生可见的说明。" /></h3>
    <div class="notes-list">
      <div v-for="i in 10" :key="i" class="note-cell note-cell--top">
        <span class="tier-chip" :class="diffChipClass(i - 1)">{{ form.difficulty_names[i - 1] }}</span>
        <el-input
          v-model="form.difficulty_ai_notes[i - 1]"
          type="textarea"
          :rows="2"
          :autosize="{ minRows: 2, maxRows: 8 }"
          maxlength="2000"
          :placeholder="`第 ${i} 档 AI 说明（留空使用学生可见的说明）`"
        />
      </div>
    </div>
  </AdminCard>
</template>

<style scoped>
.names-grid,
.thresholds-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 174px), 1fr));
  gap: var(--soj-sp-10) var(--soj-sp-14);
}

.name-cell {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
}

/* 预览 chip：v3-full 静态浅色胶囊（底/边/字由全局 ulv、diff 两族注入），仅定形制 */
.tier-chip {
  box-sizing: border-box;
  max-width: 50%;
  overflow-wrap: anywhere;
  position: relative;
  overflow: hidden;
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: var(--soj-sp-2) var(--soj-sp-10);
  border-radius: 999px;
  font-size: var(--soj-fs-12);
  font-weight: var(--soj-fw-bold);
}

.threshold-value {
  width: auto;
  min-width: 0;
  flex: 1;
}

.threshold-cell {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
}

/* 逐档难度说明：色块 chip + 单行输入，一行一档；AI 说明段 textarea 行 chip 贴首行 */
.notes-list {
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-8);
}

.note-cell {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-8);
}

.note-cell--top {
  align-items: flex-start;
}
</style>
