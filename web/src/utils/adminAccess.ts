// 顺序即后台导航与默认落点顺序。没有可下放权限位的模块仅 root 可用。
const modules = [
  { group: '人员', key: 'users', label: '用户管理', permissions: ['admin.user.manage'] },
  { group: '人员', key: 'roles', label: '角色与权限', permissions: [] },
  { group: '内容', key: 'problems', label: '题库维护', permissions: ['problem.edit.all'] },
  { group: '内容', key: 'notice', label: '公告发布', permissions: ['admin.settings', 'notify.broadcast'] },
  { group: '内容', key: 'discuss', label: '讨论区管理', permissions: ['discussion.manage'], badge: 'reports' },
  { group: '运营', key: 'shop', label: '兑换商店', permissions: [], badge: 'orders' },
  { group: '运营', key: 'ai', label: 'AI 助教', permissions: [] },
  { group: '系统', key: 'levels', label: '等级与分档', permissions: [] },
  { group: '系统', key: 'settings', label: '系统设置', permissions: ['admin.settings'] },
  { group: '系统', key: 'backup', label: '数据备份', permissions: ['backup.run', 'backup.keys'] },
  { group: '系统', key: 'security', label: '安全日志', permissions: [] },
] as const

export type AdminSection = typeof modules[number]['key']
export type BadgeKind = 'reports' | 'orders'
interface AdminGroup {
  title: string
  items: { key: AdminSection; label: string; badge?: BadgeKind }[]
}

export function adminNavigation(role: string, perms: readonly string[]) {
  const groups: AdminGroup[] = []
  for (const item of modules) {
    if (role !== 'root' && !item.permissions.some(p => perms.includes(p))) continue
    let group = groups.at(-1)
    if (group?.title !== item.group) {
      group = { title: item.group, items: [] }
      groups.push(group)
    }
    let label: string = item.label
    if (role !== 'root' && item.key === 'notice' && !perms.includes('admin.settings')) label = '全站通知广播'
    if (role !== 'root' && item.key === 'backup' && !perms.includes('backup.run')) label = '备份密钥管理'
    group.items.push({ ...item, label })
  }
  return groups
}

const problemTabs = ['tidy', 'tags', 'meta', 'duplicates', 'seed'] as const
export type ProblemTab = typeof problemTabs[number]

export function adminTarget(groups: AdminGroup[], section: unknown, root: boolean) {
  const raw = Array.isArray(section) ? section[0] : section
  const requested = problemTabs.find(t => t === (raw === 'sources' ? 'tags' : raw))
  const key = requested ? 'problems' : raw
  const visible = groups.flatMap(g => g.items)
  const active = visible.find(item => item.key === key) ?? visible[0]
  const tab: ProblemTab = root ? requested ?? 'tidy' : 'duplicates'
  const canonical = active?.key === 'problems' && requested ? tab : active?.key
  return { section: active?.key, tab, canonical }
}
