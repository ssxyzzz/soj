import { ref } from 'vue'
import { defineStore } from 'pinia'

import { siteApi } from '@/api'

// 站点公开状态（/api/site）：主导航、登录页和页脚共用。
// 注册开关由后台「系统设置」控制，关闭后登录页隐藏「注册」页签；ICP/公安网备号空 = 页脚不展示。
// 拉取失败静默降级（注册开关回开放、备案号回空、验证方式回 none，与后端缺省一致），不阻塞页面。
export const useSiteStore = defineStore('site', () => {
  const registerOpen = ref(true)
  // 首次请求完成前不渲染入口，避免已关闭的导航在刷新时闪现。
  const courseNavEnabled = ref<boolean>()
  const icpNumber = ref('')
  const mpsNumber = ref('')
  // 注册验证方式与找回开关（v0.16）：登录页注册表单出邮箱+验证码、忘记密码入口显隐
  const registerVerifyMode = ref<'none' | 'email'>('none')
  const passwordResetEnabled = ref(false)
  // 讨论区三区总开关（后台「讨论区」设置）：关掉的区，导航项/入口卡片直接隐藏（默认开）
  const discussGlobalEnabled = ref(true)
  const discussProblemEnabled = ref(true)
  const discussContestEnabled = ref(true)
  // 实物兑换开关（v0.33-②，默认关）：「我的玉」页右列兑换卡显隐 + 取目录的前置闸（v0.104.9）
  // （v0.41 起入口在页内，不占导航栏）
  const jadeShopEnabled = ref(false)
  let fetched = false
  let fetching: Promise<void> | null = null

  async function ensure() {
    if (fetched) return
    if (!fetching) {
      fetching = siteApi
        .info()
        .then((r) => {
          registerOpen.value = r.register_open
          courseNavEnabled.value = r.course_nav_enabled ?? true
          icpNumber.value = r.icp_number || ''
          mpsNumber.value = r.mps_number || ''
          registerVerifyMode.value = r.register_verify_mode ?? 'none'
          passwordResetEnabled.value = !!r.password_reset_enabled
          discussGlobalEnabled.value = r.discuss_global_enabled ?? true
          discussProblemEnabled.value = r.discuss_problem_enabled ?? true
          discussContestEnabled.value = r.discuss_contest_enabled ?? true
          jadeShopEnabled.value = !!r.jade_shop_enabled
          fetched = true
        })
        .catch(() => {})
        .finally(() => {
          fetching = null
        })
    }
    await fetching
  }

  // 变更通知可能赶上旧请求，等它完成再取最新设置。
  async function refresh() {
    if (fetching) await fetching
    fetched = false
    return ensure()
  }

  return {
    registerOpen, courseNavEnabled, icpNumber, mpsNumber, registerVerifyMode, passwordResetEnabled,
    discussGlobalEnabled, discussProblemEnabled, discussContestEnabled, jadeShopEnabled,
    ensure, refresh,
  }
})
