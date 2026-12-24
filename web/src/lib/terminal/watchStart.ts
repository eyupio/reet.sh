import { readStart, type SessionStart } from './api'

/**
 * Reads the start `id` until it has ended or `signal` aborts: at once, then each second while it runs and every five
 * while it is paused, only while the page is visible, and never twice at once. `ongone` is told once, with the newest
 * view there was, when the server no longer holds it.
 */
export function watchStart(id: string, { onview, ongone, onlost, signal, read = readStart, visible = () => document.visibilityState === 'visible' }: {
  onview: (start: SessionStart) => void
  ongone: (last: SessionStart | undefined) => void
  onlost: (error: unknown) => void
  signal: AbortSignal
  read?: typeof readStart
  visible?: () => boolean
}): void {
  let timer: ReturnType<typeof setTimeout> | undefined
  let reading = false, over = false
  let last: SessionStart | undefined
  const end = () => {
    over = true
    clearTimeout(timer)
    globalThis.document?.removeEventListener('visibilitychange', look)
    signal.removeEventListener('abort', end)
  }
  async function look() {
    if (over || reading || !visible()) return
    clearTimeout(timer)
    reading = true
    let view: SessionStart | undefined, error: unknown
    // Bounded, so that a connection that hangs is said to be lost and asked again.
    try { view = await read(id, AbortSignal.any([signal, AbortSignal.timeout(15000)])) } catch (e) { error = e }
    reading = false
    if (over) return
    if (view) {
      onview(last = view)
      if (view.state === 'started' || view.state === 'failed' || view.state === 'stopped') return end()
    } else if ((error as { status?: number } | undefined)?.status === 404) {
      end()
      return ongone(last)
    } else onlost(error)
    if (!over) timer = setTimeout(look, last?.state === 'paused' ? 5000 : 1000)
  }
  if (signal.aborted) return
  signal.addEventListener('abort', end)
  globalThis.document?.addEventListener('visibilitychange', look)
  void look()
}
