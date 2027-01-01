<script setup lang="ts">
// 系统设置 · 基础页
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

import { adminApi } from '@/api'
import { useSiteStore } from '@/stores/site'

const site = useSiteStore()
// 未操作开关时跟随站点最新值，保存其他字段不会覆盖另一位管理员的修改。
const courseNavDraft = ref<boolean>()
const courseNavEnabled = computed({
  get: () => courseNavDraft.value ?? site.courseNavEnabled ?? true,
  set: (value: boolean) => { courseNavDraft.value = value === site.courseNavEnabled ? undefined : value },
})
const rateLimit = ref(3)
// 每周可下载数据的题目数（v0.72.1 每日改每周，0 = 不限制）；作用于拥有「下载数据」权限位的用户
const dataDownloadLimit = ref(5)
// 代码自动补全解锁等级（v0.11）：等级 ≥ 该值才能开启自动补全（缺省 4）
const autocompleteMinLevel = ref(4)
// ICP 备案号（v0.13）：备案下来后填入，页脚悬挂并链接工信部备案系统；空 = 不展示
const icpNumber = ref('')
// 公安网备号（2026-11-02）：同页脚悬挂，备案号中数字即公安部备案查询 code；空 = 不展示
const mpsNumber = ref('')
// 批量导入限额（v0.15）：整包 zip（MB；v0.97.17 单题数据上限退役）
const batchZipMB = ref(10240)
// 自动题号起点：无前缀自动取号的最小题号（默认 1001，1~起点-1 留给带题号的导入题包）
const problemSeqStart = ref(1001)
// 玉经济体（v0.33-①）：货币名（1–6 字，全站文案统一读此值）+ 比赛奖池获奖比例
const currencyName = ref('玉')
const jadeAwardRatePct = ref(50)
// 玉折扣阶梯（v0.40）：Lv5–10 六档百分比（95 = 九五折…70 = 七折）；仅作用于题解解锁与 AI
const jadeDiscount = ref<number[]>([95, 90, 85, 80, 75, 70])
// 玉经济体（v0.33-②）：题解解锁系数 + 悬赏上下限 + 实物兑换开关
const unlockMult = ref(5)
const bountyMin = ref(5)
const bountyMax = ref(500)
const shopEnabled = ref(false)
// 倍率总则批（v0.45）：连击加成三参（每满 step 连击 +pct%、封顶 capPct%）+ 复仇窗口
const jadeComboStep = ref(10)
const jadeComboPct = ref(10)
const jadeComboCapPct = ref(100)
const jadeRevengeHours = ref(24)

const saving = ref(false)

onMounted(async () => {
  try {
    const s = await adminApi.getSettings()
    site.courseNavEnabled ??= s.course_nav_enabled
    rateLimit.value = s.rate_limit_per_minute
    dataDownloadLimit.value = s.data_download_weekly_limit
    autocompleteMinLevel.value = s.autocomplete_min_level
    icpNumber.value = s.icp_number || ''
    mpsNumber.value = s.mps_number || ''
    batchZipMB.value = s.batch_import_zip_mb
    problemSeqStart.value = s.problem_seq_start ?? 1001
    currencyName.value = s.currency_name || '玉'
    jadeAwardRatePct.value = s.jade_award_rate_pct ?? 50
    jadeDiscount.value = s.jade_discount?.length === 6 ? [...s.jade_discount] : [95, 90, 85, 80, 75, 70]
    unlockMult.value = s.jade_solution_unlock_mult ?? 5
    bountyMin.value = s.jade_bounty_min ?? 5
    bountyMax.value = s.jade_bounty_max ?? 500
    shopEnabled.value = !!s.jade_shop_enabled
    jadeComboStep.value = s.jade_combo_step ?? 10
    jadeComboPct.value = s.jade_combo_pct ?? 10
    jadeComboCapPct.value = s.jade_combo_cap_pct ?? 100
    jadeRevengeHours.value = s.jade_revenge_hours ?? 24
  } catch {
    // 加载失败保留默认值展示
  }
})

