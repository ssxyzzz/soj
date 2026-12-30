<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useRouter } from 'vue-router'

import { authApi, notifyApi } from '@/api'
import { verifyApi } from '@/api/verify'
import StudyToolbar from '@/components/study/StudyToolbar.vue'
import { useListQuery } from '@/composables/useListQuery'
import { useLevelsStore } from '@/stores/levels'
import { useUserStore } from '@/stores/user'
import { autocompleteAvailable, languageOptions, mergedPrefs } from '@/utils/code'
import { GRADE_OPTIONS } from '@/utils/grades'

const router = useRouter()
const lq = useListQuery()
const tabs = [
  { value: 'personal', label: '个人设置' },
  { value: 'security', label: '安全设置' },
]
const tab = computed<string>({
  get: () => lq.str('tab') === 'security' ? 'security' : 'personal',
  set: value => lq.sync({ tab: value === 'security' ? value : undefined }),
})

const userStore = useUserStore()
const levels = useLevelsStore()
levels.ensure() // 补全解锁等级提示（/api/levels 公开配置）
const loading = ref(false)
const savingProfile = ref(false)
const savingPrefs = ref(false)

const username = ref('') // 登录用户名（v0.97.24 只读展示；修改入口在用户管理）
const nickname = ref('')
const editable = reactive({ nickname: false, gender: false, grade: false, school: false, region: false })

// '' 表示未填写（后端显式空串=清空）
const profileForm = reactive({ gender: '', school: '', grade: '', region: '', qq: '' })
// 资料公开开关（v0.23）：true=对外公开，false=仅自己可见；缺省沿用历史口径（性别/学校/年级/地区公开、QQ 私密）
const profileVis = reactive({ gender: true, school: true, grade: true, region: true, qq: false })
const qqAvatar = ref(false) // QQ 头像绑定：公开主页头像用 QQ 头像（独立于 QQ 号可见性）

const prefsForm = reactive<{
  defaultLang: string
  codeTemplates: Record<string, string>
  autocomplete: boolean
}>({ defaultLang: '', codeTemplates: {}, autocomplete: false })

// 模板编辑器当前编辑的语言（按语言各存一套，切换带出对应模板）
const tplLang = ref('cpp')

// 通知邮件转发偏好（v0.24）：仅 1:1 互动类支持邮件；默认全关
const notifyCats = reactive<{ type: string; label: string; enabled: boolean }[]>([
  { type: 'reply', label: '讨论被回复', enabled: false },
  { type: 'mention', label: '讨论中被 @', enabled: false },
  { type: 'like', label: '收到点赞', enabled: false },
  { type: 'accept', label: '回答被采纳', enabled: false },
])
const notifyReady = ref(false)
const savingNotify = ref(false)

async function load() {
  loading.value = true
  try {
    const p = await authApi.getProfile()
    username.value = p.username ?? ''
    nickname.value = p.nickname ?? ''
    if (p.editable) Object.assign(editable, p.editable)
    profileForm.gender = p.gender ?? ''
    profileForm.school = p.school ?? ''
    profileForm.grade = p.grade ?? ''
    profileForm.region = p.region ?? ''
    profileForm.qq = p.qq ?? ''
    const vis = p.profile_vis
    if (vis) {
      profileVis.gender = !!vis.gender
      profileVis.school = !!vis.school
      profileVis.grade = !!vis.grade
      // 地区开关晚于本卡上线：存量已存开关文档缺该键（undefined），按公开兜底（与默认口径一致）
      profileVis.region = vis.region !== false
      profileVis.qq = !!vis.qq
    }
    qqAvatar.value = !!p.qq_avatar
    prefsForm.defaultLang = p.prefs?.defaultLang ?? ''
    prefsForm.codeTemplates = { ...(p.prefs?.codeTemplates ?? {}) }
    userStore.setLevel(p.level ?? null) // 顶栏徽章与补全门槛同步（AC 后进设置页即刷新）
    // 开关对未达标用户是禁用的：显示有效值（关），而不是库里可能残留的 true；
    // 未存过该偏好按默认关（v0.57 起默认关闭口径）
    prefsForm.autocomplete = autocompleteAvailable() ? (p.prefs?.autocomplete ?? false) : false
  } finally {
    loading.value = false
  }
}

