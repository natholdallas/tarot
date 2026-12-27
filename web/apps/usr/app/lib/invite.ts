// Extract the invite code from a pasted share link, or keep a bare code after
// trimming. Anything before /join/ is ignored so full URLs work too.
export function parseInviteCode(input: string): string {
  const match = input.match(/\/join\/([A-Za-z0-9_-]+)/)
  return match?.[1] ?? input.trim()
}
