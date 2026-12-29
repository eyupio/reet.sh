import { terminalSessions, terminalTicket, TerminalError } from './api'

export type ConnectionState = 'connecting' | 'resynchronising' | 'live' | 'reconnecting' | 'detached' | 'taken_over' | 'ending' | 'ended' | 'lost' | 'access_denied'
/** The connection in words, the same in the terminal's own header and in the status bar. */
export const CONNECTION_WORDS: Record<ConnectionState, string> = { connecting: 'Connecting', resynchronising: 'Restoring screen', live: 'Live', reconnecting: 'Reconnecting', detached: 'Disconnected', taken_over: 'Open elsewhere', ending: 'Ending', ended: 'Ended', lost: 'Shell unavailable', access_denied: 'Access denied' }
export type Renderer = { write: (bytes: Uint8Array, reset: boolean, done: () => void) => void }
export type ConnectionOptions = { nativeView?: boolean; session: string; renderer: Renderer; dimensions: () => { cols: number; rows: number }; onstate: (state: ConnectionState, message: string) => void }
const frameLimit = 32 * 1024, queueLimit = 256 * 1024
// The controller pings every 10 s a browser that asked. Once one ping is heard, this long with no frame means the socket
// is dead. A check that runs late means the page was asleep or throttled, so it waits one more ping before it judges.
const pingEvery = 10_000, silenceLimit = 25_000, lateBy = 5_000

// One connection controller per visible logical session. It never creates a
// shell, saves terminal bytes, queues disconnected input or retries keystrokes.
export class TerminalConnection {
  private options: ConnectionOptions
  private epoch = 0
  private socket: WebSocket | null = null
  private request: AbortController | null = null
  private retry: ReturnType<typeof setTimeout> | null = null
  private backoff = 1000
  private state: ConnectionState = 'detached'
  private disposed = false
  private manual = false
  private ready = false
  private reset = true
  private queue: { bytes: Uint8Array; epoch: number }[] = []
  private queued = 0
  private inFlight = 0
  private pinged = false
  private watch: ReturnType<typeof setTimeout> | null = null

