<script setup lang="ts">
// 系统设置 · 讨论区页（2026-10-28 拆分）：三区开关 / 锁区 / 代码门槛 / 限速 / 冷静期 / 折叠 / 激励。
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { adminApi } from '@/api'
import { useSiteStore } from '@/stores/site'

const discussGlobalEnabled = ref(true)
const discussProblemEnabled = ref(true)
const discussContestEnabled = ref(true)
const discussGlobalLocked = ref(false)
const discussTopicDailyLimit = ref(5)
const discussReplyIntervalSec = ref(30)
const discussNewbieDays = ref(7)
const discussReportFold = ref(3)

const saving = ref(false)

onMounted(async () => {
  try {
    const s = await adminApi.getSettings()
    discussGlobalEnabled.value = s.discuss_global_enabled ?? true
    discussProblemEnabled.value = s.discuss_problem_enabled ?? true
    discussContestEnabled.value = s.discuss_contest_enabled ?? true
    discussGlobalLocked.value = !!s.discuss_global_locked
    discussTopicDailyLimit.value = s.discuss_topic_daily_limit ?? 5
    discussReplyIntervalSec.value = s.discuss_reply_interval_sec ?? 30
    discussNewbieDays.value = s.discuss_newbie_days ?? 7
    discussReportFold.value = s.discuss_report_fold ?? 3
  } catch {
    // 加载失败保留默认值展示
  }
})

async function save() {
  saving.value = true
  try {
    await adminApi.updateSettings({
      discuss_global_enabled: discussGlobalEnabled.value,
      discuss_problem_enabled: discussProblemEnabled.value,
      discuss_contest_enabled: discussContestEnabled.value,
      discuss_global_locked: discussGlobalLocked.value,
      discuss_topic_daily_limit: discussTopicDailyLimit.value,
      discuss_reply_interval_sec: discussReplyIntervalSec.value,
      discuss_newbie_days: discussNewbieDays.value,
      discuss_report_fold: discussReportFold.value,
    })
    ElMessage.success('讨论区设置已保存')
    // 导航项/入口卡片显隐走公开站点缓存，改完即时生效
    useSiteStore().refresh()
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsCard title="讨论区设置" :saving="saving" @save="save">
    <h3 class="section-title">开放范围</h3>
    <SettingRow label="全站讨论区" hint="控制导航栏中的学习分享区。">
      <SettingSwitch v-model="discussGlobalEnabled" aria-label="全站讨论区" />
    </SettingRow>
    <SettingRow label="临时锁定全站讨论区" hint="暂停发帖和回复，历史内容仍可阅读。题目和比赛讨论不受影响。">
      <SettingSwitch v-model="discussGlobalLocked" aria-label="临时锁定全站讨论区" />
    </SettingRow>
    <SettingRow label="题目讨论" hint="允许用户在题目页面参与讨论。">
      <SettingSwitch v-model="discussProblemEnabled" aria-label="题目讨论" />
    </SettingRow>
    <SettingRow label="比赛讨论" hint="仅适用于题库比赛，班级考试没有讨论区。">
      <SettingSwitch v-model="discussContestEnabled" aria-label="比赛讨论" />
    </SettingRow>

    <h3 class="section-title">发帖与举报</h3>
    <SettingRow label="每日发帖上限" unit="篇" hint="三个讨论区按人合计，填 0 不限。">
      <el-input-number v-model="discussTopicDailyLimit" :min="0" :max="100" />
    </SettingRow>
    <SettingRow label="最短回复间隔" unit="秒" hint="同一用户连续回复时生效，填 0 不限。">
      <el-input-number v-model="discussReplyIntervalSec" :min="0" :max="3600" />
    </SettingRow>
    <SettingRow label="新用户发帖等待时间" unit="天" hint="注册满指定天数后才能在全站讨论区发帖。填 0 不限。">
      <el-input-number v-model="discussNewbieDays" :min="0" :max="30" />
    </SettingRow>
    <SettingRow label="举报折叠阈值" unit="人" hint="同一内容的待处理举报达到该人数后自动折叠。填 0 关闭。">
      <el-input-number v-model="discussReportFold" :min="0" :max="100" />
    </SettingRow>
  </SettingsCard>
</template>
