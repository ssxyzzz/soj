<script setup lang="ts">
import { computed } from 'vue'
import { Settings2 } from 'lucide-vue-next'

import SettingSwitch from '@/components/SettingSwitch.vue'
import { useLevelsStore } from '@/stores/levels'
import { useUserStore } from '@/stores/user'
import { autocompleteAvailable, autocompleteOn, defaultCodeFormat, saveEditorPrefs } from '@/utils/code'
import type { CodeFormat } from '@/types'

defineProps<{ python: boolean }>()
const user = useUserStore()
const levels = useLevelsStore()
const unlocked = computed(autocompleteAvailable)
const ac = computed(autocompleteOn)
const format = computed(() => user.prefs.codeFormat ?? defaultCodeFormat)
const switches = [
  ['compactOperators', '运算符两侧空格'],
  ['compactKeywords', '关键字后空格'],
  ['compactCommas', '逗号后空格'],
  ['keepBlankLines', '合并连续空行'],
] as const

function setRule(key: keyof CodeFormat, value: boolean) {
  saveEditorPrefs({ codeFormat: { ...format.value, [key]: value } })
}
function resetEditor() {
  saveEditorPrefs({ codeFont: 'Consolas', codeFontSize: 14, codeWrap: false, autocomplete: false })
}
</script>

<template>
  <el-popover trigger="click" placement="bottom-end" width="min(344px, calc(100vw - 24px))" :persistent="false">
    <template #reference>
      <el-button aria-label="编辑器设置" title="编辑器设置"><Settings2 :size="18" /></el-button>
    </template>
    <section class="wb-prefs">
      <div class="head">
        <b>编辑器设置</b>
        <el-button link type="primary" size="small" aria-label="恢复编辑器默认值" @click="resetEditor">恢复默认</el-button>
      </div>
      <div class="option">
        字体
        <el-select :model-value="user.prefs.codeFont || 'Consolas'" class="choice" aria-label="编辑器字体" :teleported="false" @change="(v: string) => saveEditorPrefs({ codeFont: v })">
          <el-option v-for="font in ['Consolas', 'Menlo', 'Monaco']" :key="font" :label="font" :value="font" />
        </el-select>
      </div>
      <div class="option">
        字号
        <el-input-number class="choice" :model-value="user.prefs.codeFontSize || 14" :min="12" :max="48" :precision="0" aria-label="编辑器字号" @change="(v?: number) => v && saveEditorPrefs({ codeFontSize: v })" />
      </div>
      <label class="option">自动换行
        <SettingSwitch :model-value="!!user.prefs.codeWrap" @update:model-value="saveEditorPrefs({ codeWrap: $event })" />
      </label>
      <label class="option">代码补全
        <span v-if="!unlocked" class="lock">Lv.{{ levels.autocompleteMinLevel() }} 解锁</span>
        <SettingSwitch :disabled="!unlocked" :model-value="ac" @update:model-value="saveEditorPrefs({ autocomplete: $event })" />
      </label>
      <template v-if="!python">
        <div class="head format-title">
          <b>自动对齐</b>
          <el-button link type="primary" size="small" aria-label="恢复自动对齐默认值" @click="saveEditorPrefs({ codeFormat: { ...defaultCodeFormat } })">恢复默认</el-button>
        </div>
        <div class="option">
          对齐模式
          <el-select class="choice" aria-label="对齐模式" :teleported="false" :model-value="format.indentOnly" @change="(v: boolean) => setRule('indentOnly', v)">
            <el-option label="完整格式化" :value="false" /><el-option label="仅调整缩进" :value="true" />
          </el-select>
        </div>
        <template v-if="!format.indentOnly">
          <div class="option">
            大括号位置
            <el-select class="choice" aria-label="大括号位置" :teleported="false" :model-value="format.attachBrace" @change="(v: boolean) => setRule('attachBrace', v)">
              <el-option label="独立成行" :value="false" /><el-option label="紧跟上一行" :value="true" />
            </el-select>
          </div>
          <label v-for="[key, label] in switches" :key="key" class="option">{{ label }}
            <SettingSwitch :model-value="!format[key]" @update:model-value="setRule(key, !$event)" />
          </label>
        </template>
      </template>
    </section>
  </el-popover>
</template>

<style scoped>
.wb-prefs {
  max-height: min(70dvh, 540px);
  overflow: auto;
  overscroll-behavior: contain;
  padding: var(--soj-sp-4) var(--soj-sp-8);
  color: var(--soj-ink);
}
.head { margin-bottom: var(--soj-sp-8); color: var(--soj-heading); }
.option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--soj-sp-8);
  min-height: 42px;
  font-size: var(--soj-fs-14);
}
.choice { width: min(158px, 60%); flex: none; }
.format-title { border-top: 1px solid var(--soj-line); padding-top: var(--soj-sp-14); margin-top: var(--soj-sp-12); }
.lock { color: var(--soj-ink-3); font-size: var(--soj-fs-12); margin-left: auto; }
</style>
