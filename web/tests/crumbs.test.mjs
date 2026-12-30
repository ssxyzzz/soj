import assert from 'node:assert/strict'
import test from 'node:test'
import { assignmentCrumbs, classCrumbs, listCrumbs, problemCrumbs, roundCrumbs } from '../src/utils/crumbs.ts'

test('作业和考试分属同一班级时，班级链接保留各自页签', () => {
  const work = { id: 12, title: '第一单元', class_id: 3, class_name: '基础班' }
  const paths = items => items.map(item => item.to)
  assert.deepEqual(paths(assignmentCrumbs(work)), ['/classes', '/classes/3', '/assignments/12'])
  assert.deepEqual(paths(roundCrumbs('exam', work)), ['/classes', '/classes/3?tab=exams', '/exams/12'])
  assert.deepEqual(paths(roundCrumbs('contest', work)), ['/contests', '/contests/12'])
  assert.deepEqual(classCrumbs(), [{ label: '班级', to: '/classes' }])
})

test('题单和题目链接只用编号，标题中的分隔符保留为文字', () => {
  assert.deepEqual(listCrumbs(9, 'A > B / C'), [
    { label: '题单', to: '/lists' },
    { label: 'A > B / C', to: '/lists/9' },
  ])
  assert.equal(problemCrumbs(12, 'A + B').at(-1).label, 'P12 · A + B')
  assert.equal(problemCrumbs(12).at(-1).to, '/problems/12')
})
