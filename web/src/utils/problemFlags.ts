// 题目隐藏 / 标重复随建题 / 编辑表单保存（题目详情页不显示这两个状态）：保存成功后的
// toast 接一句「变了什么」，是用户确认状态已生效的回执——建题页与编辑页共用。
export interface ProblemFlags {
  hidden: boolean
  duplicate: boolean
}

/** 状态变化说明：只列与保存前不同的那一项，都没变返回空数组。 */
export function flagNotes(before: ProblemFlags, after: ProblemFlags): string[] {
  const notes: string[] = []
  if (after.hidden !== before.hidden) {
    notes.push(after.hidden ? '已隐藏，无权限的用户看不到本题' : '已取消隐藏')
  }
  if (after.duplicate !== before.duplicate) {
    notes.push(after.duplicate ? '已标重复，无权限的用户看不到本题' : '已取消重复标记')
  }
  return notes
}
