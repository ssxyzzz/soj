import { computed, onMounted, onUnmounted, ref } from 'vue'
import { clamp } from './stars'

export function useStarCamera() {
  const stage = ref<HTMLElement>()
  const width = ref(1)
  const height = ref(1)
  const x = ref(0)
  const y = ref(0)
  const scale = ref(1)
  const dragging = ref(false)
  const transform = computed(() => `translate(${x.value}px, ${y.value}px) scale(${scale.value})`)
  const pointers = new Map<number, { x: number; y: number }>()
  let moved = false

  function reset() {
    x.value = y.value = 0
    scale.value = 1
  }

  function zoom(value: number, a = width.value / 2, b = height.value / 2) {
    const next = clamp(value, .68, 2.5)
    const ratio = next / scale.value
    scale.value = next
    const dx = width.value * (1 - next)
    const dy = height.value * (1 - next)
    x.value = clamp(a - (a - x.value) * ratio, Math.min(0, dx) - width.value * .48, Math.max(0, dx) + width.value * .48)
    y.value = clamp(b - (b - y.value) * ratio, Math.min(0, dy) - height.value * .46, Math.max(0, dy) + height.value * .46)
  }

  function wheel(event: WheelEvent) {
    const rect = stage.value!.getBoundingClientRect()
    zoom(scale.value * Math.exp(-event.deltaY * .0015), event.clientX - rect.left, event.clientY - rect.top)
  }

  function down(event: PointerEvent) {
    if (event.button !== 0 || pointers.size >= 2) return
    if (!pointers.size) moved = false
    pointers.set(event.pointerId, { x: event.clientX, y: event.clientY })
    ;(event.target as Element).setPointerCapture(event.pointerId)
  }

  function move(event: PointerEvent) {
    const p = pointers.get(event.pointerId)
    if (!p) return
    const dx = event.clientX - p.x, dy = event.clientY - p.y
    if (!moved && Math.hypot(dx, dy) < 4 && pointers.size < 2) return
    moved = dragging.value = true
    const other = [...pointers.values()].find(v => v !== p)
    if (other) {
      const rect = stage.value!.getBoundingClientRect()
      const before = Math.max(1, Math.hypot(p.x - other.x, p.y - other.y))
      const after = Math.hypot(event.clientX - other.x, event.clientY - other.y)
      zoom(scale.value * after / before, other.x - rect.left, other.y - rect.top)
    } else {
      x.value += dx
      y.value += dy
      zoom(scale.value)
    }
    p.x = event.clientX
    p.y = event.clientY
  }
  function up(event: PointerEvent) {
    pointers.delete(event.pointerId)
    if (!pointers.size) dragging.value = false
  }
  function preventDragClick(event: MouseEvent) {
    if (moved && event.detail) event.stopPropagation()
  }

  const observer = new ResizeObserver(([entry]) => {
    const { width: w, height: h } = entry.contentRect
    if (!w || !h) return
    width.value = w
    height.value = h
    reset()
  })
  onMounted(() => observer.observe(stage.value!))
  onUnmounted(() => observer.disconnect())
  return { stage, width, height, scale, transform, dragging, reset, zoom, wheel, down, move, up, preventDragClick }
}
