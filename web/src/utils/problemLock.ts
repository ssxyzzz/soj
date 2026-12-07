// 赛事锁题指引（v0.7.3 优先级模型）：题目被未发布的比赛 / 考试收录时，题库侧各页
// （题目详情 / 文字题解）一律让位赛事做题页——覆盖赛前 / 赛中 / 赛后未发布全程。
// 锁信息两个来源：详情 200 响应体（running / 特权视角）与隐藏期 404 的 failData。
export interface ProblemLockInfo {
  locked?: boolean
  lock_kind?: string
  contest_id?: number
  exam_id?: number
}

/** 该题应让位的赛事做题页路径；未锁返回空串。 */
export function roundProblemRoute(pid: number | string, p: ProblemLockInfo | undefined): string {
  if (!p?.locked) return ''
  return p.lock_kind === 'exam' && p.exam_id
    ? `/exams/${p.exam_id}/problems/${pid}`
    : `/contests/${p.contest_id}/problems/${pid}`
}
