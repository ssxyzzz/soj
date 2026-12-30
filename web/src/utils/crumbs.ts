import type { AssignmentDetail, ContestDetail, DiscussScope } from '@/types'
import type { RoundKind } from '@/api'

export interface CrumbItem {
  label: string
  to?: string
  select?: () => void
}

// 每条路径包含当前层。详情页将末项显示为文本，子页可直接接着追加层级。
export function problemCrumbs(id: number, title = ''): CrumbItem[] {
  return [
    { label: '题库', to: '/problems' },
    { label: title ? `P${id} · ${title}` : `P${id}`, to: `/problems/${id}` },
  ]
}

export function discussCrumbs(scope: DiscussScope, id: number, title = ''): CrumbItem[] {
  if (scope === 'problem') return problemCrumbs(id, title)
  if (scope === 'contest') {
    return [
      { label: '比赛', to: '/contests' },
      { label: title || `C${id}`, to: `/contests/${id}` },
    ]
  }
  return [{ label: '讨论', to: '/discuss' }]
}

export function listCrumbs(id: number, title: string, search = ''): CrumbItem[] {
  return [{ label: '题单', to: '/lists' }, { label: title || '题单详情', to: `/lists/${id}${search}` }]
}

export function classCrumbs(id?: number, name?: string, exams = false): CrumbItem[] {
  const items = [{ label: '班级', to: '/classes' }]
  if (id) items.push({ label: name || '班级详情', to: `/classes/${id}${exams ? '?tab=exams' : ''}` })
  return items
}

type CourseItem = Pick<AssignmentDetail, 'id' | 'title' | 'class_id' | 'class_name'>

export function assignmentCrumbs(a: CourseItem): CrumbItem[] {
  return [...classCrumbs(a.class_id, a.class_name), { label: a.title, to: `/assignments/${a.id}` }]
}

export function roundCrumbs(kind: RoundKind, r: Pick<ContestDetail, 'id' | 'title' | 'class_id' | 'class_name'>): CrumbItem[] {
  const parents = kind === 'exam'
    ? classCrumbs(r.class_id, r.class_name, true)
    : [{ label: '比赛', to: '/contests' }]
  return [...parents, { label: r.title, to: `/${kind}s/${r.id}` }]
}
