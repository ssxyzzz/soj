import { computed, onBeforeUnmount, ref, shallowRef, watch, type Ref } from 'vue'
import { courseApi, type Narration } from '@/api/courses'
import { usePolling } from '@/composables/usePolling'
import { ElMessage } from 'element-plus'
import { createSpeaker, findXiaoxiao, speechScript, speechTail } from './xiaoxiao'
import { useUserStore } from '@/stores/user'

type Voice = 'xiaoxiao' | 'suqing'
type Source = { courseId?: number; lessonId?: string; stage?: string }
interface Pending { controller: AbortController; retry: boolean; loading: boolean }

// The sandbox can request a validated step, never an arbitrary URL or speech text.
// Blobs stay scoped to this player and are discarded on a lesson or voice change.
export function useLessonVoice(
  frame: Ref<HTMLIFrameElement | undefined>, audio: Readonly<Ref<Narration | undefined>>, source: Source, html: () => string,
) {
  const user = useUserStore()
  const account = user.uid
  const key = 'soj_lesson_voice_' + account
  const script = computed(() => audio.value?.segmented ? speechScript(html(), audio.value.steps) : undefined)
  const synth = typeof window.SpeechSynthesisUtterance === 'function' ? window.speechSynthesis : undefined
  const speaker = synth && createSpeaker(synth)
  const xiao = shallowRef<SpeechSynthesisVoice>()
  const available = computed(() => !!(script.value && xiao.value))
  const selected = ref<Voice>()
  const failed = ref(false)
  const waitForPause = ref(false)
  let playing = false
  let browserStep: { step: number; ticket: number } | undefined
  try {
    const v = localStorage.getItem(key)
    if (v === 'xiaoxiao' || v === 'suqing') selected.value = v
    else if (v) localStorage.removeItem(key)
  } catch { /* preference storage may be unavailable */ }

  // Only explicit choices persist. An empty initial list or a temporary failure
  // must not permanently override automatic selection on the next lesson.
  const voice = computed<Voice>({
    get: () => available.value && !failed.value && !waitForPause.value && selected.value !== 'suqing' ? 'xiaoxiao' : 'suqing',
    set: (choice) => {
      if (choice === 'xiaoxiao' && !available.value) return
      selected.value = choice
      failed.value = false
      waitForPause.value = false
      try { localStorage.setItem(key, choice) } catch { /* keep in memory */ }
    },
  })
  function detect() {
    let found: SpeechSynthesisVoice | undefined
    try { if (synth) found = findXiaoxiao(synth.getVoices()) } catch { /* restricted browser */ }
    if (found && !xiao.value && playing) waitForPause.value = true
    xiao.value = found
  }
  if (synth) {
    detect()
    synth.addEventListener('voiceschanged', detect)
    onBeforeUnmount(() => synth.removeEventListener('voiceschanged', detect))
  }
  function fallback() {
    if (voice.value !== 'xiaoxiao') return
    failed.value = true
    ElMessage.warning('微软晓晓暂时无法朗读，已切换至米粒苏晴。')
  }
  function announce(action: 'speechStart' | 'speechEnd', id: number, ticket: number) {
    frame.value?.contentWindow?.postMessage({ channel: 'soj:player', action, id, ticket }, '*')
  }
  function speak(step: number, ticket: number, rate: number, offset: number) {
    const track = script.value
    if (!speaker || !xiao.value || !track || !track.lines[step - 1] ||
        (navigator.userActivation && !navigator.userActivation.hasBeenActive)) return fallback()
    const line = speechTail(track.lines[step - 1], offset)
    browserStep = { step, ticket }
    speaker.speak(line, xiao.value, track.speed * rate, {
      start: () => announce('speechStart', step, ticket),
      end: () => {
        browserStep = undefined
        announce('speechEnd', step, ticket)
      },
      fail: fallback,
    })
  }

  const cache = new Map<number, Blob>()
  const requests = new Map<number, Pending>()
  let wanted: { step: number; ticket: number } | undefined
  let retrying = false

  const retry = usePolling(() => {
    for (const [step, item] of requests) {
      if (item.retry && !item.loading) void fetchStep(step, item)
    }
    if (![...requests.values()].some(p => p.retry || p.loading)) {
      retrying = false
      return false
    }
  }, 750, {
    maxDurationMs: 20000,
    onExpire() {
      for (const step of requests.keys()) deliver(step)
      cancel()
    },
  })

  function cancel() {
    playing = false
    browserStep = undefined
    speaker?.cancel()
    wanted = undefined
    retrying = false
    retry.stop()
    for (const item of requests.values()) item.controller.abort()
    requests.clear()
  }
  function clear() { cancel(); cache.clear() }
  watch([audio, () => user.uid], clear, { flush: 'sync' })
  watch(voice, () => {
    clear()
    frame.value?.contentWindow?.postMessage({ channel: 'soj:player', action: 'voice' }, '*')
  })
  onBeforeUnmount(clear)

  function deliver(step: number, blob?: Blob) {
    if (wanted?.step !== step) return
    const { ticket } = wanted
    wanted = undefined
    frame.value?.contentWindow?.postMessage({ channel: 'soj:player', action: 'clip', id: step, ticket, blob }, '*')
    if (blob) ahead(step)
  }

  async function fetchStep(step: number, item: Pending) {
    const track = audio.value
    if (!track?.segmented || user.uid !== account) return
    item.loading = true
    item.retry = false
    try {
      const clip = await courseApi.clip(source, track.version, 'suqing', step, item.controller.signal)
      if (requests.get(step) !== item) return
      if (!clip) {
        item.retry = true
        if (!retrying) {
          retrying = true
          retry.restart()
        }
        return
      }
      cache.set(step, clip)
      if (cache.size > 12) cache.delete(cache.keys().next().value!)
      deliver(step, clip)
    } catch {
      if (requests.get(step) === item) deliver(step)
    } finally {
      item.loading = false
      if (!item.retry && requests.get(step) === item) requests.delete(step)
    }
  }

  function load(step: number) {
    if (voice.value !== 'suqing' || user.uid !== account || !audio.value?.segmented || step < 1 || step > audio.value.steps) return
    const saved = cache.get(step)
    if (saved) {
      cache.delete(step)
      cache.set(step, saved)
      deliver(step, saved)
    } else if (!requests.has(step)) {
      const item = { controller: new AbortController(), retry: false, loading: false }
      requests.set(step, item)
      void fetchStep(step, item)
    }
  }

  function ahead(step: number) { load(step + 1); load(step + 2) }

  function receive(action: string, step: number, ticket: number, rate?: number, offset?: number) {
    if (!audio.value?.segmented || user.uid !== account) return
    if (action === 'cancelVoice') {
      cancel()
      waitForPause.value = false
      return
    }
    if (!Number.isSafeInteger(step) || step < 1 || step > audio.value.steps || !Number.isSafeInteger(ticket)) return
    if (action === 'pauseVoice' || action === 'resumeVoice') {
      if (browserStep?.ticket === ticket && browserStep.step === step) {
        if (action === 'pauseVoice') speaker?.pause()
        else speaker?.resume()
      }
      return
    }
    if (action !== 'clip' && action !== 'ahead') return
    playing = true
    if (voice.value === 'xiaoxiao') {
      if (action === 'clip') {
        const speed = typeof rate === 'number' && rate >= 0.75 && rate <= 2 ? rate : 1
        speak(step, ticket, speed, typeof offset === 'number' ? offset : 0)
      }
      return
    }
    for (const [n, item] of requests) {
      if (n < step || n > step + 2) {
        requests.delete(n)
        item.controller.abort()
      }
    }
    if (action === 'ahead') return ahead(step)
    wanted = { step, ticket }
    load(step)
  }
  return { voice, available, receive, cancel, load }
}
