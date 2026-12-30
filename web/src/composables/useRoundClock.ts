import { computed, ref, watch } from 'vue'
import { usePolling } from './usePolling'

// 每秒只更新本地时间。边界到达后向服务端确认，发布任务有延迟时限次退避。
// 客户端时间不能直接开放试题、提交或成绩。
export function useRoundClock(boundary: () => number, refresh: () => Promise<void>) {
  const now = ref(Date.now())
  const at = computed(boundary)
  let attempts = 0
  let checkAt = Infinity
  const clock = usePolling(async () => {
    now.value = Date.now()
    if (now.value < checkAt) return
    const expected = at.value
    try {
      await refresh()
    } catch { /* 请求失败由接口层报告 */ }
    if (at.value !== expected) return false // 新边界已由 watch 接管
    if (++attempts >= 5) return false
    checkAt = Date.now() + attempts * 6000
  }, 1000)
  watch(at, next => {
    clock.stop()
    now.value = Date.now()
    attempts = 0
    checkAt = next
    if (Number.isFinite(next)) clock.restart()
  }, { immediate: true })
  return now
}
