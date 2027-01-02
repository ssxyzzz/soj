<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ArrowRight, ChevronLeft, ChevronRight, Headphones, List, Maximize, Minimize, RotateCcw } from 'lucide-vue-next'
import type { Slide } from '@/api/courses'
import { useListener } from '@/composables/useWindowListener'
import { useSiteTheme } from '@/utils/theme'
import { useLessonVoice } from './useLessonVoice'
import { frameDocument } from './frame'
import { useUserStore } from '@/stores/user'
import { bookmarks, positionFor, positionLabel, savePosition, trackLength } from '@/utils/courseProgress'

const props = defineProps<{ pages: Slide[]; start?: string; lessonId?: string; courseId?: number; stage?: string; at?: number }>()
const emit = defineEmits<{ change: [id: string]; position: [time: number] }>()
const theme = useSiteTheme()
const frame = ref<HTMLIFrameElement>()
const player = ref<HTMLElement>()
const full = ref(false)
const steps = ref(false)
const revision = ref(0)
const index = ref(0)
const page = computed(() => props.pages[index.value])
const audio = computed(() => props.pages.length === 1 ? page.value?.narration : undefined)
const { voice, available, receive, cancel, load } = useLessonVoice(frame, audio, props, () => page.value?.html ?? '')
const uid = useUserStore().uid
const lessonId = props.lessonId
const resume = ref(0)
let pending: number | undefined
let timer = 0

function flush() {
  window.clearTimeout(timer)
  timer = 0
  if (pending !== undefined && lessonId && audio.value) savePosition(uid, lessonId, audio.value, pending)
  pending = undefined
}
function report(time: unknown) {
  if (!audio.value || !lessonId || typeof time !== 'number' || !Number.isFinite(time) ||
    time < 0 || time > trackLength(audio.value)) return
  pending = time
  emit('position', time)
  if (!timer) timer = window.setTimeout(flush, 1000)
}
onBeforeUnmount(flush)
useListener(window, 'pagehide', flush)

watch(page, () => {
  const track = audio.value
  if (!track || !lessonId) return
  resume.value = props.at != null && props.at >= 0 && props.at < trackLength(track)
    ? props.at : positionFor(bookmarks(uid), lessonId, track)
  emit('position', resume.value)
}, { immediate: true })
const documentText = computed(() => page.value
  ? frameDocument(page.value.html, audio.value ? resume.value : undefined, audio.value?.segmented) : '')
watch(() => [props.start, props.pages] as const, () => {
  index.value = Math.max(0, props.pages.findIndex(p => p.id === props.start))
}, { immediate: true })
watch(page, () => { steps.value = false })

