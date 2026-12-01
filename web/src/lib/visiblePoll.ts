/**
 * Runs `fn` every `ms` while this tab is visible, and once more when it becomes visible again, so a hidden tab asks for
 * nothing and one that comes back is not left stale. The caller keeps its own conditions inside `fn` and does its first
 * read itself. Returns the cleanup: it clears the interval and the listener.
 */
export function visiblePoll(fn: () => unknown, ms: number): () => void {
  const run = () => { if (document.visibilityState === 'visible') fn() }
  const timer = setInterval(run, ms)
  document.addEventListener('visibilitychange', run)
  return () => { clearInterval(timer); document.removeEventListener('visibilitychange', run) }
}
