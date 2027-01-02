import type { Lesson, Narration } from '@/api/courses'

export function clockTime(seconds: number) {
  const n = Math.floor(seconds)
  return Math.floor(n / 60) + ':' + String(n % 60).padStart(2, '0')
}

export function trackLength(audio: Narration) { return audio.segmented ? audio.steps : audio.duration }

export function positionLabel(time: number, audio?: Narration) {
  return audio?.segmented ? '第 ' + (Math.floor(time) + 1) + ' 步' : clockTime(time)
}

export function lessonSize(lesson: Pick<Lesson, 'pages' | 'narration'>) {
  const audio = lesson.narration
  if (audio?.segmented) return `${audio.chapters} 节 · ${audio.steps} 步`
  return audio ? `${audio.chapters} 节 · ${clockTime(audio.duration)}` : `${lesson.pages} 页`
}

// 只保留此浏览器内同一账号最近 100 个播放位置，不由课件指定存储键。
interface Bookmark { lesson: string; version: string; time: number }
const limit = 100
function key(uid: number) { return 'soj_lesson_positions_' + uid }

export function bookmarks(uid: number): Bookmark[] {
  if (!uid) return []
  try {
    const parsed = JSON.parse(localStorage.getItem(key(uid)) || '[]')
    return Array.isArray(parsed) ? parsed.slice(0, limit).filter(b =>
      typeof b?.lesson === 'string' && typeof b.version === 'string' && Number.isFinite(b.time) && b.time > 0,
    ) : []
  } catch { return [] }
}

export function positionFor(items: Bookmark[], lesson: string, audio?: Narration) {
  const mark = items.find(b => b.lesson === lesson && b.version === audio?.version)
  return audio && mark && mark.time < trackLength(audio) - (audio.segmented ? 0.001 : 0.2) ? mark.time : 0
}

export function savePosition(uid: number, id: string, audio: Narration, time: number) {
  if (!uid || !id || !Number.isFinite(time)) return
  const items = bookmarks(uid).filter(b => b.lesson !== id)
  if (time > 0 && time < trackLength(audio) - (audio.segmented ? 0.001 : 0.2)) {
    items.unshift({ lesson: id, version: audio.version, time })
  }
  try {
    localStorage.setItem(key(uid), JSON.stringify(items.slice(0, limit)))
  } catch { /* 存储不可用时照常播放 */ }
}