  constructor(options: ConnectionOptions) { this.options = options }
  private set(state: ConnectionState, message = '') { this.state = state; this.options.onstate(state, message) }
  private unwatch() { if (this.watch) clearTimeout(this.watch); this.watch = null; this.pinged = false }
  /** A frame arrived on a socket that pings: the silence is counted from now. An older controller sends no ping, and
   *  its silence is never judged. */
  private heard(epoch: number, wait = silenceLimit) {
    if (this.watch) clearTimeout(this.watch)
    const due = Date.now() + wait
    this.watch = setTimeout(() => {
      this.watch = null
      if (epoch !== this.epoch) return
      if (Date.now() - due > lateBy) this.heard(epoch, pingEvery + lateBy)
      else this.interrupt(epoch, 'Connection interrupted. Your shell keeps running; input is paused.')
    }, wait)
  }
  private clear() {
    this.unwatch()
    if (this.retry) clearTimeout(this.retry)
    this.retry = null
    this.request?.abort(); this.request = null
    const old = this.socket; this.socket = null
    old?.close()
    this.ready = false; this.queue = []; this.queued = 0
  }
  async connect(takeover = false) {
    if (this.disposed) return
    const epoch = ++this.epoch
    this.clear(); this.manual = false
    this.set(this.backoff > 1000 ? 'reconnecting' : 'connecting')
    const request = new AbortController(); this.request = request
    try {
      const sessions = await terminalSessions(request.signal)
      if (epoch !== this.epoch || this.disposed) return
      const session = sessions.find((item) => item.id === this.options.session)
      if (!session) { this.set('lost', 'This shell is no longer available. No replacement was created.'); return }
      if (session.state !== 'running') {
        if (session.state === 'creating') { this.schedule(epoch, 'Waiting for the original creation to be reconciled.'); return }
        if(session.state==='lost'){this.set('lost','The host can no longer find this shell. No replacement was created.');return}
        if(session.state==='end_requested'){this.set('ending', 'Ending when the machine reconnects.'); return}
        this.set('ended', `This shell ${session.state === 'exited' ? 'exited' : 'ended'}.`); return
      }
      const size = this.options.dimensions()
      const ticket = await terminalTicket(this.options.session, size.cols, size.rows, takeover, request.signal, this.options.nativeView === true)
      if (epoch !== this.epoch || this.disposed) return
      const url = new URL('/api/v2/terminal/socket', location.origin); url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
      const socket = new WebSocket(url); this.socket = socket; socket.binaryType = 'arraybuffer'
      socket.onopen = () => { if (epoch === this.epoch) socket.send(JSON.stringify({ ticket, heartbeat: true })) }
      socket.onmessage = (event) => {
        if (epoch !== this.epoch || this.disposed) return
        if (typeof event.data === 'string') {
          let message: { type?: string }
          try { message = JSON.parse(event.data) } catch { this.interrupt(epoch, 'Invalid stream response.'); return }
          if (message.type === 'ping' && this.ready) { this.pinged = true; this.heard(epoch); return }
          if (message.type !== 'ready' || this.ready) { this.interrupt(epoch, 'Invalid stream response.'); return }
          this.ready = true; this.reset = true; this.set('resynchronising', 'Restoring the existing shell…'); return
        }
        if (!(event.data instanceof ArrayBuffer) || !this.ready) { this.interrupt(epoch, 'Invalid terminal frame.'); return }
        const bytes = new Uint8Array(event.data)
        if (!bytes.length || bytes.length > frameLimit || this.queued + this.inFlight + bytes.length > queueLimit) { this.interrupt(epoch, 'Output exceeded the display buffer. Reconnecting to resynchronise.'); return }
        if (this.pinged) this.heard(epoch)
        this.queue.push({ bytes, epoch }); this.queued += bytes.length; this.drain()
      }
      socket.onclose = () => { if (epoch === this.epoch && !this.manual && !this.disposed) this.schedule(epoch, 'Connection interrupted. Your shell keeps running; input is paused.') }
      socket.onerror = () => { /* onclose supplies the recovery path */ }
    } catch (error) {
      if (epoch !== this.epoch || request.signal.aborted || this.disposed) return
      if (error instanceof TerminalError && (error.status === 401 || error.status === 403)) this.set('access_denied', 'Access is no longer available. Sign in again or check machine permissions.')
      // The project or Settings does not allow the YOLO its chat came back on: the server's own sentence, and no takeover to offer.
      else if (error instanceof TerminalError && error.code?.startsWith('project_no_yolo')) this.set('detached', error.message)
      else if (error instanceof TerminalError && error.status === 409) this.set('taken_over', 'This shell is open elsewhere. Choose Continue here to transfer control.')
      else this.schedule(epoch, 'The machine is reconnecting. Your existing shell is preserved.')
    }
  }
  private drain() {
    if (this.inFlight || this.disposed) return
    const item = this.queue.shift(); if (!item) return
    this.queued -= item.bytes.length; this.inFlight = item.bytes.length
    const reset = item.epoch === this.epoch && this.reset
    if (reset) this.reset = false
    this.options.renderer.write(item.bytes, reset, () => {
      this.inFlight = 0
      if (item.epoch === this.epoch && this.ready && !this.disposed && this.socket?.readyState === WebSocket.OPEN) { this.backoff = 1000; if(this.state!=='live')this.set('live') }
      this.drain()
    })
  }
  private interrupt(epoch: number, message: string) { if (epoch !== this.epoch) return; this.socket?.close(); this.schedule(epoch, message) }
  private schedule(epoch: number, message: string) {
    if (epoch !== this.epoch || this.retry || this.disposed || this.manual) return
    this.unwatch(); this.ready = false; this.queue = []; this.queued = 0
    this.set('reconnecting', message)
    const delay = this.backoff * (0.8 + Math.random() * 0.4); this.backoff = Math.min(15000, this.backoff * 2)
    this.retry = setTimeout(() => { this.retry = null; void this.connect() }, delay)
  }
  send(bytes: Uint8Array): boolean {
    const socket = this.socket
    if (this.state !== 'live' || !socket || socket.readyState !== WebSocket.OPEN || !bytes.length) return false
    if (bytes.length + socket.bufferedAmount > queueLimit) { this.interrupt(this.epoch, 'Input was too large to send safely. It was not queued or replayed.'); return false }
    try { for (let offset = 0; offset < bytes.length; offset += frameLimit) socket.send(new Uint8Array(bytes.subarray(offset, offset + frameLimit)).buffer); return true } catch { this.interrupt(this.epoch, 'Input delivery was interrupted. It will not be replayed.'); return false }
  }
  text(text: string): boolean { return this.send(new TextEncoder().encode(text)) }
  /** Bytes handed over now would be sent now: the attachment is live and its socket open (not closing). */
  canSend(): boolean { return this.state === 'live' && this.socket?.readyState === WebSocket.OPEN }
  resize(cols: number, rows: number): boolean { if (this.state === 'live' && this.socket?.readyState === WebSocket.OPEN) {try {this.socket.send(JSON.stringify({ type: 'resize', cols, rows }));return true}catch{this.interrupt(this.epoch,'Resize interrupted; restoring the existing shell.')}} return false }
  recover() { if (this.state === 'reconnecting' || this.state === 'connecting') { this.backoff = 1000; void this.connect() } }
  /** The network dropped and came back. A socket that still reads as open may be dead with no close frame, and typing
   *  into it is lost, so a live one is replaced; the shell itself is untouched.
   *  This is the quick path for a drop the browser reports. A drop it does not report (a sleep, a changed network) is
   *  caught by the controller's pings, see heard(); only a controller older than the pings leaves that one unseen. */
  reconnect() { if (this.state === 'live') { this.backoff = 1000; this.interrupt(this.epoch, 'The network changed. Restoring the existing shell…') } else this.recover() }
  detach() { this.manual = true; ++this.epoch; this.clear(); this.set('detached', 'Disconnected from this browser. The shell keeps running on the machine.') }
  dispose() { this.disposed = true; this.manual = true; ++this.epoch; this.clear() }
}
