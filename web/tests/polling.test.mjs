import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope } from 'vue'
import { usePolling } from '../src/composables/usePolling.ts'

test('场次时钟在隐藏页暂停，返回后立即补时并继续计时，离开后停止', async t => {
  const page = new EventTarget()
  const scope = effectScope()
  globalThis.document = page
  t.mock.timers.enable({ apis: ['setTimeout'] })
  t.after(() => {
    scope.stop()
    delete globalThis.document
  })

  let ticks = 0
  scope.run(() => usePolling(() => { ticks++ }, 1000).restart())
  page.hidden = true
  t.mock.timers.tick(5000)
  assert.equal(ticks, 0)
  page.hidden = false
  page.dispatchEvent(new Event('visibilitychange'))
  await Promise.resolve()
  assert.equal(ticks, 1)
  t.mock.timers.tick(1000)
  await Promise.resolve()
  assert.equal(ticks, 2)

  scope.stop()
  t.mock.timers.tick(1000)
  page.dispatchEvent(new Event('visibilitychange'))
  assert.equal(ticks, 2)
})
