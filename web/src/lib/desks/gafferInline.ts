// Asking Gaffer from the Desk command bar answers in place, and turns any command it writes or
// proposes into a one-click paste. Nothing here runs a command or opens the chat panel.
import { ApiError, createGafferConversation, gafferTurnEventsURL, getGafferConversation, sendGafferMessage, type GafferConversationView, type GafferTurn } from '../api'
import { gafferMessageId, newerGafferTurn, parseGafferTurn } from '../gafferChat'

const waitTurn = (session: string, initial: GafferTurn, signal: AbortSignal, onTurn: (turn: GafferTurn) => void): Promise<GafferTurn> => {
  if (initial.state !== 'running') return Promise.resolve(initial)
  return new Promise((resolve, reject) => {
    let done = false, latest = initial, stream: EventSource | undefined, poll: ReturnType<typeof setTimeout> | undefined
    const hear = (next: GafferTurn) => { latest = newerGafferTurn(latest, next); onTurn(latest); return latest }
    const finish = (error?: unknown, turn?: GafferTurn) => {
      if (done) return
      done = true
      stream?.close()
      clearTimeout(poll)
      signal.removeEventListener('abort', abort)
      if (error !== undefined) reject(error)
      else resolve(turn!)
    }
    const abort = () => finish(signal.reason instanceof Error ? signal.reason : new Error('Gaffer’s answer was cancelled.'))
    signal.addEventListener('abort', abort, { once: true })
    if (signal.aborted) { abort(); return }
    const check = async () => {
      if (done) return
      try {
        const view = await getGafferConversation(session, signal)
        const seen = view.turns?.find(turn => turn.id === initial.id)
        if (seen) {
          const next = hear(seen)
          if (next.state !== 'running') { finish(undefined, next); return }
        }
        poll = setTimeout(() => void check(), 500)
      } catch (error) { if (!signal.aborted) finish(error) }
    }
    if (typeof EventSource === 'undefined') { void check(); return }
    stream = new EventSource(gafferTurnEventsURL(initial.conversationId, initial.id), { withCredentials: true })
    stream.addEventListener('turn', event => {
      try {
        const next = hear(parseGafferTurn((event as MessageEvent).data, initial.conversationId, initial.id))
        if (next.state !== 'running') finish(undefined, next)
      } catch (error) { finish(error) }
    })
    stream.onerror = () => { stream?.close(); stream = undefined; if (!done) void check() }
  })
}

/** Send one request to this shell's Gaffer conversation and wait for its answer. `onAccepted` runs once the controller
 *  has accepted the turn, so the caller can clear the line without losing it when the send is refused. */
export async function askGafferInline(session: string, text: string, signal: AbortSignal, onTurn: (turn: GafferTurn) => void, onAccepted?: () => void): Promise<GafferTurn> {
  let view: GafferConversationView | null = null
  try {
    const found = await getGafferConversation(session, signal)
    if (found?.conversation?.id) view = found
  } catch (error) {
    if (!(error instanceof ApiError && error.status === 404)) throw error
  }
  if (!view) view = await createGafferConversation(session, '', '', signal)
  if (!view?.conversation?.id) throw new Error('Gaffer’s conversation could not be opened.')
  const turn = await sendGafferMessage(view.conversation, gafferMessageId(), text, signal)
  onAccepted?.()
  onTurn(turn)
  return waitTurn(session, turn, signal, onTurn)
}
