export function draftPrefix(uid: number) {
  return `soj:code:v1:${uid}:`
}

export function clearCodeDrafts(uid: number) {
  if (!uid) return
  try {
    const prefix = draftPrefix(uid)
    for (let i = sessionStorage.length - 1; i >= 0; i--) {
      const key = sessionStorage.key(i)
      if (key?.startsWith(prefix)) sessionStorage.removeItem(key)
    }
  } catch {
    // 浏览器禁用存储时，退出登录仍须完成。
  }
}
