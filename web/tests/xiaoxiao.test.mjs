import assert from 'node:assert/strict'
import test from 'node:test'
import { createSpeaker, findXiaoxiao, speechScript, speechTail } from '../src/components/course/xiaoxiao.ts'

const voice = { name: 'Microsoft Xiaoxiao Online (Natural) - Chinese (Mainland)', lang: 'zh-CN' }

test('检测真正的微软晓晓，排除无关音色和未加载的列表', () => {
  assert.equal(findXiaoxiao([]), undefined)
  assert.equal(findXiaoxiao([{ ...voice, name: 'Microsoft Huihui' }, { ...voice, name: 'Xiaoxiao' }]), undefined)
  assert.equal(findXiaoxiao([{ ...voice, name: '微软 晓晓' }, voice]), voice)
  assert.equal(findXiaoxiao([{ ...voice, lang: 'en-US' }]), undefined)
})

test('从当前课件读取逐步 say，不接收消息中的文本', () => {
  const html = '<audio data-soj-speech="1"></audio><script type="application/json" id="trace">{"speed":1,"steps":[{"caption":"d[u]","say":"d u"}]}</script>'
  assert.deepEqual(speechScript(html, 1), { lines: ['d u'], speed: 1 })
  assert.equal(speechScript(html, 2), undefined)
  assert.equal(speechScript(html.replace('d u', ''), 1), undefined)
  assert.equal(speechScript(html.replace('d u', '字'.repeat(121)), 1), undefined)
  assert.equal(speechScript(html.replace('data-soj-speech', 'other'), 1), undefined)
  assert.equal(speechTail('计算 Dijkstra 距离', 0.5), 'Dijkstra 距离')
  assert.equal(speechTail('a b', 0), 'a b')
})

function setup() {
  const events = []
  const synth = {
    cancel() { events.push('cancel') },
    pause() { events.push('pause') },
    resume() { events.push('resume') },
    speak(u) { this.u = u },
  }
  const callbacks = {
    start: () => events.push('start'),
    end: () => events.push('end'),
    fail: () => events.push('fail'),
  }
  const service = createSpeaker(synth, text => ({ text }))
  const speak = () => service.speak('i 加加', voice, 1.5, callbacks)
  return { events, synth, service, speak }
}

test('按音色和倍速朗读，暂停和继续后只推进一次', () => {
  const { events, synth, service, speak } = setup()
  speak()
  assert.equal(synth.u.voice, voice)
  assert.equal(synth.u.text, 'i 加加')
  assert.equal(synth.u.rate, 1.5)
  synth.u.onstart()
  service.pause()
  service.resume()
  synth.u.onend()
  assert.deepEqual(events, ['start', 'pause', 'resume', 'end'])
})

test('换步、取消和晚到的回调不会推进新步骤', () => {
  const { events, synth, service, speak } = setup()
  speak()
  synth.u.onstart()
  const old = [synth.u.onend, synth.u.onerror]
  speak()
  old.forEach(fn => fn())
  service.cancel()
  assert.deepEqual(events, ['start', 'cancel', 'cancel'])
})

test('网络异常、无开始事件、同步异常均触发回退', () => {
  const { events, synth, speak } = setup()
  speak()
  synth.u.onerror()
  speak()
  synth.u.onend()
  synth.speak = () => { throw Error() }
  speak()
  assert.deepEqual(events, ['cancel', 'fail', 'cancel', 'fail', 'cancel', 'fail'])
})

test('启动超时回退，主动暂停时不误报超时', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { events, synth, service, speak } = setup()
  speak()
  t.mock.timers.tick(8000)
  assert.deepEqual(events, ['cancel', 'fail'])
  speak()
  synth.u.onstart()
  service.pause()
  t.mock.timers.tick(180000)
  assert.deepEqual(events.slice(-2), ['start', 'pause'])
  service.resume()
  t.mock.timers.tick(180000)
  assert.deepEqual(events.slice(-2), ['cancel', 'fail'])
})
