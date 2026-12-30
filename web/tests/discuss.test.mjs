import assert from 'node:assert/strict'
import test from 'node:test'
import { topicActions } from '../src/components/discuss/discussMeta.ts'
import { discussCrumbs } from '../src/utils/crumbs.ts'

test('作者和版主管理同一话题时，修改正文与管理权限分别判断', () => {
  const topic = { uid: 7, scope: 'global', can_edit: true }
  assert.deepEqual(topicActions(topic, 7, true), {
    edit: true, promote: false, remove: true, moderate: false, publish: false, allowed: true,
  })
  assert.deepEqual(topicActions({ ...topic, can_edit: false, can_manage: true }, 8, true), {
    edit: false, promote: false, remove: true, moderate: true, publish: false, allowed: true,
  })
  assert.equal(topicActions({ ...topic, can_edit: false }, 8, true).allowed, false)
  assert.equal(topicActions(topic, 7, false).edit, false)
  assert.equal(topicActions({ ...topic, reply_blocked: '讨论区已锁定' }, 7, true).edit, false)
  assert.equal(topicActions({ ...topic, can_manage: true, deleted: true }, 7, true).allowed, false)
})

test('仅获他人主帖编辑权的角色可以进入编辑页，不获得其他操作', () => {
  const t = { uid: 7, scope: 'global', can_edit: true }
  assert.deepEqual(topicActions(t, 8, false), {
    edit: true, promote: false, remove: false, moderate: false, publish: false, allowed: true,
  })
  assert.equal(topicActions({ ...t, deleted: true }, 8, true).allowed, false)
  assert.equal(topicActions({ ...t, reply_blocked: '讨论区已锁定' }, 8, true).edit, false)
})

test('仅能公开私密提问的组织者可以进入编辑页，公开后不再有管理入口', () => {
  const topic = { uid: 1, scope: 'contest', private: true, is_organizer: true }
  assert.deepEqual(topicActions(topic, 2, false), {
    edit: false, promote: false, remove: false, moderate: false, publish: true, allowed: true,
  })
  assert.equal(topicActions({ ...topic, private: false }, 2, false).allowed, false)
  assert.equal(topicActions({ ...topic, is_organizer: false }, 2, true).allowed, false)
})

test('推荐讨论可单独授权，不能删除、锁帖、公开比赛提问或编辑原文', () => {
  const t = { uid: 1, scope: 'global', can_promote: true }
  assert.deepEqual(topicActions(t, 2, false), {
    edit: false, promote: true, remove: false, moderate: false, publish: false, allowed: true,
  })
  assert.equal(topicActions({ ...t, deleted: true }, 2, false).allowed, false)
  assert.equal(topicActions({ ...t, can_manage: true }, 2, false).moderate, true)
})

test('独立发帖和编辑页使用同一套讨论来源导航', () => {
  const links = items => items.filter(item => item.to).map(item => item.to)
  assert.deepEqual(links(discussCrumbs('global', 0)), ['/discuss'])
  assert.deepEqual(links(discussCrumbs('problem', 123)), ['/problems', '/problems/123'])
  assert.deepEqual(links(discussCrumbs('contest', 5, '比赛 / 一')), ['/contests', '/contests/5'])
})
