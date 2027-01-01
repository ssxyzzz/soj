import type { StarProgress, TagNode } from '@/types'

// 行星材质跟随学科，改名或新增的分类按树顺序分配材质。
const fields = ['基础语法', '基础算法', '搜索', '数据结构', '图论', '动态规划', '数学', '计算几何', '字符串', '杂项']
const hues = ['#48edaa', '#ff9d49', '#ffc551', '#50ebff', '#479aff', '#c48aff', '#ffcc78', '#96dbff', '#ff85be', '#ceab97']
export const stages = ['未探索', '初识', '点亮', '熟练', '掌握']
export const gleams = ['#90a2c4', '#b7dafa', '#57baff', '#91e8ff', '#ffcf66']

export interface StarNode {
  id: number
  name: string
  path: number[]
  children: StarNode[]
  field: number
  hue: string
  image: string
  total: number
  solved: number
  lit: number
  mastered: number
  leaves: number
  stage: number
  pct: number
}

export function buildStars(tree: TagNode[], progress: StarProgress[]) {
  const counts = new Map(progress.map(p => [p.tag_id, p]))
  const nodes = new Map<number, StarNode>()

  function visit(tag: TagNode, path: number[], field: number): StarNode {
    const { solved = 0, total = 0, lit = false } = counts.get(tag.id) ?? {}
    const children = (tag.children ?? []).map((child, i) => {
      const skin = fields.indexOf(child.name)
      return visit(child, [...path, tag.id], tag.id ? field : skin < 0 ? i % fields.length : skin)
    })
    const stage = solved >= 10 ? 4 : solved >= 6 ? 3 : lit ? 2 : solved ? 1 : 0
    const branch = children.length > 0
    const sum = (key: 'lit' | 'mastered' | 'leaves') => children.reduce((n, c) => n + c[key], 0)
    const leaves = branch ? sum('leaves') : 1
    // 同一道题可能同时标注父级和多个子级，父级进度按末级知识点等权计算。
    // 子树保留未舍入的百分比，只在显示时取整。
    const pct = branch ? children.reduce((n, c) => n + c.pct * c.leaves, 0) / leaves
      : total ? Math.min(1, solved / Math.min(total, 10)) * 100 : 0
    const node = {
      id: tag.id, name: tag.name, path, children, field, total, solved, leaves, stage, pct,
      hue: field < 0 ? '#18b5ff' : hues[field],
      image: path.length <= 1 ? new URL(`./art/star-${field < 0 ? 10 : field}.svg`, import.meta.url).href : '',
      lit: branch ? sum('lit') : Number(lit),
      mastered: branch ? sum('mastered') : Number(stage === 4),
    }
    nodes.set(tag.id, node)
    return node
  }

  const root = visit({ id: 0, name: '知识星图', children: tree }, [], -1)
  return { root, nodes }
}

export function percent(n: StarNode) {
  return n.pct >= 100 ? 100 : n.pct <= 0 ? 0 : Math.min(99, Math.max(1, Math.round(n.pct)))
}

export interface Spot {
  node: StarNode
  x: number
  y: number
  size: number
  label: number
}

const tau = 2 * Math.PI
export const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n))

