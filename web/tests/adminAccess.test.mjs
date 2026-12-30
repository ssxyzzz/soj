import assert from 'node:assert/strict'
import test from 'node:test'
import { adminNavigation, adminTarget } from '../src/utils/adminAccess.ts'

const keys = groups => groups.flatMap(g => g.items.map(i => i.key))
const nav = (...permissions) => adminNavigation('custom', permissions)

test('后台入口仅由可见模块决定，编辑和推荐不开放后台', () => {
  for (const perms of [[], ['discussion.edit.others'], ['discussion.promote'], ['user.username.edit'], ['discussion.create', 'discussion.rate_exempt']]) {
    assert.deepEqual(nav(...perms), [])
    assert.equal(adminTarget(nav(...perms), 'users', false).section, undefined)
  }
  assert.deepEqual(adminNavigation('admin', []), [])
  assert.equal(keys(adminNavigation('root', [])).length, 11)
})

test('各权限单独授权只显示对应模块，越权深链退回首项', () => {
  const cases = {
    'discussion.manage': ['discuss'], 'problem.edit.all': ['problems'],
    'admin.user.manage': ['users'], 'notify.broadcast': ['notice'],
    'admin.settings': ['notice', 'settings'], 'backup.keys': ['backup'], 'backup.run': ['backup'],
  }
  for (const [perm, sections] of Object.entries(cases)) {
    const groups = nav(perm)
    assert.deepEqual(keys(groups), sections)
    for (const raw of [undefined, 'unknown', 'security', 'roles', 'shop']) {
      assert.equal(adminTarget(groups, raw, false).section, sections[0])
    }
  }
})

test('后台按导航顺序选首项，保留合法深链和授权范围内的题库子页', () => {
  const groups = nav('backup.keys', 'discussion.manage', 'admin.user.manage', 'backup.run')
  assert.deepEqual(keys(groups), ['users', 'discuss', 'backup'])
  assert.deepEqual(groups.map(g => g.title), ['人员', '内容', '系统'])
  assert.equal(adminTarget(groups, null, false).section, 'users')
  assert.equal(adminTarget(groups, ['backup'], false).section, 'backup')
  const onlyScan = nav('problem.edit.all')
  for (const raw of ['tidy', 'tags', 'meta', 'sources', 'seed', 'duplicates', 'problems']) {
    assert.equal(adminTarget(onlyScan, raw, false).tab, 'duplicates')
  }
  assert.equal(adminTarget(adminNavigation('root', []), 'sources', true).tab, 'tags')
})

test('公告和备份分区只持有子功能时，菜单名称与可用功能一致', () => {
  const labels = groups => groups.flatMap(g => g.items.map(i => i.label))
  assert.deepEqual(labels(nav('notify.broadcast', 'backup.keys')), ['全站通知广播', '备份密钥管理'])
  assert.deepEqual(labels(nav('admin.settings', 'backup.run')), ['公告发布', '系统设置', '数据备份'])
})
