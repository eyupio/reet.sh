// Where a glance card sits beside the row it belongs to. It prefers the row's right, flips to the left when
// there is no room, and stays a margin inside the viewport on both axes. Pure, so the placement is testable.
export type GlanceBox = { top: number; bottom: number; left: number; right: number }

export function glancePosition(anchor: GlanceBox, width: number, height: number, viewportWidth: number, viewportHeight: number, gap = 10, margin = 8): { x: number; y: number } {
  const maxX = Math.max(margin, viewportWidth - width - margin)
  const maxY = Math.max(margin, viewportHeight - height - margin)
  const clampY = (y: number) => Math.round(Math.min(Math.max(margin, y), maxY))
  // Beside the row first: its right, then its left. A row that spans the width has room on neither side, so the card
  // goes under it (or over it near the bottom) where it never hides the row it describes, and as far right as it fits, so
  // the names of the rows below stay in reach of a pointer moving down the list.
  if (anchor.right + gap <= maxX) return { x: Math.round(anchor.right + gap), y: clampY(anchor.top) }
  if (anchor.left - width - gap >= margin) return { x: Math.round(anchor.left - width - gap), y: clampY(anchor.top) }
  const below = anchor.bottom + gap
  const y = below <= maxY ? below : anchor.top
  return { x: maxX, y: clampY(y) }
}