function go(n: number) {
  if (n < 0 || n >= props.pages.length || n === index.value) return
  index.value = n
  emit('change', props.pages[n].id)
}
function loaded() {
  send('theme')
  if (audio.value?.segmented) load(Math.floor(resume.value) + 1)
}
function reset() {
  cancel()
  if (audio.value) {
    resume.value = 0
    report(0)
    flush()
  }
  steps.value = false
  revision.value++
}
function send(action: 'theme' | 'step' | 'play' | 'previous' | 'next') {
  frame.value?.contentWindow?.postMessage({ channel: 'soj:player', action, theme: theme.value }, '*')
}
watch(theme, () => send('theme'))
function advance() {
  if (steps.value) send('step')
  else go(index.value + 1)
}
async function toggleFull() {
  if (document.fullscreenElement === player.value) {
    await document.exitFullscreen()
  } else if (full.value) {
    full.value = false
  } else {
    try { await player.value!.requestFullscreen() } catch { full.value = true }
  }
}
useListener(document, 'fullscreenchange', () => { full.value = document.fullscreenElement === player.value })
useListener(window, 'message', (e: MessageEvent) => {
  if (!frame.value || e.source !== frame.value.contentWindow || e.origin !== 'null' || e.data?.channel !== 'soj:lesson') return
  switch (e.data.action) {
    case 'clip': case 'cancelVoice': case 'ahead': case 'pauseVoice': case 'resumeVoice':
      receive(e.data.action, e.data.id, e.data.ticket, e.data.rate, e.data.offset)
      break
    case 'position': report(e.data.id); break
    case 'steps': steps.value = e.data.id === true; break
    case 'next': go(index.value + 1); break
    case 'prev': go(index.value - 1); break
    case 'go': go(props.pages.findIndex(p => p.id === e.data.id)); break
    case 'exit': if (full.value) void toggleFull(); break
  }
})
useListener(window, 'keydown', (e: KeyboardEvent) => {
  if (e.defaultPrevented || e.isComposing || e.altKey || e.ctrlKey || e.metaKey) return
  const el = e.target as HTMLElement
  if (el.closest('input, select, textarea, [contenteditable]') || (e.key === ' ' && el.closest('button,a'))) return
  if (el.closest('.el-overlay') && !player.value?.closest('.el-overlay')) return
  if (e.key === 'Escape' && full.value) void toggleFull()
  else if (audio.value) {
    if (e.repeat && e.key === ' ') return
    if (e.key === ' ') send('play')
    else if (e.key === 'ArrowLeft' || e.key === 'PageUp') send('previous')
    else if (e.key === 'ArrowRight' || e.key === 'PageDown') send('next')
    else return
  } else if (e.key === 'ArrowLeft' || e.key === 'PageUp') go(index.value - 1)
  else if (e.key === 'ArrowRight') go(index.value + 1)
  else if (e.key === ' ' || e.key === 'PageDown') advance()
  else return
  e.preventDefault()
})
</script>

<template>
  <section v-if="page" ref="player" class="player card" :class="{ full, narrated: !!audio }" aria-label="课件播放器">
    <iframe
      ref="frame" :key="page.id + ':' + revision" :srcdoc="documentText" :title="page.title"
      sandbox="allow-scripts" referrerpolicy="no-referrer" :allow="audio?.segmented ? 'autoplay' : undefined" @load="loaded"
    />
    <div class="bar">
      <div v-if="audio" class="audio-meta">
        <Headphones :size="16" />
        <select
          v-if="audio.segmented" v-model="voice" class="voice" aria-label="讲解音色"
          :title="available ? '晓晓由微软在线处理当前步骤朗读稿，苏晴由本站提供' : '浏览器未提供可用的晓晓，使用米粒苏晴'"
        >
          <option v-if="available" value="xiaoxiao">微软 · 晓晓（在线）</option>
          <option value="suqing">米粒 · 苏晴</option>
        </select>
        <span v-else>{{ audio.workshop ? '多知识点' : '有声课件' }}</span>
        <span>{{ audio.chapters }} 节 · {{ audio.steps }} 步</span>
        <span v-if="voice === 'xiaoxiao'" class="voice-notice">本步朗读稿由微软在线处理</span>
        <span v-else-if="lessonId" class="resume">{{ resume ? '已从 ' + positionLabel(resume, audio) + ' 继续' : '本机记忆进度' }}</span>
      </div>
      <template v-else>
        <label class="toc" title="页面目录">
          <List :size="18" /><span>{{ page.title }}</span>
          <select aria-label="页面目录" :value="index" @change="go(Number(($event.target as HTMLSelectElement).value))">
            <option v-for="(p, i) in pages" :key="p.id" :value="i">{{ i + 1 }} · {{ p.title }}</option>
          </select>
        </label>
        <button aria-label="上一页" title="上一页（←）" :disabled="index === 0" @click="go(index - 1)"><ChevronLeft /></button>
        <span aria-live="polite">{{ index + 1 }} / {{ pages.length }}</span>
        <button aria-label="下一页" title="下一页（→）" :disabled="index === pages.length - 1" @click="go(index + 1)"><ChevronRight /></button>
        <button v-if="steps" class="step" aria-label="下一步" title="下一步（空格）" @click="advance"><span>下一步</span><ArrowRight /></button>
      </template>
      <button :title="audio ? '从头开始' : '重置本页'" :aria-label="audio ? '从头开始' : '重置本页'" @click="reset">
        <RotateCcw /><span v-if="audio">从头开始</span>
      </button>
      <button :title="full ? '退出全屏' : '全屏授课'" :aria-label="full ? '退出全屏' : '全屏授课'" @click="toggleFull">
        <Minimize v-if="full" /><Maximize v-else />
        <span v-if="audio">{{ full ? '退出全屏' : '全屏授课' }}</span>
      </button>
    </div>
  </section>