async function saveProfile() {
  if (editable.nickname && !nickname.value.trim()) {
    ElMessage.warning('昵称不能为空')
    return
  }
  savingProfile.value = true
  try {
    const p = await authApi.updateProfile({
      ...(editable.nickname ? { nickname: nickname.value.trim() } : {}),
      // 锁定字段不提交（后端也会拒收，双保险）
      ...(editable.gender ? { gender: profileForm.gender } : {}),
      ...(editable.school ? { school: profileForm.school } : {}),
      ...(editable.grade ? { grade: profileForm.grade } : {}),
      ...(editable.region ? { region: profileForm.region } : {}),
      qq: profileForm.qq,
      profileVis: { ...profileVis },
      qqAvatar: qqAvatar.value,
    })
    nickname.value = p.nickname ?? nickname.value
    if (p.nickname) userStore.setNickname(p.nickname) // 顶栏即时更新
    userStore.setAvatarUrl(p.avatar_url ?? '') // 顶栏头像即时换/退（QQ 头像开关联动）
    ElMessage.success('个人信息已保存')
  } finally {
    savingProfile.value = false
  }
}

async function savePrefs() {
  savingPrefs.value = true
  try {
    // 表单只提交本页维护的字段，不回写其他设备刚调整的工作台设置。
    const patch = {
      defaultLang: prefsForm.defaultLang,
      codeTemplates: prefsForm.codeTemplates,
      autocomplete: autocompleteAvailable() && prefsForm.autocomplete,
    }
    const merged = mergedPrefs(patch)
    const p = await authApi.updateProfile({ prefs: patch })
    ElMessage.success('偏好已保存，提交弹窗 / 在线编程 / 编辑器即刻生效')
    userStore.setPrefs(p.prefs ?? merged) // 本次会话立即生效（布局层只在挂载时拉取）
  } finally {
    savingPrefs.value = false
  }
}

onMounted(load)

async function saveNotifyPrefs() {
  savingNotify.value = true
  try {
    await notifyApi.savePrefs(notifyCats.filter((c) => c.enabled).map((c) => c.type))
    ElMessage.success('通知偏好已保存')
  } finally {
    savingNotify.value = false
  }
}

// ---- 修改密码（v0.14）：旧密码 + 新密码两次确认；成功后全部登录态失效，强制重新登录 ----
const savingPwd = ref(false)
const pwdForm = reactive({ old: '', new: '', confirm: '' })

async function changePassword() {
  if (!pwdForm.old || !pwdForm.new || !pwdForm.confirm) {
    ElMessage.warning('请完整填写原密码与新密码')
    return
  }
  if (pwdForm.new.length < 8) {
    ElMessage.warning('新密码至少 8 位')
    return
  }
  if (pwdForm.new !== pwdForm.confirm) {
    ElMessage.warning('两次输入的新密码不一致')
    return
  }
  if (pwdForm.new === pwdForm.old) {
    ElMessage.warning('新密码不能与原密码相同')
    return
  }
  savingPwd.value = true
  try {
    await authApi.changePassword(pwdForm.old, pwdForm.new)
    ElMessage.success('密码已修改，全部登录态已失效，请重新登录')
    userStore.logout()
    router.push('/login')
    return // 已跳登录页，不再清表单
  } finally {
    savingPwd.value = false
    pwdForm.old = ''
    pwdForm.new = ''
    pwdForm.confirm = ''
  }
}

// ---- 绑定/换绑邮箱（v0.16）----
// 无绑定：邮箱 + 新邮箱验证码。换绑：先验证旧邮箱（密码或旧邮箱验证码二选一），
// 再向新邮箱发码——旧邮箱验证在发码请求里内联提交（后端发码前校验）。
// 未读到邮箱时不显示绑定入口。绑定成功后，邮件提醒直接跟随当前邮箱状态。
const email = ref<string>()
const loadingMail = ref(false)
const bindOpen = ref(false)
const bindCd = ref(0)
let bindTimer: ReturnType<typeof setInterval> | undefined
const bindSending = ref(false)
const bindLoading = ref(false)
const bindForm = reactive({
  email: '',
  code: '',
  oldMode: 'password' as 'password' | 'code',
  oldPassword: '',
  oldCode: '',
})

