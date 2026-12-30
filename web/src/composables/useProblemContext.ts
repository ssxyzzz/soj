import { computed, shallowRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { assignmentApi, classApi, contestApi, examApi, listApi, problemApi, raceApi } from '@/api'
import type { ClassRaceView, ContestDetail, ProblemDetail } from '@/types'
import { assignmentCrumbs, classCrumbs, listCrumbs, problemCrumbs, roundCrumbs, type CrumbItem } from '@/utils/crumbs'
import { listSearch, problemOrigin, problemPath, type ProblemOrigin, type ProblemPage } from '@/utils/study'

interface Parent {
  crumbs: CrumbItem[]
  peers?: number[]
  race?: ClassRaceView
}

// 普通练习与题单直接从题面响应取得路径。其他来源复用已有的、带权限检查的详情。
async function readParent(origin: ProblemOrigin | undefined, pid: number): Promise<Parent | undefined> {
  if (!origin || origin.kind === 'list') return
  if (origin.kind === 'pk') {
    const [cl, race] = await Promise.all([classApi.detail(origin.id), raceApi.byID(origin.raceId)])
    if (race.class_id !== cl.id || race.pid !== pid) return
    return { crumbs: [...classCrumbs(cl.id, cl.name), { label: '课堂 PK', to: `/classes/${cl.id}?tab=pk` }], race }
  }
  if (origin.kind === 'assignment') {
    const a = await assignmentApi.detail(origin.id)
    if (!a.problems.some(p => p.id === pid)) return
    return { crumbs: assignmentCrumbs(a), peers: a.problems.map(p => p.id) }
  }
  const r = await (origin.kind === 'exam' ? examApi : contestApi).detail(origin.id)
  if (r.problems?.some(p => p.id === pid)) return { crumbs: roundCrumbs(origin.kind, r), peers: r.problems.map(p => p.id) }
}

export function useProblemContext() {
  const route = useRoute()
  const router = useRouter()
  const origin = computed(() => problemOrigin(route.params))
  const parent = shallowRef<Parent>()
  const path = (pid: number, page?: ProblemPage) => problemPath(pid, origin.value, page, listSearch(route.query))

  function crumbs(p: ProblemDetail, page?: string): CrumbItem[] {
    const trail = parent.value
      ? [...parent.value.crumbs, { label: p.title, to: path(p.id) }]
      : problemCrumbs(p.id, page ? p.title : '')
    return page ? [...trail, { label: page }] : trail
  }

  // 切换来源时即使题号相同也必须重新确认归属。无效路径不能把普通题挂在任意作业下。
  async function read(pid: number, review?: { round: ContestDetail; problem: ProblemDetail }) {
    const current = route.path
    const source = origin.value
    if (review) {
      parent.value = { crumbs: roundCrumbs('exam', review.round), peers: review.round.problems?.map(p => p.id) }
      return review.problem
    }
    if (source?.kind === 'list') {
      const p = await listApi.problem(source.id, pid)
      if (route.path !== current) return
      if (!p.list || p.list.id !== source.id) {
        await router.replace('/lists')
        return
      }
      parent.value = { crumbs: listCrumbs(p.list.id, p.list.title, listSearch(route.query)) }
      return p
    }
    const [p, context] = await Promise.all([
      problemApi.detail(pid),
      readParent(source, pid).catch(() => undefined),
    ])
    if (route.path !== current) return
    if (source && !context) {
      await router.replace(problemPath(pid))
      return
    }
    parent.value = context
    return p
  }

  return { origin, parent, path, crumbs, read }
}
