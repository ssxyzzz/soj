import init, { format } from '@wasm-fmt/clang-format/vite'
import { applyCppSpacing, cppStyle } from '../utils/cppFormat'
import type { CodeFormat } from '../types'

self.onmessage = async (event: MessageEvent<{ source: string; lang: string; prefs: CodeFormat }>) => {
  const { source, lang, prefs } = event.data
  try {
    await init()
    const formatted = format(source, lang === 'c' ? 'main.c' : 'main.cpp', cppStyle(prefs))
    self.postMessage({ code: applyCppSpacing(source, formatted, prefs) })
  } catch (error) {
    self.postMessage({ error: error instanceof Error ? error.message : '无法格式化 C/C++ 代码' })
  }
}