</template>

<style scoped>
.player { margin: 0; padding: 0; overflow: hidden; container-type: inline-size; background: var(--soj-card); }
iframe { display: block; width: 100%; aspect-ratio: 16/9; min-height: 320px; max-height: max(370px, calc(100dvh - 310px)); border: 0; background: white; }
.narrated:not(.full) iframe {
  aspect-ratio: auto;
  height: clamp(510px, calc(100dvh - 240px), 820px);
  max-height: none;
}
.audio-meta { display: flex; flex: 1; min-width: 0; align-items: center; gap: var(--soj-sp-10); color: var(--soj-ink-2); font-size: var(--soj-fs-13); }
.voice-notice { color: var(--soj-ink-3); font-size: var(--soj-fs-12); }
.audio-meta svg { flex: none; color: var(--soj-blue); }
.resume { color: var(--soj-ink-3); border-left: 1px solid var(--soj-line-2); padding-left: var(--soj-sp-10); }
.narrated button { font: inherit; font-size: var(--soj-fs-13); }
@container (max-width: 740px) {
  .narrated:not(.full) iframe { height: clamp(500px, calc(100dvh - 214px), 900px); }
  .audio-meta .voice-notice, .audio-meta span:first-of-type, .narrated button span { display: none; }
}
@container (max-width: 410px) {
  .audio-meta .resume, .audio-meta .voice-notice { display: none; }
}
.full { position: fixed; inset: 0; z-index: 4000; display: flex; flex-direction: column; border-radius: 0; }
.full iframe { min-height: 0; max-height: none; flex: 1; }
:global(body:has(.player.full)) { overflow: hidden; }
.bar, .toc, button { display: flex; align-items: center; gap: var(--soj-sp-8); }
.bar { padding: var(--soj-sp-8) var(--soj-sp-12); border-top: 1px solid var(--soj-line); color: var(--soj-ink-2); font-size: var(--soj-fs-14); }
.toc { position: relative; flex: 1; min-width: 0; color: var(--soj-heading); font-weight: var(--soj-fw-emphasis); }
.toc span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.toc svg { flex: none; }
.audio-meta .voice {
  position: static; width: auto; opacity: 1; height: 32px; flex: none;
  background: var(--soj-blue-soft); color: var(--soj-blue); border: 0;
  padding: 0 var(--soj-sp-8); border-radius: var(--el-border-radius-small);
}
select { position: absolute; inset: 0; width: 100%; opacity: 0; cursor: pointer; }
.toc:focus-within { outline: 2px solid var(--soj-blue); }
button { justify-content: center; min-width: 34px; height: 34px; cursor: pointer; color: inherit; background: transparent; border: none; border-radius: var(--el-border-radius-small); }
button svg { width: 18px; }
button:hover:not(:disabled), .step { background: var(--soj-blue-soft); color: var(--soj-blue); }
button:disabled { opacity: .35; cursor: default; }
@container (max-width: 520px) {
  .bar { gap: var(--soj-sp-2); padding: var(--soj-sp-6); }
  .toc span, .step span { display: none; }
  iframe { height: 68dvh; max-height: none; }
}
</style>