async function loadMailSettings() {
  if (loadingMail.value || (email.value !== undefined && notifyReady.value)) return
  loadingMail.value = true
  const [me, prefs] = await Promise.allSettled([authApi.me(), notifyApi.prefs()])
  if (me.status === 'fulfilled') email.value = me.value.email ?? ''
  if (prefs.status === 'fulfilled') {
    for (const c of notifyCats) {
      c.enabled = prefs.value.categories.some(x => x.type === c.type && x.enabled)
    }
    notifyReady.value = true
  }
  loadingMail.value = false
}

watch(tab, value => {
  if (value === 'security') void loadMailSettings()
}, { immediate: true })

function openBind() {
  // 换绑场景新邮箱留空：预填旧邮箱会让「获取验证码」把码发往旧邮箱，
  // 用户按提示输码提交后提示绑定成功但邮箱实际没换。旧邮箱取码走
  // 「发送至旧邮箱」按钮（sendBindCode(true) 显式指定目标）。
  Object.assign(bindForm, { email: '', code: '', oldMode: 'password', oldPassword: '', oldCode: '' })
  bindOpen.value = true
}

function startBindCd() {
  bindCd.value = 60
  bindTimer = setInterval(() => {
    if (--bindCd.value <= 0) {
      clearInterval(bindTimer)
      bindTimer = undefined
    }
  }, 1000)
}

// v0.27：发码后 60s 内离开设置页，倒计时 interval 不再钉住已卸载组件
onUnmounted(() => {
  if (bindTimer !== undefined) clearInterval(bindTimer)
})

async function sendBindCode(toOld = false) {
  // toOld：旧邮箱验证码模式的「发送至旧邮箱」按钮——目标固定为当前绑定邮箱
  //（后端视作旧邮箱验证码路径，不校验旧邮箱），不读「新邮箱」输入框。
  const target = toOld ? email.value : bindForm.email.trim().toLowerCase()
  if (!target) {
    ElMessage.warning('请输入邮箱')
    return
  }
  bindSending.value = true
  try {
    const payload: Parameters<typeof verifyApi.sendCode>[0] = { purpose: 'bind', email: target }
    if (email.value && target !== email.value) {
      // 换绑：内联带旧邮箱验证（密码或旧邮箱验证码二选一）
      payload.old_mode = bindForm.oldMode
      if (bindForm.oldMode === 'password') payload.old_password = bindForm.oldPassword
      else payload.old_code = bindForm.oldCode.trim()
    }
    const r = await verifyApi.sendCode(payload)
    ElMessage.success(r.message)
    startBindCd()
  } catch {
    // 拦截器统一提示
  } finally {
    bindSending.value = false
  }
}

async function submitBind() {
  if (!bindForm.email.trim() || !bindForm.code.trim()) {
    ElMessage.warning('请输入邮箱与验证码')
    return
  }
  bindLoading.value = true
  try {
    const r = await verifyApi.bindEmail(bindForm.email.trim(), bindForm.code.trim())
    email.value = r.email
    ElMessage.success('邮箱已绑定')
    bindOpen.value = false
  } catch {
    // 拦截器统一提示
  } finally {
    bindLoading.value = false
  }
}
</script>

