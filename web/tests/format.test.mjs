// 使用项目工具链的 Node 22.21+，在 web 目录运行 node --test tests/format.test.mjs。
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import init, { PositionEncoding, Workspace } from '@astral-sh/ruff-wasm-web'
import { format } from '@wasm-fmt/clang-format'
import { applyCppSpacing, cppStyle } from '../src/utils/cppFormat.ts'

function align(code, prefs = {}, filename = 'main.cpp') {
  return applyCppSpacing(code, format(code, filename, cppStyle(prefs)), prefs)
}

test('C/C++ 默认缩进、空格和换行', () => {
  const result = align('int f(int a,int b){if(a>b){a+=b;}return a;}', {}, 'main.c')
  assert.equal(result, 'int f(int a, int b)\n{\n    if (a > b)\n    {\n        a += b;\n    }\n    return a;\n}')
  assert.equal(align(result), result)
})

test('紧凑模式保留单目运算符、字符串、注释和宏', () => {
  const opts = { attachBrace: true, compactKeywords: true, compactOperators: true, compactCommas: true }
  const source = '#define ADD(x, y) ((x) + (y))\nint main(){int a=2,b=-1;if(!a){++a;}cout<<a- -b<<"x, y = 3"; // a + b\n}'
  const result = align(source, opts)
  for (const part of ['#define ADD(x, y) ((x) + (y))','main() {','int a=2,b=-1;', 'if(!a) {', '++a;', 'cout<<a- -b<<"x, y = 3";', '// a + b']) {
    assert.ok(result.includes(part), result)
  }
  assert.equal(align(result, opts), result)
})

test('四个空格与空行开关相互独立', () => {
  const source = 'int f(int a,int b){\nif(a<b){return b;}\n\n\nreturn a;\n}'
  assert.ok(align(source, { compactKeywords: true }).includes('if(a < b)'))
  assert.ok(align(source, { compactCommas: true }).includes('int a,int b'))
  assert.ok(align(source, { compactOperators: true }).includes('if (a<b)'))
  assert.ok(align(source, { keepBlankLines: true }).includes('\n\n\n    return a;'))
  assert.ok(!align(source).includes('\n\n\n'))
})

test('仅缩进保留行内写法、空行和括号位置', () => {
  const input = 'int main(){\nint a=0,b=1;\n\n\nif(a)\n{\nb++;\n}\n}'
  const result = align(input, { indentOnly: true, attachBrace: true })
  assert.equal(result, 'int main(){\n    int a=0,b=1;\n\n\n    if(a)\n    {\n        b++;\n    }\n}')
})

test('不完整结构和词法变化不写回', () => {
  assert.throws(() => align('int main(){'))
  assert.throws(() => applyCppSpacing('int x=2;', 'int x=3;', {}))
})

test('Ruff 保持 Python 块语义，非法缩进报错', async () => {
  await init({ module_or_path: readFileSync(new URL('../node_modules/@astral-sh/ruff-wasm-web/ruff_wasm_bg.wasm', import.meta.url)) })
  const workspace = Workspace.fromToml('preview = false', PositionEncoding.Utf16)
  try {
    const result = workspace.format('if True:\n    print( 1+ 2 )\nprint( 4 )')
    assert.equal(result, 'if True:\n    print(1 + 2)\nprint(4)\n')
    assert.equal(workspace.format(result), result)
    assert.throws(() => workspace.format('if True:\nprint(2)'))
  } finally {
    workspace.free()
  }
})
