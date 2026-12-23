// Reading the files a person chooses or drops, for the editor and the import step.
export type Dropped = { path: string; file: File }

export function toBase64(bytes: Uint8Array): string {
  let binary = ''
  const chunk = 0x8000
  for (let offset = 0; offset < bytes.length; offset += chunk) binary += String.fromCharCode(...bytes.subarray(offset, offset + chunk))
  return btoa(binary)
}

/** How many bytes a base64 text stands for. */
export const sizeOf = (base64: string) => (base64.length / 4) * 3 - (base64.endsWith('==') ? 2 : base64.endsWith('=') ? 1 : 0)

export const textSize = (text: string) => new TextEncoder().encode(text).length

/** The text these bytes are, or null when they are not text. */
export function readText(bytes: Uint8Array): string | null {
  try {
    const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes)
    return text.includes('\0') ? null : text
  } catch {
    return null
  }
}

export function formatSize(bytes: number): string {
  return bytes < 1024 ? `${bytes} B` : `${Math.max(1, Math.round(bytes / 1024))} KB`
}

/** Whether a file is the skill's own, rather than one a system or git leaves in a folder. */
export function importablePath(path: string): boolean {
  const parts = path.replace(/\\/g, '/').split('/').filter(Boolean)
  if (parts.some(part => ['.git', '.hg', '.svn', '__MACOSX'].includes(part))) return false
  return !parts[parts.length - 1]?.startsWith('.')
}

async function readDirectory(reader: FileSystemDirectoryReader): Promise<FileSystemEntry[]> {
  const entries: FileSystemEntry[] = []
  while (true) {
    const batch = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject))
    if (!batch.length) return entries
    entries.push(...batch)
  }
}

async function collectEntry(entry: FileSystemEntry, out: Dropped[]) {
  if (entry.isFile) {
    const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject))
    out.push({ path: entry.fullPath.replace(/^\/+/, '') || file.name, file })
    return
  }
  if (entry.isDirectory) {
    const directory = entry as FileSystemDirectoryEntry
    for (const child of await readDirectory(directory.createReader())) await collectEntry(child, out)
  }
}

/** Every file in a drop, folders opened. */
export async function droppedFiles(data: DataTransfer): Promise<Dropped[]> {
  const out: Dropped[] = []
  const roots: FileSystemEntry[] = []
  for (const item of Array.from(data.items)) {
    if (item.kind !== 'file') continue
    const entry = typeof item.webkitGetAsEntry === 'function' ? item.webkitGetAsEntry() : null
    if (entry) roots.push(entry)
    else { const file = item.getAsFile(); if (file) out.push({ path: file.name, file }) }
  }
  for (const root of roots) await collectEntry(root, out)
  if (!out.length) for (const file of Array.from(data.files)) out.push({ path: file.name, file })
  return out
}

/** The files a person chose, and the input ready for the same choice again. */
export function chosenFiles(event: Event): Dropped[] {
  const input = event.currentTarget as HTMLInputElement
  const files = Array.from(input.files ?? []).map(file => ({ path: file.webkitRelativePath || file.name, file }))
  input.value = ''
  return files
}
