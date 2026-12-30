<script setup lang="ts">
// 系统设置 · 账号与通知页（2026-10-28 拆分）：注册取号起点 / 通知保留 / 全站广播频次。
// v0.34 增：资料自改五开关（昵称/性别/年级/学校/地区）+ 年级自动晋级状态（全自动，无手动触发）。
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { adminApi } from '@/api'
import type { GradePromotionInfo } from '@/types'

const userSeqStart = ref(100)
const notifyRetentionDays = ref(90)
const notifyBroadcastPerDay = ref(1)

// 资料自改开关（v0.34）：false = 学生端锁定该字段（root 用户管理仍可改）
const profileEdit = ref({ nickname: true, gender: true, grade: true, school: true, region: true })
const profileFields = [
  { k: 'nickname' as const, label: '昵称' },
  { k: 'gender' as const, label: '性别' },
  { k: 'grade' as const, label: '年级' },
  { k: 'school' as const, label: '学校' },
  { k: 'region' as const, label: '地区' },
]

// 年级自动晋级状态只读。
const promo = ref<GradePromotionInfo | null>(null)
const promoLoading = ref(false)

const saving = ref(false)

const promoTotal = computed(() =>
  promo.value ? promo.value.grades.reduce((s, g) => s + g.count, 0) : 0,
)

onMounted(async () => {
  try {
    const s = await adminApi.getSettings()
    userSeqStart.value = s.user_seq_start ?? 100
    notifyRetentionDays.value = s.notify_retention_days ?? 90
    notifyBroadcastPerDay.value = s.notify_broadcast_per_day ?? 1
    profileEdit.value.nickname = s.profile_edit_nickname ?? true
    profileEdit.value.gender = s.profile_edit_gender ?? true
    profileEdit.value.grade = s.profile_edit_grade ?? true
    profileEdit.value.school = s.profile_edit_school ?? true
    profileEdit.value.region = s.profile_edit_region ?? true
  } catch {
    // 加载失败保留默认值展示
  }
  loadPromo()
})

async function loadPromo() {
  promoLoading.value = true
  try {
    promo.value = await adminApi.gradePromotionInfo()
  } catch {
    promo.value = null
  } finally {
    promoLoading.value = false
  }
}

async function save() {
  saving.value = true
  try {
    await adminApi.updateSettings({
      user_seq_start: userSeqStart.value,
      notify_retention_days: notifyRetentionDays.value,
      notify_broadcast_per_day: notifyBroadcastPerDay.value,
      profile_edit_nickname: profileEdit.value.nickname,
      profile_edit_gender: profileEdit.value.gender,
      profile_edit_grade: profileEdit.value.grade,
      profile_edit_school: profileEdit.value.school,
      profile_edit_region: profileEdit.value.region,
    })
    ElMessage.success('账号与通知设置已保存')
  } finally {
    saving.value = false
  }
}

function fmtNext(at: string | undefined) {
  if (!at) return '—'
  const d = new Date(at)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
</script>

<template>
  <SettingsCard title="账号与通知" :saving="saving" @save="save">
    <h3 class="section-title">账号与资料</h3>
    <SettingRow
      label="用户编号起点"
      hint="新账号从此编号开始，依次使用空闲的用户 ID。"
      tip="调低起点后会重新查找空闲编号。手动指定的用户 ID 不受此限制。"
    >
      <el-input-number v-model="userSeqStart" :min="1" :max="1000000000" :controls="false" />
    </SettingRow>
    <SettingRow
      label="允许用户自行修改"
      hint="关闭对应开关后，该项资料在个人设置中只读。更改昵称还需要角色权限。"
      tip="这些开关不限制管理员编辑资料。关闭年级修改后，系统仍会自动升年级。"
      wide
    >
      <div class="profile-fields">
        <label v-for="field in profileFields" :key="field.k" class="profile-switch">
          <SettingSwitch v-model="profileEdit[field.k]" :aria-label="`允许用户修改${field.label}`" />
          {{ field.label }}
        </label>
      </div>
    </SettingRow>

    <h3 class="section-title">年级自动晋级</h3>
    <SettingRow label="当前学年" hint="每年 9 月 1 日自动升一级，高三升为已毕业。">
      <span v-if="promo">{{ promo.current_year }}–{{ promo.current_year + 1 }} 学年</span>
      <span v-else class="dim">{{ promoLoading ? '正在读取…' : '暂时无法读取' }}</span>
    </SettingRow>
    <SettingRow v-if="promo" label="下次晋级日期">
      {{ fmtNext(promo.next_at) }}
    </SettingRow>
    <SettingRow label="各年级人数" wide>
      <div v-if="promo && promoTotal" class="grade-counts">
        <span v-for="g in promo.grades.filter(x => x.count > 0)" :key="g.no">
          {{ g.name || '未设置' }} <b>{{ g.count }}</b> 人
        </span>
      </div>
      <span v-else class="dim">{{ promoLoading ? '正在读取…' : promo ? '暂无年级数据' : '暂时无法读取' }}</span>
    </SettingRow>

    <h3 class="section-title">站内通知</h3>
    <SettingRow label="通知保留时间" unit="天" hint="过期通知会自动清理，修改只对新通知生效。">
      <el-input-number v-model="notifyRetentionDays" :min="7" :max="365" />
    </SettingRow>
    <SettingRow label="每日广播上限" unit="次" hint="限制超级管理员每天向全站发送通知的次数。填 0 不限。">
      <el-input-number v-model="notifyBroadcastPerDay" :min="0" :max="100" />
    </SettingRow>
  </SettingsCard>
</template>

<style scoped>
.profile-fields,
.grade-counts {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--soj-sp-8) var(--soj-sp-24);
}

.profile-switch {
  display: inline-flex;
  min-height: var(--el-component-size);
  align-items: center;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-14);
  cursor: pointer;
}

@container setting-values (width < 476px) {
  .profile-fields {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
  }
}

@container setting-values (width < 276px) {
  .profile-fields {
    grid-template-columns: repeat(2, 1fr);
  }
}

.grade-counts {
  font-size: var(--soj-fs-14);
  color: var(--soj-ink-2);
}
</style>
