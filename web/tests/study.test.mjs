import assert from 'node:assert/strict'
import test from 'node:test'
import {
  answerProgress, assignmentProblemRoute, compareRounds, countdown,
  listProblems, listSearch, problemOrigin, problemPath, scopedProblemPath, nextBoundary, roundBoundary, roundTimePercent, studySummary,
} from '../src/utils/study.ts'

test('题单按章节去重，保留首条引用，避免搜索结果和收藏状态脱节', () => {
  const row = { id: 5, title: '题名' }
  const result = listProblems([
    { problems: [row], sections: [{ problems: [{ id: 7 }, { id: 5 }] }] },
    { problems: [{ id: 3 }], sections: [] },
  ])
  assert.deepEqual(result.map(p => p.id), [5, 7, 3])
  assert.equal(result[0], row)
  assert.equal(studySummary('**练习** [说明](local)\n  # 标题'), '练习 说明 标题')
})

test('作业及场次内跳题保留所属上下文', () => {
  assert.equal(assignmentProblemRoute(6, { id: 23 }), '/assignments/6/problems/23')
  assert.equal(assignmentProblemRoute(6, { id: 23, exam_id: 7 }), '/exams/7/problems/23')
  assert.equal(assignmentProblemRoute(6, { id: 23, contest_id: 3 }), '/contests/3/problems/23')
})

test('提交数、满分题数和总分分别汇总，空行不算提交', () => {
  const rows = [{ submitted: true, status: 'Accepted', my_score: 100 },
    { status: 'Wrong Answer', my_score: 60 }, { submitted: true }, {}, {}]
  assert.deepEqual(answerProgress(rows), { submitted: 3, total: 5, result: { solved: 1, score: 160, maximum: 500 } })
  assert.deepEqual(answerProgress([{ score: 40, submitted: true, my_score: 40 }]).result, { solved: 1, score: 40, maximum: 40 })
  assert.equal(answerProgress([]).total, 0)
})

test('隐藏期间只读提交标记，不从旧分数反推对错', () => {
  const rows = [{ status: 'Accepted', my_score: 100 }, { submitted: true, my_score: 20 }]
  assert.deepEqual(answerProgress(rows, true), { submitted: 1, total: 2, result: null })
  assert.equal(answerProgress([...rows, { result_hidden: true }]).result, null)
})

test('考试、比赛同态排序与最近切换时刻', () => {
  const at = n => new Date(n * 1000).toISOString()
  const item = (status, start, end) => ({ status, start: at(start), end: at(end) })
  const rounds = [
    item('ended', 1, 5), item('scheduled', 35, 36), item('running', 4, 26),
    item('scheduled', 31, 40), item('ended', 2, 9), item('running', 8, 21),
  ]
  assert.deepEqual([...rounds].sort(compareRounds).map(r => r.end), [21, 26, 40, 36, 9, 5].map(at))
  assert.equal(nextBoundary(rounds), 21000)
  assert.equal(roundTimePercent(rounds[2], 15000), 50)
  assert.equal(roundTimePercent(rounds[2], 0), 0)
  assert.equal(roundTimePercent(rounds[2], 30000), 100)
  assert.equal(roundBoundary({ ...rounds[0], hidden_until: at(50) }), 50000)
  assert.equal(roundBoundary({ ...rounds[0], published: true }), Infinity)
  assert.equal(roundBoundary(rounds[0]), 5000)
  assert.equal(countdown(-2), '00:00:00')
  assert.equal(countdown(86400001), '1 天 00:00:01')
})

test('同一题从不同来源进入时，题面和子页不丢层级', () => {
  for (const [params, prefix] of [
    [{}, ''], [{ lid: '7' }, '/lists/7'], [{ aid: '4' }, '/assignments/4'],
    [{ examId: '3' }, '/exams/3'], [{ contestId: '8' }, '/contests/8'],
    [{ classId: '5', raceId: '2' }, '/classes/5/pk/2'],
  ]) {
    const origin = problemOrigin(params)
    assert.equal(problemPath(1234, origin), prefix + '/problems/1234')
    assert.equal(problemPath(1234, origin, 'solution'), prefix + '/problems/1234/solution')
    assert.equal(problemPath(1234, origin, 'edit'), prefix + '/problems/1234/edit')
  }
})

test('题单检索词和页码可往返，不传播任意参数', () => {
  const query = listSearch({ kw: 'A+B & C', page: 2, title: '外部标题', redirect: 'bad' })
  assert.equal(query, '?kw=A%2BB+%26+C&page=2')
  assert.equal(listSearch({ kw: '  ', page: 8 }), '')
  assert.equal(listSearch({ kw: 'P1', page: -1 }), '?kw=P1')
  assert.equal(problemPath(4, { kind: 'list', id: 2 }, 'challenge', query), '/lists/2/problems/4/challenge' + query)
  assert.equal(problemPath(4, undefined, 'solution', query), '/problems/4/solution')
})

test('成绩表及查重入口按所属场次跳转，题目被比赛覆盖时优先比赛', () => {
  assert.equal(scopedProblemPath({ id: 8, exam_id: 2, contest_id: 5 }), '/contests/5/problems/8')
  assert.equal(scopedProblemPath({ id: 8, contest_id: 5 }, { kind: 'exam', id: 2 }), '/contests/5/problems/8')
  assert.equal(scopedProblemPath({ id: 8, exam_id: 2 }), '/exams/2/problems/8')
  assert.equal(scopedProblemPath({ id: 8 }), '/problems/8')
})
