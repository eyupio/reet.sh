export async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    /* fall through to the textarea fallback */
  }
  const field = document.createElement('textarea')
  field.value = text
  field.setAttribute('readonly', '')
  field.style.position = 'fixed'
  field.style.opacity = '0'
  document.body.appendChild(field)
  field.select()
  try {
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    document.body.removeChild(field)
  }
}

/** Copies text that is still being made, such as a prompt that waits for a read. The write is begun at once, inside the
 *  person's click, with the text to follow, so a browser that copies only during the click (Safari) still takes it.
 *  Without ClipboardItem, or when that write fails, it waits for the text and copies as copyText does. When `text`
 *  rejects nothing is copied, and this rejects with its error. */
export async function copyLater(text: Promise<string>): Promise<{ ok: boolean; text: string }> {
  if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
    try {
      await navigator.clipboard.write([new ClipboardItem({ 'text/plain': text.then(made => new Blob([made], { type: 'text/plain' })) })])
      return { ok: true, text: await text }
    } catch {
      /* fall through to copyText */
    }
  }
  const made = await text
  return { ok: await copyText(made), text: made }
}
