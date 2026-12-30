<script setup lang="ts">
// 系统设置 · 注册与邮箱页（2026-10-28 拆分）：自助注册开关 / 验证方式 / 找回开关 / SMTP 通道。
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

import { adminApi } from '@/api'
import { useSiteStore } from '@/stores/site'

const allowRegister = ref(true)
const registerVerifyMode = ref<'none' | 'email'>('none')
const passwordResetEnabled = ref(false)

const mailChannel = ref<'log' | 'smtp'>('log')
const smtpHost = ref('')
const smtpPort = ref(465)
const smtpUsername = ref('')
// 授权码不回明文（v0.103）：输入框只收新值，留空 = 不修改；已存与否看 smtpPasswordSet
const smtpPassword = ref('')
const smtpPasswordSet = ref(false)
const smtpFrom = ref('')

const saving = ref(false)
const clearingPwd = ref(false)

onMounted(async () => {
  try {
    const s = await adminApi.getSettings()
    allowRegister.value = s.allow_register
    registerVerifyMode.value = s.register_verify_mode ?? 'none'
    passwordResetEnabled.value = !!s.password_reset_enabled
    mailChannel.value = s.mail_channel ?? 'log'
    smtpHost.value = s.smtp_host || ''
    smtpPort.value = s.smtp_port || 465
    smtpUsername.value = s.smtp_username || ''
    smtpPasswordSet.value = !!s.smtp_password_set
    smtpFrom.value = s.smtp_from || ''
  } catch {
    // 加载失败保留默认值展示
  }
})

async function save() {
  saving.value = true
  try {
    const s = await adminApi.updateSettings({
      allow_register: allowRegister.value,
      register_verify_mode: registerVerifyMode.value,
      password_reset_enabled: passwordResetEnabled.value,
      mail_channel: mailChannel.value,
      smtp_host: smtpHost.value.trim(),
      smtp_port: smtpPort.value,
      smtp_username: smtpUsername.value.trim(),
      // 留空不提交 = 不修改已存授权码
      ...(smtpPassword.value ? { smtp_password: smtpPassword.value } : {}),
      smtp_from: smtpFrom.value.trim(),
    })
    smtpPasswordSet.value = !!s.smtp_password_set
    smtpPassword.value = ''
    ElMessage.success('注册与邮箱设置已保存')
    // 注册开关/验证方式/找回开关改了登录页要跟着变：重置站点公开状态缓存
    useSiteStore().refresh()
  } finally {
    saving.value = false
  }
}

// 清除已存授权码（局部保存：只带清除标志，其余设置不动）
async function clearPassword() {
  try {
    await ElMessageBox.confirm(
      '清除已保存的 SMTP 授权码？重新配置前将无法通过 SMTP 发信。',
      '清除授权码',
      { type: 'warning', confirmButtonType: 'danger', confirmButtonText: '清除', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  clearingPwd.value = true
  try {
    const s = await adminApi.updateSettings({ smtp_password_clear: true })
    smtpPasswordSet.value = !!s.smtp_password_set
    smtpPassword.value = ''
    ElMessage.success('授权码已清除')
  } finally {
    clearingPwd.value = false
  }
}
</script>

<template>
  <SettingsCard title="注册与邮箱" :saving="saving" @save="save">
    <h3 class="section-title">注册与找回密码</h3>
    <SettingRow label="允许自助注册" hint="关闭后请在用户管理中创建账号，已有账号仍可登录。">
      <SettingSwitch v-model="allowRegister" aria-label="允许自助注册" />
    </SettingRow>
    <SettingRow label="注册验证方式" hint="启用邮箱验证后，每个邮箱只能绑定一个账号。">
      <el-radio-group v-model="registerVerifyMode" aria-label="注册验证方式">
        <el-radio-button value="none">无需验证</el-radio-button>
        <el-radio-button value="email">邮箱验证码</el-radio-button>
      </el-radio-group>
    </SettingRow>
    <SettingRow label="允许找回密码" hint="用户可以在登录页通过已绑定的邮箱重置密码。">
      <SettingSwitch v-model="passwordResetEnabled" aria-label="允许找回密码" />
    </SettingRow>

    <h3 class="section-title">邮件发送</h3>
    <SettingRow
      label="发送方式"
      :hint="mailChannel === 'log' ? '验证码写入服务器日志，不发送邮件。' : '通过 SMTP 发送验证码、密码重置邮件和通知。'"
      tip="使用 SMTP 前请填写完整的服务器配置，否则邮件无法发出。"
    >
      <el-radio-group v-model="mailChannel" aria-label="发送方式">
        <el-radio-button value="log">仅记日志</el-radio-button>
        <el-radio-button value="smtp">SMTP 发信</el-radio-button>
      </el-radio-group>
    </SettingRow>
    <template v-if="mailChannel === 'smtp'">
      <SettingRow label="SMTP 主机" wide>
        <el-input v-model="smtpHost" placeholder="如 smtp.example.com" />
      </SettingRow>
      <SettingRow label="SMTP 端口" hint="常用端口为 465（SSL）或 587（STARTTLS）。">
        <el-input-number v-model="smtpPort" :min="1" :max="65535" />
      </SettingRow>
      <SettingRow label="SMTP 账号" wide>
        <el-input v-model="smtpUsername" placeholder="填写发信账号" />
      </SettingRow>
      <SettingRow label="SMTP 授权码" hint="请使用邮件服务商生成的授权码。留空保留已保存的授权码。" wide>
        <div class="pwd-row">
          <el-input
            v-model="smtpPassword"
            type="password"
            show-password
            aria-label="SMTP 授权码"
            :placeholder="smtpPasswordSet ? '已配置' : '填写授权码'"
          />
          <el-button v-if="smtpPasswordSet" size="small" type="danger" :loading="clearingPwd" @click="clearPassword">清除授权码</el-button>
        </div>
      </SettingRow>
      <SettingRow label="发件人" wide>
        <el-input v-model="smtpFrom" placeholder="如 SOJ <no-reply@example.com>" />
      </SettingRow>
    </template>
  </SettingsCard>
</template>

<style scoped>
.pwd-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  width: 100%;
  gap: var(--soj-sp-8);
}

.pwd-row .el-input {
  flex: 0 1 320px;
}
</style>