<template>
  <div class="settings-wrap page" v-loading="loading">
    <div class="page-head">
      <div class="kicker">SETTINGS</div>
      <h1 class="page-title">
        个人设置<small>{{ userStore.nickname || userStore.uid }}<template v-if="userStore.level?.level"> · Lv.{{ userStore.level.level }} {{ levels.nameOf(userStore.level.level) }}</template></small>
      </h1>
    </div>

    <StudyToolbar v-model="tab" :filters="tabs" label="设置分类" />

    <template v-if="tab === 'personal'">
      <!-- 个人信息 -->
      <el-card shadow="never" class="fcard">
        <div class="panel-h"><span class="pt">个人信息</span></div>
        <div class="fbody">
          <div class="frow">
            <span class="fl">用户名<TipLabel tip="登录身份标识，不可自行修改；如需变更请联系管理员" /></span>
            <div class="fctrl">
              <el-input :model-value="username" disabled class="setting-field" autocomplete="username" />
            </div>
          </div>
          <div class="frow">
            <span class="fl">昵称<TipLabel tip="用于榜单、题解等公开页面" /></span>
            <div class="fctrl">
              <el-input
                v-model="nickname"
                :disabled="!editable.nickname"
                maxlength="6"
                class="setting-field"
                autocomplete="nickname"
              />
              <span v-if="!editable.nickname" class="fd-inline">当前账号不能修改昵称，请联系管理员。</span>
            </div>
          </div>
          <div class="frow">
            <span class="fl">性别</span>
            <div class="fctrl-line">
              <el-select v-model="profileForm.gender" clearable placeholder="未填写" :disabled="!editable.gender" style="width: 160px">
                <el-option value="男" label="男" />
                <el-option value="女" label="女" />
              </el-select>
              <label class="vis-sw">
                <SettingSwitch v-model="profileVis.gender" aria-label="公开性别" />
                <span>{{ profileVis.gender ? '对外公开' : '仅自己可见' }}</span>
              </label>
              <span v-if="!editable.gender" class="fd-inline">已由管理员锁定</span>
            </div>
          </div>
          <div class="frow">
            <span class="fl">学校</span>
            <div class="fctrl-line">
              <el-input v-model="profileForm.school" maxlength="64" placeholder="选填" :disabled="!editable.school" class="setting-field" name="school" autocomplete="off" />
              <label class="vis-sw">
                <SettingSwitch v-model="profileVis.school" aria-label="公开学校" />
                <span>{{ profileVis.school ? '对外公开' : '仅自己可见' }}</span>
              </label>
              <span v-if="!editable.school" class="fd-inline">已由管理员锁定</span>
            </div>
          </div>
          <div class="frow">
            <span class="fl">年级<TipLabel tip="每年 9 月 1 日自动晋级（高三 → 已毕业）" /></span>
            <div class="fctrl-line">
              <el-select v-model="profileForm.grade" clearable placeholder="未设置" :disabled="!editable.grade" class="setting-field">
                <el-option v-for="g in GRADE_OPTIONS" :key="g" :value="g" :label="g" />
              </el-select>
              <label class="vis-sw">
                <SettingSwitch v-model="profileVis.grade" aria-label="公开年级" />
                <span>{{ profileVis.grade ? '对外公开' : '仅自己可见' }}</span>
              </label>
              <span v-if="!editable.grade" class="fd-inline">已由管理员锁定</span>
            </div>
          </div>
          <div class="frow">
            <span class="fl">地区</span>
            <div class="fctrl-line">
              <el-input v-model="profileForm.region" maxlength="32" placeholder="选填，如：安徽合肥" :disabled="!editable.region" class="setting-field" name="region" autocomplete="off" />
              <label class="vis-sw">
                <SettingSwitch v-model="profileVis.region" aria-label="公开地区" />
                <span>{{ profileVis.region ? '对外公开' : '仅自己可见' }}</span>
              </label>
              <span v-if="!editable.region" class="fd-inline">已由管理员锁定</span>
            </div>
          </div>
          <div class="frow">
            <span class="fl">QQ</span>
            <div class="fctrl-line">
              <!-- name/autocomplete 语义标注：浏览器（Edge/Chrome）账号自动填充的启发式
                   会跳过 disabled 的昵称框、把记住的登录用户名误填进表单里下一个可编辑
                   文本框（QQ）——显式标注让浏览器认得出字段语义，不往这里塞用户名 -->
              <el-input v-model="profileForm.qq" maxlength="16" placeholder="选填" class="setting-field" name="qq" autocomplete="off" />
              <label class="vis-sw">
                <SettingSwitch v-model="profileVis.qq" aria-label="公开QQ" />
                <span>{{ profileVis.qq ? '对外公开' : '仅自己可见' }}</span>
              </label>
              <!-- QQ 头像绑定（v0.23）：开 = 公开主页头像用 QQ 头像，独立于 QQ 号是否公开 -->
              <label class="vis-sw">
                <SettingSwitch v-model="qqAvatar" aria-label="使用 QQ 头像" :disabled="!profileForm.qq" />
                <span>QQ 头像</span>
              </label>
            </div>
          </div>
          <div class="frow">
            <span class="fl"></span>
            <div><el-button type="primary" size="small" :loading="savingProfile" @click="saveProfile">保存个人信息</el-button></div>
          </div>
        </div>
      </el-card>

      <!-- 偏好 -->
      <el-card shadow="never" class="fcard">
        <div class="panel-h"><span class="pt">偏好</span></div>
        <div class="fbody">
          <div class="frow">
            <span class="fl">默认语言<TipLabel tip="提交弹窗与在线编程预填" /></span>
            <el-select v-model="prefsForm.defaultLang" clearable placeholder="跟随系统默认（C++ 14）" class="setting-field">
              <el-option v-for="o in languageOptions" :key="o.value" :value="o.value" :label="o.label" />
            </el-select>
          </div>
          <div class="frow frow-top">
            <span class="fl">代码模板<TipLabel tip="仅用于在线编程起始代码，留空则全空白" /></span>
            <div class="tpl">
              <el-select v-model="tplLang" style="width: 160px">
                <el-option v-for="o in languageOptions" :key="o.value" :value="o.value" :label="o.label" />
              </el-select>
              <el-input
                v-model="prefsForm.codeTemplates[tplLang]"
                type="textarea"
                :rows="8"
                class="mono"
                spellcheck="false"
              />
            </div>
          </div>
          <div class="frow">
            <span class="fl">
              代码自动补全
              <TipLabel :tip="`代码编辑器中的关键字 / 词法补全；Lv.${levels.autocompleteMinLevel()} 档解锁，老师角色不受限`" />
            </span>
            <div class="fctrl">
              <SettingSwitch
                v-model="prefsForm.autocomplete"
                aria-label="代码自动补全"
                :disabled="!autocompleteAvailable()"
                @change="savePrefs"
              />
              <span v-if="!autocompleteAvailable()" class="fd-inline">
                达到 Lv.{{ levels.autocompleteMinLevel() }} 后可开启自动补全（老师角色不受限）
              </span>
            </div>
          </div>
          <div class="frow">
            <span class="fl"></span>
            <div class="fctrl">
              <el-button type="primary" size="small" :loading="savingPrefs" @click="savePrefs">保存偏好</el-button>
            </div>
          </div>
        </div>
      </el-card>
    </template>
    <template v-else>
      <!-- 修改密码 -->
      <el-card shadow="never" class="fcard">
        <div class="panel-h">
          <TipLabel class="pt" label="修改密码" tip="修改成功后需要重新登录，其他设备上的登录也会失效。" />
        </div>
        <div class="fbody">
          <div class="frow">
            <span class="fl">原密码</span>
            <el-input v-model="pwdForm.old" type="password" show-password class="setting-field" />
          </div>
          <div class="frow">
            <span class="fl">新密码<TipLabel tip="8-64 位，不含弱口令" /></span>
            <el-input
              v-model="pwdForm.new"
              type="password"
              show-password
              maxlength="64"
              placeholder="至少 8 位"
              class="setting-field"
            />
          </div>
          <div class="frow">
            <span class="fl">确认新密码</span>
            <div class="fctrl">
              <el-input
                v-model="pwdForm.confirm"
                type="password"
                show-password
                maxlength="64"
                placeholder="再输入一次新密码"
                class="setting-field"
                @keyup.enter="changePassword"
              />
              <el-button type="primary" size="small" :loading="savingPwd" @click="changePassword">修改密码</el-button>
            </div>
          </div>
        </div>
      </el-card>

      <!-- 邮箱与通知偏好 -->
      <el-card v-loading="loadingMail" shadow="never" class="fcard">
        <div class="panel-h">
          <TipLabel class="pt" label="绑定邮箱" tip="管理员开启找回密码功能后，可以通过绑定邮箱找回密码。换绑需要用旧邮箱验证码或登录密码验证，成功后会通知原邮箱。" />
          <span v-if="email" class="sub-status green"><span class="dot green"></span>已验证</span>
        </div>
        <div class="fbody">
          <div class="frow">
            <span class="fl">当前邮箱</span>
            <div v-if="email !== undefined" class="fctrl">
              <span class="email-address" :class="{ dim: !email }">{{ email || '未绑定' }}</span>
              <el-button size="small" @click="openBind">{{ email ? '换绑' : '绑定' }}</el-button>
            </div>
            <div v-else-if="!loadingMail" class="fctrl">
              <span class="fd-inline">邮箱加载失败</span>
              <el-button link type="primary" @click="loadMailSettings">重试</el-button>
            </div>
          </div>
        </div>

        <div class="panel-h notify-head">
          <TipLabel class="pt" label="通知偏好" tip="关闭邮件提醒后，站内通知仍会送达消息中心。" />
          <span v-if="email === ''" class="dim">绑定邮箱后即可开启邮件提醒。</span>
        </div>
        <div v-if="notifyReady" class="fbody">
          <div class="frow" v-for="c in notifyCats" :key="c.type">
            <span class="fl">{{ c.label }}</span>
            <div class="fctrl">
              <SettingSwitch v-model="c.enabled" :aria-label="c.label" :disabled="!email" />
            </div>
          </div>
          <div v-if="email" class="frow">
            <span class="fl"></span>
            <div class="fctrl">
              <el-button type="primary" size="small" :loading="savingNotify" @click="saveNotifyPrefs">
                保存通知偏好
              </el-button>
            </div>
          </div>
        </div>
        <div v-else-if="!loadingMail" class="fctrl">
          <span class="dim">通知偏好加载失败</span>
          <el-button link type="primary" @click="loadMailSettings">重试</el-button>
        </div>
      </el-card>

      <el-dialog v-model="bindOpen" :title="email ? '换绑邮箱' : '绑定邮箱'" width="min(440px, 92vw)">
        <el-form label-position="top">
          <template v-if="email">
            <el-form-item label="验证旧邮箱（二选一）">
              <el-radio-group v-model="bindForm.oldMode">
                <el-radio-button value="password">密码验证</el-radio-button>
                <el-radio-button value="code">旧邮箱验证码</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item v-if="bindForm.oldMode === 'password'" label="登录密码">
              <el-input v-model="bindForm.oldPassword" type="password" show-password />
            </el-form-item>
            <el-form-item v-else label="旧邮箱验证码">
              <el-input v-model="bindForm.oldCode" placeholder="发送至当前绑定邮箱">
                <template #append>
                  <el-button
                    :loading="bindSending"
                    :disabled="bindCd > 0"
                    @click="sendBindCode(true)"
                  >
                    {{ bindCd > 0 ? `${bindCd}s` : '发送至旧邮箱' }}
                  </el-button>
                </template>
              </el-input>
              <div class="dim email-address">验证码发送至 {{ email }}</div>
            </el-form-item>
          </template>
          <el-form-item label="新邮箱">
            <el-input v-model="bindForm.email" placeholder="输入要绑定的新邮箱" />
          </el-form-item>
          <el-form-item label="新邮箱验证码">
            <div class="email-row">
              <el-input v-model="bindForm.code" placeholder="6 位数字" />
              <el-button :loading="bindSending" :disabled="bindCd > 0" @click="sendBindCode()">
                {{ bindCd > 0 ? `${bindCd}s 后重发` : '获取验证码' }}
              </el-button>
            </div>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="bindOpen = false">取消</el-button>
          <el-button type="primary" :loading="bindLoading" @click="submitBind">绑定</el-button>
        </template>
      </el-dialog>
    </template>
  </div>
