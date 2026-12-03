/**
 * Ribbons hung from a rail swing when a mouse brushes past them. Each `[data-sway]` element is a damped spring hanging
 * from its top edge, pushed by the pointer's sideways speed; the loop stops once every ribbon is still. The rack settles
 * once when it first appears, and swings again when its order changes (the action's parameter). Reduced motion and touch
 * get none of it.
 */
export function sway(node: HTMLElement, key?: unknown) {
  const reduce = matchMedia('(prefers-reduced-motion: reduce)')
  const springs = new Map<HTMLElement, { a: number; v: number }>()
  let raf = 0
  let last = key
  const ribbons = () => [...node.querySelectorAll<HTMLElement>('[data-sway]')]
  const spring = (el: HTMLElement) => {
    let s = springs.get(el)
    if (!s) springs.set(el, (s = { a: 0, v: 0 }))
    return s
  }
  const tick = () => {
    let moving = false
    for (const [el, s] of springs) {
      if (!el.isConnected) { springs.delete(el); continue }
      s.v += -0.05 * s.a - 0.085 * s.v
      s.a += s.v
      if (Math.abs(s.a) < 0.02 && Math.abs(s.v) < 0.02) { s.a = 0; s.v = 0; el.style.rotate = '' }
      else { moving = true; el.style.rotate = `${s.a.toFixed(2)}deg` }
    }
    raf = moving ? requestAnimationFrame(tick) : 0
  }
  const kick = () => { if (!raf) raf = requestAnimationFrame(tick) }
  const move = (e: PointerEvent) => {
    if (reduce.matches || e.pointerType !== 'mouse') return
    for (const el of ribbons()) {
      const r = el.getBoundingClientRect()
      if (e.clientX >= r.left - 6 && e.clientX <= r.right + 6 && e.clientY >= r.top && e.clientY <= r.bottom) {
        spring(el).v += Math.max(-2.4, Math.min(2.4, e.movementX * 0.16))
      }
    }
    kick()
  }
  // Left to right, as if someone had just walked past the rack.
  const settle = (strength: number) => {
    if (reduce.matches) return
    ribbons().forEach((el, i) => { spring(el).v += strength * (i % 2 ? 1 : -1) * (1 - Math.min(i, 12) / 20) })
    kick()
  }
  node.addEventListener('pointermove', move)
  settle(1.6)
  return {
    update(next?: unknown) { if (next !== last) { last = next; requestAnimationFrame(() => settle(1.1)) } },
    destroy() { cancelAnimationFrame(raf); node.removeEventListener('pointermove', move) },
  }
}
