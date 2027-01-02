// One persistent offline synthesizer. Only the Go worker writes to this pipe.
// Upstream binaries: kevinzhow/mili-tts v0.3.7 (Apache-2.0, see licenses/).
import { readFileSync } from 'node:fs'
import { createInterface } from 'node:readline'
import { execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { initSync, Mili, reserve, wasm_memory } from './assets/glue.mjs'

const read = name => readFileSync(new URL('./assets/' + name, import.meta.url))
function copy(name) {
  const bytes = read(name)
  const at = reserve(bytes.length)
  new Uint8Array(wasm_memory().buffer, at, bytes.length).set(bytes)
}
initSync({module: read('mili.wasm')})
const model = new Mili()
model.load_yomi(read('yomi'))
copy('trunk')
model.load_trunk()
copy('suqing')
const suqing = model.load_adapter()
model.set_user_dict_zh(read('../pronunciation.txt').toString())
const sr = model.sample_rate()

function synth({voice, text, speed}) {
  if (voice !== 'suqing' || typeof text !== 'string' || text.length > 320 || !(speed >= .7 && speed <= 1.4))
    throw Error('invalid speech request')
  const parts = []
  let size = 0
  const gap = Math.round(.16 * sr)
  for (const {symbols, tones, default_speed = 1} of JSON.parse(model.read(text))) {
    if (!symbols.length) continue
    const clip = model.speak(symbols, Uint8Array.from(tones), suqing, speed * default_speed, 0, 0)
    try {
      const data = clip.audio()
      if (data.length) {
        size += (parts.length ? gap : 0) + data.length
        if (size > 60 * sr) throw Error('step too long')
        parts.push(data)
      }
    } finally { clip.free() }
  }
  if (size < sr / 25) throw Error('empty speech')
  const pcm = Buffer.alloc(size * 2)
  let i = 0
  for (const samples of parts) {
    if (i) i += gap * 2
    for (const x of samples) {
      if (!Number.isFinite(x)) throw Error('invalid sample')
      pcm.writeInt16LE(Math.round(Math.min(1, Math.max(-1, x)) * 32767), i)
      i += 2
    }
  }
  return execFileSync('opusenc', ['--quiet', '--raw', '--raw-rate', String(sr), '--raw-chan', '1',
    '--bitrate', '32', '--hard-cbr', '--comp', '5', '--padding', '0', '-', '-'],
    {input: pcm, timeout: 5000, maxBuffer: 262144, killSignal: 'SIGKILL'})
}

// A zero-length response rejects this step without logging the private lesson text.
for await (const line of createInterface({input: process.stdin, crlfDelay: Infinity})) {
  let audio
  try { audio = synth(JSON.parse(line)) }
  catch { audio = Buffer.alloc(0) }
  const len = Buffer.alloc(4)
  len.writeUInt32BE(audio.length)
  if (!process.stdout.write(Buffer.concat([len, audio]))) await once(process.stdout, 'drain')
}