</template>

<style scoped>
/* v3 settings-wrap：单列表单页；容器与全站统一 1440（2026-10-26 页头对齐拍板），宽度由卡内表单自带留白控制 */
.settings-wrap {
  max-width: var(--soj-container);
}

.fcard {
  margin-bottom: var(--soj-sp-16);
}

/* 设置页的字段行自带上下留白，卡体只补足首尾间距。 */
.fcard :deep(.el-card__body) {
  padding: var(--soj-sp-8) var(--soj-sp-24) var(--soj-sp-14);
}

.fcard .panel-h {
  padding-inline: 0;
  flex-wrap: wrap;
}

.notify-head {
  margin-top: var(--soj-sp-8);
  border-top: 1px solid var(--soj-line);
}

.notify-head .dim { font-size: var(--soj-fs-13); }
.email-address { overflow-wrap: anywhere; }

.fbody .setting-field {
  width: min(100%, 320px);
  min-width: 0;
}

/* 资料公开开关行（v0.23）：输入控件 + 行内开关组 */
.fctrl-line {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-24);
  flex-wrap: wrap;
}

.vis-sw {
  display: inline-flex;
  align-items: center;
  gap: var(--soj-sp-8);
  font-size: var(--soj-fs-13);
  color: var(--soj-ink-3);
  cursor: pointer;
  white-space: nowrap;
  user-select: none;
}

.frow-top {
  align-items: flex-start;
}

.fctrl {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-10);
  flex-wrap: wrap;
  min-width: 0;
}

.tpl {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: var(--soj-sp-8);
}

.email-row {
  display: flex;
  align-items: center;
  gap: var(--soj-sp-12);
  width: 100%;
}

</style>
