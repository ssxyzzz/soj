// 站点主题（2026-10-26 双主题；2026-11-30 页脚入口改名；v0.102 三主题）：
// 浅色 light（默认）/ 藏蓝 navy / 深色 dark，三值互斥，落 <html data-theme>。
// 变量覆写组在 main.css：浅色基块（:root）+ [data-theme='navy']、html[data-theme='dark'] 两块覆写。
// 持久化仅走本地 localStorage（soj_theme）；index.html 内联脚本与 main.ts 挂载前各应用一次——
// 前者管首帧（CSS chunk 到达前），后者回填响应式状态。
// 恒白岛（打印页 / 挑战全屏页 / 画板纸张）：根节点自带 data-theme='light' | 'navy'——取站点色相、
// 恒为明色，main.css 浅色基块的选择器同时命中这些根节点（useIslandTheme）。
import { computed, readonly, ref } from 'vue'

export type ThemeName = 'light' | 'navy' | 'dark'
/** 恒白岛根节点的取值：站点色相，不含深色 */
export type IslandTheme = Exclude<ThemeName, 'dark'>

const KEY = 'soj_theme'
const NAMES: ThemeName[] = ['light', 'navy', 'dark']

// 未知取值（含改版前存下的 v5）一律归默认浅色，无需迁移
function normalize(v: string | null | undefined): ThemeName {
  return NAMES.includes(v as ThemeName) ? (v as ThemeName) : 'light'
}

export function currentTheme(): ThemeName {
  return normalize(localStorage.getItem(KEY))
}

const themeName = ref<ThemeName>(currentTheme())

export function isDark(t: ThemeName = themeName.value): boolean {
  return t === 'dark'
}

/** 某节点实际生效的主题：取其就近的 data-theme（恒白岛根节点优先于 <html>）——
 * 岛内组件（如代码编辑器）据此判定明暗 */
export function themeOf(el: Element | null | undefined): ThemeName {
  return normalize(el?.closest('[data-theme]')?.getAttribute('data-theme'))
}

/** 站点主题名的只读响应式引用（与 <html data-theme> 同步） */
export function useSiteTheme() {
  return readonly(themeName)
}

/** 恒白岛根节点的 data-theme：跟站点色相走，深色下退回浅色 */
export function useIslandTheme() {
  return computed<IslandTheme>(() => (themeName.value === 'navy' ? 'navy' : 'light'))
}

// <html data-theme> 变化的唯一通知源：页脚切换、BoardView 调色板、三处 CodeMirror 编辑器共用
let observer: MutationObserver | null = null
const watchers = new Set<(t: ThemeName) => void>()

function observe() {
  if (observer) return
  observer = new MutationObserver(() => {
    const t = normalize(document.documentElement.dataset.theme)
    themeName.value = t
    for (const fn of watchers) fn(t)
  })
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
}

/** 主题变化时回调；返回取消函数 */
export function watchTheme(cb: (t: ThemeName) => void): () => void {
  observe()
  watchers.add(cb)
  return () => {
    watchers.delete(cb)
  }
}

export function applyTheme(t: ThemeName) {
  const next = normalize(t)
  document.documentElement.dataset.theme = next
  localStorage.setItem(KEY, next)
  themeName.value = next // MutationObserver 回调是异步的；这里同步落，调用方不必等一拍
}

export function initTheme(): ThemeName {
  const t = currentTheme()
  document.documentElement.dataset.theme = t
  themeName.value = t
  return t
}
