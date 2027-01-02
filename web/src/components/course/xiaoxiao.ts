// Only the top-level SOJ player owns the speech queue. The sandbox can choose a
// step, but cannot send its own text, a voice URI or an arbitrary speech request.
export interface SpeechScript { lines: string[]; speed: number }

export function speechScript(html: string, count: number): SpeechScript | undefined {
  if (!html.includes('data-soj-speech="1"')) return
  const tag = '<script type="application/json" id="trace">'
  const start = html.indexOf(tag)
  const end = html.indexOf('</script>', start + tag.length)
  if (start < 0 || end < 0 || end - start > 2 << 20) return
  try {
    const { steps, speed } = JSON.parse(html.slice(start + tag.length, end))
    if (!Array.isArray(steps) || steps.length !== count || count > 240 ||
        !Number.isFinite(speed) || speed < 0.7 || speed > 1.4) return
    const lines = steps.map(s => typeof s?.say === 'string' ? s.say.trim() : '')
    if (lines.some(s => !s || [...s].length > 120 || s.includes('\0'))) return
    return { lines, speed }
  } catch { return }
}

export function findXiaoxiao(voices: SpeechSynthesisVoice[]) {
  const candidates = voices.filter(v =>
    /^zh(?:[-_](?:cn|hans)(?:[-_]cn)?)?$/i.test(v.lang) &&
    /microsoft|微软/i.test(v.name) && (/\bXiaoxiao\b/i.test(v.name) || v.name.includes('晓晓')) &&
    !/multilingual|多语/i.test(v.name),
  )
  return candidates.find(v => /online|在线/i.test(v.name)) ?? candidates[0]
}

// Resume near the requested position. The Web Speech API has no audio seek.
// Do not split surrogate pairs, decimals or individual English words.
export function speechTail(text: string, fraction: number) {
  if (!Number.isFinite(fraction) || fraction <= 0) return text
  const chars = [...text]
  let pos = Math.min(chars.length - 1, Math.floor(chars.length * fraction))
  while (pos > 0 && /[\s，。？！、；,.!?;:：]/.test(chars[pos])) pos--
  while (pos > 0 && /[a-z0-9.]/i.test(chars[pos]) && /[a-z0-9.]/i.test(chars[pos - 1])) pos--
  return chars.slice(pos).join('')
}

type Signals = { start: () => void; end: () => void; fail: () => void }

export function createSpeaker(synth: SpeechSynthesis, create = (line: string) => new SpeechSynthesisUtterance(line)) {
  let current: SpeechSynthesisUtterance | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let started = false
  let paused = false
  let failure: (() => void) | undefined
  function clear(cancel: boolean) {
    if (!current) return
    clearTimeout(timer)
    current.onstart = current.onend = current.onerror = null
    current = undefined
    failure = undefined
    started = false
    const resume = paused
    paused = false
    if (cancel) {
      try {
        synth.cancel()
        if (resume && synth.paused) synth.resume()
      } catch { /* already disconnected */ }
    }
  }
  function arm() {
    clearTimeout(timer)
    const u = current
    if (u && failure) timer = setTimeout(failure, started ? 12000 + Math.ceil(650 * u.text.length / u.rate) : 7500)
  }
  function speak(line: string, voice: SpeechSynthesisVoice, speed: number, events: Signals) {
    clear(true)
    try {
      const u = create(line)
      current = u
      u.voice = voice
      u.lang = voice.lang
      u.rate = Math.max(0.5, Math.min(2.8, speed))
      failure = () => {
        if (current !== u) return
        clear(true)
        events.fail()
      }
      u.onerror = failure
      u.onstart = () => {
        if (current !== u || started) return
        started = true
        arm()
        events.start()
      }
      u.onend = () => {
        if (current !== u) return
        if (!started) return failure?.()
        clear(false)
        events.end()
      }
      arm()
      synth.speak(u)
    } catch {
      clear(true)
      events.fail()
    }
  }
  function pause() {
    if (!current || !started || paused) return
    paused = true
    clearTimeout(timer)
    try { synth.pause() } catch { failure?.() }
  }
  function resume() {
    if (!current || !paused) return
    paused = false
    arm()
    try { synth.resume() } catch { failure?.() }
  }
  return { speak, pause, resume, cancel: () => clear(true) }
}