async function save() {
  saving.value = true
  try {
    const saved = await adminApi.updateSettings({
      course_nav_enabled: courseNavDraft.value,
      rate_limit_per_minute: rateLimit.value,
      data_download_weekly_limit: dataDownloadLimit.value,
      autocomplete_min_level: autocompleteMinLevel.value,
      icp_number: icpNumber.value.trim(),
      mps_number: mpsNumber.value.trim(),
      batch_import_zip_mb: batchZipMB.value,
      problem_seq_start: problemSeqStart.value,
      currency_name: currencyName.value.trim(),
      jade_award_rate_pct: jadeAwardRatePct.value,
      jade_discount: [...jadeDiscount.value],
      jade_solution_unlock_mult: unlockMult.value,
      jade_bounty_min: bountyMin.value,
      jade_bounty_max: bountyMax.value,
      jade_shop_enabled: shopEnabled.value,
      jade_combo_step: jadeComboStep.value,
      jade_combo_pct: jadeComboPct.value,
      jade_combo_cap_pct: jadeComboCapPct.value,
      jade_revenge_hours: jadeRevengeHours.value,
    })
    site.courseNavEnabled = saved.course_nav_enabled
    courseNavDraft.value = undefined
    void site.refresh()
    ElMessage.success('基础设置已保存')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsCard title="基础设置" :saving="saving" @save="save">
    <h3 class="section-title">站点导航</h3>
    <SettingRow label="显示课程导航" hint="关闭后，所有人的主导航都将隐藏「课程」，课程链接和访问权限不变。">
      <SettingSwitch v-model="courseNavEnabled" :disabled="saving" aria-label="显示课程导航" />
    </SettingRow>

    <h3 class="section-title">提交与下载</h3>
    <SettingRow label="每分钟提交上限" unit="次" hint="按每名普通用户的提交次数计算。">
      <el-input-number v-model="rateLimit" :min="1" :max="60" />
    </SettingRow>
    <SettingRow
      label="每周数据下载上限"
      unit="题"
      hint="同一道题只计一次，每周一重置。填 0 不限。"
      tip="仅适用于有测试数据下载权限的用户。"
    >
      <el-input-number v-model="dataDownloadLimit" :min="0" :max="1000" />
    </SettingRow>
    <SettingRow label="代码补全解锁等级" unit="级" hint="学生达到该等级后，可在个人设置中开启代码补全。">
      <el-input-number v-model="autocompleteMinLevel" :min="1" :max="10" />
    </SettingRow>

    <h3 class="section-title">题目导入</h3>
    <SettingRow label="题包大小上限" unit="MB" hint="按单次上传的 ZIP 文件大小计算，超出时请分批导入。">
      <el-input-number v-model="batchZipMB" :min="1" :max="20480" />
    </SettingRow>
    <SettingRow
      label="自动题号起点"
      hint="未指定题号时，从此编号起分配。"
      tip="调高起点后立即生效，调低不会让已分配的题号回退。手动指定题号不受限制。"
    >
      <el-input-number v-model="problemSeqStart" :min="1" :max="1000000000" :controls="false" />
    </SettingRow>

    <h3 class="section-title">奖励与兑换</h3>
    <SettingRow label="奖励货币名称" hint="全站统一显示，最多 6 个字。">
      <el-input v-model="currencyName" placeholder="玉" maxlength="6" />
    </SettingRow>
    <SettingRow
      label="比赛获奖比例"
      unit="%"
      hint="按得分大于 0 的参赛人数计算获奖名额。"
      tip="名额向上取整，至少 1 人。排名越靠前，分得的名次奖越多。"
    >
      <el-input-number v-model="jadeAwardRatePct" :min="1" :max="100" />
    </SettingRow>
    <SettingRow label="题解解锁系数" hint="解锁价格为题目难度乘以系数，通过后免费。">
      <el-input-number v-model="unlockMult" :min="1" :max="100" />
    </SettingRow>
    <SettingRow
      label="等级折扣"
      hint="只影响题解解锁和 AI 助教。填 95 表示按原价的 95% 收费。"
      tip="从 5 级开始，高一级的付费比例不能高于前一级。保存时自动校正。"
      wide
    >
      <div class="number-fields">
        <div v-for="i in 6" :key="i">
          <span>Lv.{{ i + 4 }}</span>
          <el-input-number v-model="jadeDiscount[i - 1]" :aria-label="`Lv.${i + 4} 折扣百分比`" :min="10" :max="100" />
          <span>%</span>
        </div>
      </div>
    </SettingRow>
    <SettingRow label="悬赏金额" hint="悬赏金额不能超过账户余额。" wide>
      <div class="number-fields">
        <div>
          <span>最低金额</span>
          <el-input-number v-model="bountyMin" aria-label="悬赏最低金额" :min="1" :max="100000" />
        </div>
        <div>
          <span>最高金额</span>
          <el-input-number v-model="bountyMax" aria-label="悬赏最高金额" :min="1" :max="1000000" />
        </div>
      </div>
    </SettingRow>
    <SettingRow label="实物兑换" hint="开启后，用户可以在奖励页面查看商品和兑换订单。">
      <SettingSwitch v-model="shopEnabled" aria-label="实物兑换" />
    </SettingRow>
    <SettingRow
      label="连击奖励"
      hint="每累计指定次数的连击，奖励增加一档，最高不超过加成上限。"
      tip="连续通过不同题目可累计连击，同题重交不增加。提交未通过时清零，取消提交不影响连击。多种加成只取最高值。"
      wide
    >
      <div class="number-fields">
        <div>
          <span>每档连击数</span>
          <el-input-number v-model="jadeComboStep" aria-label="每档连击数" :min="1" :max="1000" />
          <span>次</span>
        </div>
        <div>
          <span>每档加成</span>
          <el-input-number v-model="jadeComboPct" aria-label="每档加成百分比" :min="1" :max="100" />
          <span>%</span>
        </div>
        <div>
          <span>加成上限</span>
          <el-input-number v-model="jadeComboCapPct" aria-label="加成上限百分比" :min="0" :max="900" />
          <span>%</span>
        </div>
      </div>
    </SettingRow>
    <SettingRow label="每日复仇等待时间" unit="小时" hint="从首次错误提交开始计算，每天最多获得一次复仇奖励。">
      <el-input-number v-model="jadeRevengeHours" :min="1" :max="720" />
    </SettingRow>

    <h3 class="section-title">备案信息</h3>
    <SettingRow label="ICP 备案号" hint="显示在页脚。留空则隐藏。" wide>
      <el-input v-model="icpNumber" placeholder="填写完整的 ICP 备案号" maxlength="64" />
    </SettingRow>
    <SettingRow label="公安联网备案号" hint="系统会根据备案号生成页脚链接。留空则隐藏。" wide>
      <el-input v-model="mpsNumber" placeholder="填写完整的公安联网备案号" maxlength="64" />
    </SettingRow>
  </SettingsCard>
</template>

<style scoped>
/* 同一组的数字框与单值字段共用高度和宽度。窄列按完整字段换行。 */
.number-fields {
  width: 100%;
  max-width: 692px;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 190px), 1fr));
  gap: var(--soj-sp-12) var(--soj-sp-16);
}

.number-fields > div {
  display: grid;
  grid-template-columns: minmax(0, 160px) auto;
  gap: var(--soj-sp-6) var(--soj-sp-10);
  align-items: center;
  font-size: var(--soj-fs-14);
  color: var(--soj-ink-2);
}

.number-fields > div > span:first-child {
  grid-column: 1 / -1;
  font-size: var(--soj-fs-13);
  font-weight: var(--soj-fw-emphasis);
}

/* 一列时把分项名放在数值左侧，六档折扣不用再占十二行。 */
@container setting-values (width < 396px) {
  .number-fields > div {
    display: flex;
    gap: var(--soj-sp-8);
  }

  .number-fields > div > span:first-child {
    flex: 0 0 68px;
  }

  .number-fields > div > span:last-child {
    flex: none;
  }
}
</style>
