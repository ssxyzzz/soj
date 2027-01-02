// 注入到独立源沙箱。仅传递主题、播放控制、步骤位置和已授权的音频片段，不传账号信息。
const policy = [
  "default-src 'none'", "base-uri 'none'", "form-action 'none'", "connect-src 'none'",
  "script-src 'unsafe-inline' data:", "style-src 'unsafe-inline' data:",
  'img-src data:', 'font-src data:', 'media-src data:', "frame-src 'none'", "worker-src 'none'",
].join('; ')

const bridge = `
(() => {
  let step
  const send = (action, id) => parent.postMessage({channel:'soj:lesson', action, id}, '*')
  const next = () => send('next')
  const prev = () => send('prev')
  const advance = () => { if (!step || step() !== true) next() }
  const control = id => document.getElementById(id)?.click()
  window.SOJ = {
    segmented, position: resume, next, prev, go: id => send('go', id), theme:'light',
    onStep(fn) { step = fn; send('steps', typeof fn === 'function') }
  }
  addEventListener('message', e => {
    if (e.source !== parent || e.data?.channel !== 'soj:player') return
    if (e.data.action === 'step') advance()
    if (narrated && ['play','previous','next'].includes(e.data.action)) control(e.data.action)
    if (e.data.action === 'theme') {
      window.SOJ.theme = e.data.theme
      document.documentElement.dataset.theme = e.data.theme
      dispatchEvent(new CustomEvent('soj:theme', {detail:e.data.theme}))
    }
  })
  addEventListener('keydown', e => {
    if (e.defaultPrevented || e.isComposing || e.ctrlKey || e.altKey || e.metaKey) return
    if (e.target.closest('input,textarea,select,[contenteditable]')) return
    if (e.key === ' ' && e.target.closest('button,a')) return
    const run = narrated ? {
      ArrowRight:()=>control('next'), ArrowLeft:()=>control('previous'), PageDown:()=>control('next'),
      PageUp:()=>control('previous'), ' ':()=>control('play'), Escape:()=>send('exit')
    }[e.key] : {ArrowRight:next,ArrowLeft:prev,PageDown:advance,PageUp:prev,' ':advance, Escape:()=>send('exit')}[e.key]
    if (run) { e.preventDefault(); if (!e.repeat) run() }
  })
  if (!narrated) return
  document.addEventListener('DOMContentLoaded', () => {
    const media = document.getElementById('sound')
    const seek = document.getElementById('seek')
    if (!media || !seek) return
    const style = document.createElement('style')
    style.textContent = layout
    document.head.append(style)
    if (segmented) return
    const ready = () => {
      if (resume > 0 && resume < media.duration && media.paused) {
        if (Number(document.querySelector('meta[name="soj-template-revision"]')?.content) >= 3) {
          dispatchEvent(new CustomEvent('soj:resume', {detail:resume}))
        } else {
          // 已经上传的独立课件支持原生进度条，用它同时恢复板书、字幕和音轨。
          seek.value = String(resume)
          seek.dispatchEvent(new Event('input'))
          seek.dispatchEvent(new Event('change'))
        }
      }
      const report = () => send('position', media.currentTime)
      for (const type of ['timeupdate','seeked','pause','ended']) media.addEventListener(type, report)
    }
    if (media.readyState >= 1) ready()
    else media.addEventListener('loadedmetadata', ready, {once:true})
  })
})()
`

// 让轨迹和代码区独立滚动，窄屏也能直接够到播放、重听和进度条。
const layout = `
  html body main {height:100dvh;min-height:0;overflow:hidden;gap:8px;padding-block:9px}
  main #scene {min-height:0;justify-content:flex-start}
  main #scene > * {flex:none}
  main #scene #layout {flex:1 1 auto;min-height:0;overflow:auto;align-content:stretch;scrollbar-width:thin}
  main #scene #layout > * {flex-shrink:0}
  main #scene .transport {position:static;background:var(--paper);border-top:1px solid var(--line)}
  main #scene .transport:before {display:none}
  main #scene .topicrow {flex-wrap:wrap}
  main #scene #source {
    font-size:clamp(16px,1.55vw,24px);line-height:1.4;white-space:pre;
    overflow:auto;overflow-wrap:normal;overscroll-behavior:contain;
  }
  main #scene #source .programLine {
    width:max-content;max-width:none;min-width:100%;min-height:1.4em;white-space:pre;
  }
  @media(max-width:740px) {
    main #scene #source {font-size:clamp(14px,3.85vw,16px)}
  }
  main #scene #quick {white-space:nowrap}
  main #scene #quick select {min-width:0}
  @media(max-width:740px),(max-aspect-ratio:1/1) {
    html body main {padding:8px 10px}
    main #scene .actions {grid-template-columns:repeat(4,minmax(0,1fr))}
    main #scene #speed {min-width:0;width:100%}
    main #scene #layout #source {max-height:36dvh}
    main #scene #layout #board {max-height:26dvh}
    main #scene .heading p {max-height:4.5em;overflow:auto}
  }
  @media(min-width:640px) and (min-aspect-ratio:1/1) {
    main #scene #layout {display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.08fr)}
    main #scene #layout #explain {display:grid}
    main #scene #layout .drawing {justify-content:center}
    main #scene #layout #board {max-height:32dvh}
    main #scene #layout #editor:not([hidden]) {height:100%;min-height:0}
    main #scene #layout #source {min-height:0;flex:1;max-height:none}
  }
  @media(max-width:639px),(max-aspect-ratio:1/1) {
    main #scene #layout:has(#editor:not([hidden])) {display:grid;grid-template-columns:minmax(0,1fr);grid-template-rows:auto minmax(8em,1fr)}
    main #scene #layout #editor:not([hidden]) {height:100%;min-height:0}
    main #scene #layout #source {min-height:0;max-height:none;flex:1}
    main #scene #layout:has(#editor:not([hidden])) #board {max-height:clamp(76px,15dvh,160px)}
    main #scene #layout .drawing {padding:.45em .58em}
    main #scene #layout #subtitle {padding:.32em .5em}
    main #scene #layout #focus {font-size:1.06em}
    main header {display:none}
    main #scene .heading h1 {font-size:1.17em}
  }
  @media(max-height:450px) {
    html body main {height:auto;min-height:100dvh;overflow:visible}
    main #scene #layout {flex:none;overflow:visible}
    main #scene .transport {position:sticky;bottom:0;z-index:2}
  }
`

export function frameDocument(html: string, resume?: number, segmented = false) {
  const narrated = resume !== undefined
  const config = `const segmented=${segmented},narrated=${narrated},resume=${Number.isFinite(resume) ? resume : 0},layout=${JSON.stringify(narrated ? layout : '')};`
  return `<!doctype html><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${segmented ? policy.replace('media-src data:', 'media-src blob:') : policy}"><meta name="referrer" content="no-referrer"><script>{${config}${bridge}}</script>${html}`
}
