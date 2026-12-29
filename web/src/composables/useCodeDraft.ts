import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'

import { useListener } from '@/composables/useWindowListener'
import { useUserStore } from '@/stores/user'
import { draftPrefix } from '@/utils/codeDraft'
import { defaultLang, templateFor } from '@/utils/code'

interface Draft { code: string; lang: string }

// 一道题在同一场景中只有一份草稿。切换语言只改变草稿的语言标记。
export function useCodeDraft(
  open: () => boolean,
  context: () => string,
  allowed: () => string[],
  initial: () => string | undefined,
) {
  const user = useUserStore()
  const key = computed(() => user.uid ? draftPrefix(user.uid) + context() : '')
  const code = ref('')
  const lang = ref(defaultLang())
  let active = ''
  let owner = 0
  let dirty = false
  let timer: ReturnType<typeof setTimeout> | undefined
  let warned = false

  function warn() {
    if (warned) return
    warned = true
    ElMessage.warning('无法使用标签页存储，请在离开前复制代码')
  }

  function flush() {
    clearTimeout(timer)
    if (!dirty || !active || owner !== user.uid || !user.token) return
    try {
      sessionStorage.setItem(active, JSON.stringify({ code: code.value, lang: lang.value }))
      dirty = false
    } catch {
      warn()
    }
  }

  function start() {
    if (!key.value || active === key.value) return
    dirty = false
    const langs = allowed()
    let draft: Draft | undefined
    try {
      const raw = sessionStorage.getItem(key.value)
      if (raw) {
        const saved = JSON.parse(raw)
        if (typeof saved?.code === 'string' && typeof saved.lang === 'string') draft = saved
      }
    } catch {
      warn()
    }
    const selected = draft?.lang ?? defaultLang()
    lang.value = langs.includes(selected) ? selected : langs[0]
    code.value = draft?.code ?? (initial() || templateFor(lang.value))
    owner = user.uid
    active = key.value
  }

  watch([code, lang], () => {
    if (!active || !open() || active !== key.value) return
    dirty = true
    clearTimeout(timer)
    timer = setTimeout(flush, 500)
  }, { flush: 'sync' })

  watch([key, open], ([nextKey, isOpen]) => {
    if (!isOpen || active !== nextKey) flush()
    if (active !== nextKey) {
      active = ''
      dirty = false
      code.value = ''
    }
    if (isOpen) start()
  }, { immediate: true })

  useListener(window, 'pagehide', flush)
  useListener(document, 'visibilitychange', () => { if (document.hidden) flush() })
  onBeforeUnmount(flush)

  function changeLang(next: string) {
    if (!allowed().includes(next)) return
    if (!code.value.trim() || code.value === templateFor(lang.value)) code.value = templateFor(next)
    lang.value = next
  }
  return { code, lang, changeLang, key }
}
