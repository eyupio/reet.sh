// The account's favourite models as a model picker holds them: read once, then starred or made an agent's default with the
// change shown first and the server asked in order. Start an agent, the Home composer, the launch bar, Add a project and
// the Account page all use this, so they fail the same way. The page keeps the list and the note, and hands this module the
// way to read and write them.
import { UnauthorizedError, addModelFavourite, listModelFavourites, removeModelFavourite, setModelFavouriteDefault, type ModelFavourites } from './api'
import type { ModelFavourite } from './models'

/** What a picker's status line says when the favourites could not be read. */
export const FAVOURITES_UNREAD = 'Couldn’t read your favourite models just now.'
/** A read that has not answered by now has failed. */
export const READ_LIMIT_MS = 10_000

export type FavouriteModelsHost = {
  /** The page's life: once it is aborted, nothing here writes, notes or signs out. */
  signal: AbortSignal
  /** The list the picker shows, read fresh each time, and the way to replace it. */
  list: () => ModelFavourite[]
  setList: (next: ModelFavourite[]) => void
  /** Sets the sentence for the picker's status line; '' clears it. */
  setNote: (note: string) => void
  /** The sign-in has gone (a 401): the page goes to sign in, and no note is shown. */
  onsignedout?: (e: unknown) => void
  /** Takes a whole answer from the server. Left out, the answer's list replaces the list. */
  apply?: (answer: ModelFavourites) => void
}

export function createFavouriteModels(host: FavouriteModelsHost) {
  const { signal, list, setList, setNote } = host
  const apply = host.apply ?? ((answer: ModelFavourites) => setList(answer.favourites ?? []))
  // A star bumps loadSeq, so a read that was out when it was pressed never puts its older list back. Only the newest star's
  // answer from the server replaces the list; an older one is dropped.
  let loadSeq = 0, mutationSeq = 0
  let queue: Promise<void> = Promise.resolve()
  const sameRow = (tool: string, model: string) => (f: ModelFavourite) => f.tool === tool && f.model === model
  const otherRows = (tool: string, model: string) => list().filter(f => !sameRow(tool, model)(f))

  /** A refusal that means the sign-in has gone is the sign-in screen's to answer, not a note's. */
  function lostSignIn(e: unknown): boolean {
    if (!(e instanceof UnauthorizedError)) return false
    host.onsignedout?.(new UnauthorizedError())
    return true
  }

  /** Reads the list. It says whether this read still stood when it ended: the page is still here and no star or newer read came after it. */
  async function load(): Promise<boolean> {
    const mine = ++loadSeq
    let timer: ReturnType<typeof setTimeout> | undefined
    try {
      const answer = await Promise.race([
        listModelFavourites(signal),
        new Promise<never>((_, no) => { timer = setTimeout(() => no(new Error('timeout')), READ_LIMIT_MS) }),
      ])
      if (!signal.aborted && mine === loadSeq) { apply(answer); setNote('') }
    } catch (e) {
      if (!signal.aborted && !lostSignIn(e) && mine === loadSeq) setNote(FAVOURITES_UNREAD)
    } finally { clearTimeout(timer) }
    return !signal.aborted && mine === loadSeq
  }

  // The change is shown first and the server is asked in order; a refusal puts back only this model's row.
  function change(tool: string, model: string, show: (before: ModelFavourite | null) => ModelFavourite[], send: (before: ModelFavourite | null) => Promise<ModelFavourites | void>, fallback: string): Promise<void> {
    const before = list().find(sameRow(tool, model)) ?? null
    const mutation = ++mutationSeq
    loadSeq++
    setNote('')
    setList(show(before))
    queue = queue.then(async () => {
      try {
        const answer = await send(before)
        if (!signal.aborted && mutation === mutationSeq && answer?.favourites) apply(answer)
      } catch (e) {
        if (signal.aborted || lostSignIn(e)) return
        setList(before ? [...otherRows(tool, model), before] : otherRows(tool, model))
        setNote(e instanceof Error && e.message ? e.message : fallback)
      }
    })
    return queue
  }

  return {
    load,
    /** Stars a model for an agent, or unstars it. `starred` is whether it is starred now. */
    async star(tool: string, model: string, starred: boolean) {
      if (!tool || !model) return
      await change(tool, model,
        before => starred ? otherRows(tool, model) : before ? list() : [...list(), { tool, model, agentDefault: false }],
        () => starred ? removeModelFavourite(tool, model) : addModelFavourite(tool, model),
        'Couldn’t update your favourites just now. Try again.')
    },
    /** Makes a model the agent's default, or clears it. Setting a default stars the model; clearing leaves it starred. */
    async setDefault(tool: string, model: string, isDefault: boolean) {
      if (!tool || !model) return
      await change(tool, model,
        () => [...list().filter(f => !(isDefault && f.tool === tool && f.agentDefault)), { tool, model, agentDefault: !isDefault }]
          .filter((f, i, all) => all.findIndex(sameRow(f.tool, f.model)) === i),
        async before => {
          if (!isDefault && !before) await addModelFavourite(tool, model)
          return setModelFavouriteDefault(tool, isDefault ? '' : model)
        },
        'Couldn’t update the agent default just now. Try again.')
    },
  }
}
