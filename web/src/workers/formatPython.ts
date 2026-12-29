import init, { PositionEncoding, Workspace } from '@astral-sh/ruff-wasm-web'
import wasm from '@astral-sh/ruff-wasm-web/ruff_wasm_bg.wasm?url'

self.onmessage = async (event: MessageEvent<{ source: string }>) => {
  let workspace: Workspace | undefined
  try {
    await init({ module_or_path: wasm })
    workspace = Workspace.fromToml('preview = false', PositionEncoding.Utf16)
    const code = workspace.format(event.data.source)
    self.postMessage({ code })
  } catch (error) {
    self.postMessage({ error: error instanceof Error ? error.message : '无法格式化 Python 代码' })
  } finally {
    workspace?.free()
  }
}
