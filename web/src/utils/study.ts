import type { AssignmentProblem, ContestDetail, ContestListItem, ListChapter } from '@/types'

type Answer = Pick<AssignmentProblem, 'submitted' | 'status' | 'my_score' | 'result_hidden'> & { score?: number }

// 只汇总可见行。隐藏期间只认提交标记，不能借个人统计推断评测结果。
export function answerProgress(rows: Answer[], hidden = false) {
  let submitted = 0, solved = 0, score = 0, maximum = 0
  const concealed = hidden || rows.some(row => row.result_hidden)
  for (const row of rows) {
    if (row.submitted || (!concealed && row.status)) submitted++
    if (concealed) continue
    const full = row.score && row.score > 0 ? row.score : 100
    const best = row.my_score ?? 0
    maximum += full
    score += best
    if (best >= full) solved++
  }
  return { submitted, total: rows.length, result: concealed ? null : { solved, score, maximum } }
}

export type ProblemOrigin =
  | { kind: 'list' | 'assignment' | 'exam' | 'contest'; id: number }
  | { kind: 'pk'; id: number; raceId: number }
export type ProblemPage = 'solution' | 'edit' | 'challenge'

export function problemOrigin(params: Record<string, unknown>): ProblemOrigin | undefined {
  if (params.lid) return { kind: 'list', id: Number(params.lid) }
  if (params.aid) return { kind: 'assignment', id: Number(params.aid) }
  if (params.examId) return { kind: 'exam', id: Number(params.examId) }
  if (params.contestId) return { kind: 'contest', id: Number(params.contestId) }
  if (params.classId && params.raceId) return { kind: 'pk', id: Number(params.classId), raceId: Number(params.raceId) }
}

// 只携带题单检索所需的参数，班级名称和题单名称始终从服务端读。
export function listSearch(query: Record<string, unknown>) {
  if (typeof query.kw !== 'string' || !query.kw.trim()) return ''
  const params = new URLSearchParams({ kw: query.kw.trim().slice(0, 128) })
  const page = Number(query.page)
  if (Number.isSafeInteger(page) && page > 1) params.set('page', String(page))
  return '?' + params.toString()
}

export function problemPath(pid: number, origin?: ProblemOrigin, page?: ProblemPage, search = '') {
  const base = !origin ? '' : origin.kind === 'pk'
    ? `/classes/${origin.id}/pk/${origin.raceId}`
    : `/${origin.kind}s/${origin.id}`
  const suffix = page ? '/' + page : ''
  return `${base}/problems/${pid}${suffix}${origin?.kind === 'list' ? search : ''}`
}

// 已锁题时比赛优先，其次是考试；无锁时沿用入口的作用域。
export function scopedProblemPath(row: Pick<AssignmentProblem, 'id' | 'exam_id' | 'contest_id'>, origin?: ProblemOrigin) {
  if (row.contest_id) return problemPath(row.id, { kind: 'contest', id: row.contest_id })
  if (row.exam_id) return problemPath(row.id, { kind: 'exam', id: row.exam_id })
  return problemPath(row.id, origin)
}

export function assignmentProblemRoute(id: number, row: Pick<AssignmentProblem, 'id' | 'exam_id' | 'contest_id'>) {
  return scopedProblemPath(row, { kind: 'assignment', id })
}

export function listProblems(chapters: ListChapter[]) {
  const seen = new Set<number>()
  return chapters.flatMap(ch => [...ch.problems, ...ch.sections.flatMap(section => section.problems)])
    .filter(row => {
      if (seen.has(row.id)) return false
      seen.add(row.id)
      return true
    })
}

export function studySummary(s: string) {
  return (s || '')
    .replace(/```[\s\S]*?```/g, ' ')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[#>*`~_|]/g, '')
    .replace(/\s+/g, ' ')
    .trim()
}

type Schedule = Pick<ContestListItem, 'start' | 'end' | 'status'>

const priority = { running: 0, scheduled: 1, ended: 2 }

// 同时进行的场次按结束时间，未开始按开始时间，历史场次最近结束的在前。
export function compareRounds(a: Schedule, b: Schedule) {
  if (a.status !== b.status) return priority[a.status] - priority[b.status]
  if (a.status === 'scheduled') return Date.parse(a.start) - Date.parse(b.start)
  const diff = Date.parse(a.end) - Date.parse(b.end)
  return a.status === 'ended' ? -diff : diff
}

export function nextBoundary(rounds: Schedule[]) {
  let boundary = Infinity
  for (const round of rounds) {
    if (round.status === 'ended') continue
    const at = Date.parse(round.status === 'scheduled' ? round.start : round.end)
    if (at < boundary) boundary = at
  }
  return boundary
}

export function countdown(ms: number) {
  const seconds = Math.ceil(Math.max(0, ms) / 1000)
  const days = Math.floor(seconds / 86400)
  const hh = Math.floor(seconds / 3600) % 24
  const mm = Math.floor(seconds / 60) % 60
  const clock = [hh, mm, seconds % 60].map(n => String(n).padStart(2, '0')).join(':')
  return days > 0 ? `${days} 天 ${clock}` : clock
}

export function durationMinutes(start: string, end: string) {
  return Math.ceil((Date.parse(end) - Date.parse(start)) / 60000)
}

export function roundTimePercent(round: Schedule, now: number) {
  const start = Date.parse(round.start)
  const duration = Date.parse(round.end) - start
  return duration > 0 ? Math.max(0, Math.min(100, (now - start) / duration * 100)) : 0
}

export function roundBoundary(r: ContestDetail | null) {
  if (!r) return Infinity
  if (r.status !== 'ended') return nextBoundary([r])
  return r.published ? Infinity : Date.parse(r.hidden_until || r.end)
}