export function constellation(parent: StarNode, children: StarNode[], w: number, h: number) {
  const small = w < 596
  const landscape = w >= 500 && h < 380
  const portrait = !landscape && (small || w / h < .93)
  const cx = w / 2
  const cy = h / 2 - (small ? 13 : 16)
  const scale = clamp(Math.min(w / 795, h / 514), .48, 1.16)
  const rings: { rx: number; ry: number }[] = []
  const spots: Spot[] = []
  const home = !parent.id
  const add = (node: StarNode, x: number, y: number, size: number, label: number) =>
    spots.push({ node, x, y, size: Math.round(size), label })

  if (home && children.length === 10) {
    // 十个主星分内外两轨，竖屏将最长的两条轴转向上下。
    const rx = landscape ? w * .41 : portrait ? w * .38 : Math.min(w * .414, h * 1.04)
    const ry = landscape ? Math.max(55, (h - 101) / 1.54) : Math.max(72, portrait ? (h - 115) / 2 : (h - 50 - 94 * scale) / 1.785)
    const innerX = rx * (portrait ? .58 : .536)
    const innerY = portrait ? .505 * ry : Math.min(ry * .81, Math.max(ry * .718, 101 * scale + 50))
    const outer = landscape ? [[4, -130], [8, -50], [7, 0], [5, 50], [6, 130], [9, 180]]
      : portrait ? [[5, -90], [7, -29], [9, 30], [8, 90], [6, 151], [4, 210]]
      : [[4, -124], [8, -61], [7, -3], [5, 56], [6, 121], [9, 177]]
    const inner = landscape ? [-120, 60, 120, -60] : portrait ? [-89, 91, 180, 0] : [-99, 81, 172, -12]
    rings.push({ rx, ry }, { rx: innerX, ry: innerY })
    const place = (i: number, deg: number, x: number, y: number) => {
      const n = children[i]
      const band = n.pct === 100 ? 5 : n.pct ? 1 + Math.floor(n.pct / 25) : 0
      const size = (56 + band * 8) * (landscape ? Math.min(.58, scale) : small ? clamp(w / 575, .54, .76) : scale)
      const a = deg * Math.PI / 180
      const px = cx + x * Math.cos(a)
      add(n, px, cy + y * Math.sin(a), portrait ? Math.min(size, Math.max(41, innerY - 46)) : size,
        Math.min(small ? 78 : 134, Math.max(55, n.name.length * (small ? 12 : 14) + 4), 2 * Math.min(px, w - px) - 2))
    }
    for (const [i, angle] of outer) place(i, angle, rx, ry)
    inner.forEach((a, i) => place(i, a, innerX, innerY))
    add(parent, cx, cy, Math.min(108 * scale, portrait ? Math.max(44, innerY * .64) : w * .17), 0)
  } else {
    // 任意分支按可用空间排轨道，在相邻角度和半径中选择不遮挡文字的位置。
    const count = children.length
    const sizes = count <= 8 ? [count] : count <= 20 ? [Math.round(count * .37), count - Math.round(count * .37)]
      : [6, Math.round((count - 6) * .42), count - 6 - Math.round((count - 6) * .42)]
    const side = small ? Math.min(37, w * .098) : 40 * clamp(scale, .81, 1.15)
    const core = home || parent.path.length === 1 ? Math.min(98, 95 * scale, h * .23) : 64 * clamp(scale, .8, 1.15)
    const boxes: { left: number; right: number; top: number; bottom: number }[] = []
    function place(node: StarNode, size: number, rx: number, ry: number, angle: number, step: number) {
      const font = small ? 12 : 13
      const length = Array.from(node.name).reduce((acc, c) => acc + font * (c.charCodeAt(0) > 255 ? 1 : .62), 0)
      const label = clamp(Math.ceil(length + 6), 44, small ? Math.min(78, w * .23) : Math.min(128, w * .18))
      const half = Math.max(size, label) / 2 + 2
      const above = Math.max(22, size / 2) + 4
      const lines = Math.min(2, Math.ceil(Math.max(length, node.name.length * font) / label))
      const below = size / 2 + 22 + lines * font * 1.35 + (node.image ? 8 : 0)
      let best = { loss: Infinity, x: cx, y: cy, left: 0, right: 0, top: 0, bottom: 0 }
      for (let k = 0; k < 17; k++) {
        const offset = Math.ceil(k / 2) * (k % 2 ? 1 : -1) * step
        for (const dr of [0, 10, -10, 20, -20, 32, -32, 45, -45]) {
          const x = cx + (rx + dr) * Math.cos(angle + offset)
          const y = cy + (ry + dr) * Math.sin(angle + offset)
          const left = x - half, right = x + half, top = y - above, bottom = y + below
          let loss = Math.max(0, -left, right - w, -top, bottom - h) * 60 + Math.abs(offset) * 110 + Math.abs(dr) * .55
          for (const old of boxes) {
            const dx = Math.min(right - old.left, old.right - left)
            const dy = Math.min(bottom - old.top, old.bottom - top)
            if (dx > 0 && dy > 0) loss += dx * dy + 200
          }
          if (loss < best.loss) best = { loss, x, y, left, right, top, bottom }
        }
        if (best.loss === 0 || !rx) break
      }
      boxes.push(best)
      add(node, best.x, best.y, size, label)
    }
    place(parent, core, 0, 0, 0, 0)
    let index = 0
    sizes.forEach((num, i) => {
      const r = sizes.length === 1 ? (num <= 4 ? .78 : .93) : sizes.length === 2 ? (i ? 1 : .535) : [.4, .7, 1][i]
      const rx = Math.min(w / 2 - (small ? 36 : 64), h * .81) * r
      const ry = (h - 106) / 2 * r
      rings.push({ rx, ry })
      for (let j = 0; j < num; j++) {
        const n = children[index++]
        const angle = j * tau / num - Math.PI / 2 + (i === 1 ? Math.PI / num : 0) + (num === 2 ? Math.PI / 2 : 0)
        place(n, side * (home ? 1.5 : n.children.length ? 1.18 : 1), rx, ry, angle, Math.min(.035, .58 / num))
      }
    })
  }
  return { cx, cy, rings, spots }
}
