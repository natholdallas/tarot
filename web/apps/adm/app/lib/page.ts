// Recompute the current page after a row is removed so deleting the last row of
// the last page does not leave the table on an empty page.
export function clampPageAfterRemoval(page: number, remaining: number, size: number): number {
  return Math.max(1, Math.min(page, Math.ceil(remaining / size) || 1))
}
