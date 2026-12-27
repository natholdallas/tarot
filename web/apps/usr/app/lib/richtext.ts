// Telegram-style rich text model shared by the composer syntax parser and the
// message renderer. Entities reference UTF-16 code-unit ranges of `text`,
// matching both JavaScript String.length and the backend validator.

export type RichEntity = {
  type: string
  offset: number
  length: number
  url: string
}

export type RichText = {
  text: string
  entities: RichEntity[]
}

export const RICH_TEXT_LIMIT = 4096
export const RICH_ENTITY_LIMIT = 100

export type MentionSpan = { start: number; length: number; userId: number }

const MENTION_URL_PREFIX = 'user:'

export function mentionUrl(userId: number): string {
  return `${MENTION_URL_PREFIX}${userId}`
}

export function mentionUserId(url: string): number | null {
  if (!url.startsWith(MENTION_URL_PREFIX)) return null
  const raw = url.slice(MENTION_URL_PREFIX.length)
  if (!/^[1-9]\d*$/.test(raw)) return null
  const id = Number(raw)
  return Number.isSafeInteger(id) && id > 0 ? id : null
}

const ALLOWED_TYPES: Record<string, true> = {
  bold: true,
  italic: true,
  underline: true,
  strikethrough: true,
  spoiler: true,
  code: true,
  pre: true,
  quote: true,
  link: true,
  mention: true,
}

export function isSafeHttpUrl(value: string): boolean {
  if (!value || value.length > 2048) return false
  try {
    const u = new URL(value)
    return (u.protocol === 'http:' || u.protocol === 'https:') && !!u.host
  } catch {
    return false
  }
}

export function mergeEntities(input: RichEntity[]): RichEntity[] {
  const sorted = [...input].sort((a, b) => a.offset - b.offset || a.length - b.length || a.type.localeCompare(b.type))
  const out: RichEntity[] = []
  for (const entity of sorted) {
    if (!entity.length) continue
    let merged = false
    for (let i = out.length - 1; i >= 0; i--) {
      const last = out[i]
      if (!last) continue
      if (last.type === entity.type && last.url === entity.url && last.offset + last.length === entity.offset) {
        last.length += entity.length
        merged = true
        break
      }
    }
    if (!merged) out.push({ ...entity })
  }
  return out.sort((a, b) => a.offset - b.offset || a.length - b.length || a.type.localeCompare(b.type))
}

type ParsedInline = { text: string; entities: RichEntity[] }

const ESCAPABLE: Record<string, true> = {
  '\\': true,
  '`': true,
  '*': true,
  '_': true,
  '{': true,
  '}': true,
  '[': true,
  ']': true,
  '(': true,
  ')': true,
  '#': true,
  '+': true,
  '-': true,
  '.': true,
  '!': true,
  '~': true,
  '|': true,
  '>': true,
}
const INLINE_MARKS: { delim: string; type: string }[] = [
  { delim: '**', type: 'bold' },
  { delim: '__', type: 'underline' },
  { delim: '~~', type: 'strikethrough' },
  { delim: '||', type: 'spoiler' },
  { delim: '*', type: 'italic' },
  { delim: '_', type: 'italic' },
]
const URL_RE = /^https?:\/\/[^\s<>"'`]+/

function findClosing(src: string, delim: string, from: number): number {
  let index = from
  while (index < src.length) {
    index = src.indexOf(delim, index)
    if (index < 0) return -1
    if (delim.length === 1) {
      if (src[index - 1] === delim || src[index + 1] === delim) {
        index += 1
        continue
      }
    }
    return index
  }
  return -1
}

function parseInline(src: string, depth: number): ParsedInline {
  if (depth > 8) return { text: src, entities: [] }
  let text = ''
  const entities: RichEntity[] = []

  const append = (chunk: string, entitiesToMerge?: RichEntity[], wrapper?: { type: string; url?: string }) => {
    const start = text.length
    text += chunk
    for (const entity of entitiesToMerge ?? []) {
      entities.push({ ...entity, offset: entity.offset + start })
    }
    if (wrapper && chunk.length) {
      entities.push({ type: wrapper.type, offset: start, length: chunk.length, url: wrapper.url ?? '' })
    }
  }

  let i = 0
  while (i < src.length) {
    const char = src[i]!
    if (char === '\\' && i + 1 < src.length && ESCAPABLE[src[i + 1]!] === true) {
      append(src[i + 1]!)
      i += 2
      continue
    }

    if (char === '`') {
      const end = src.indexOf('`', i + 1)
      if (end > i + 1) {
        append(src.slice(i + 1, end), undefined, { type: 'code' })
        i = end + 1
        continue
      }
    }

    if (char === '[') {
      const labelEnd = src.indexOf(']', i + 1)
      if (labelEnd > i + 1 && src[labelEnd + 1] === '(') {
        const urlEnd = src.indexOf(')', labelEnd + 2)
        if (urlEnd > labelEnd + 2) {
          const label = src.slice(i + 1, labelEnd)
          const url = src.slice(labelEnd + 2, urlEnd).trim()
          if (isSafeHttpUrl(url)) {
            const inner = parseInline(label, depth + 1)
            append(inner.text, inner.entities, { type: 'link', url })
            i = urlEnd + 1
            continue
          }
        }
      }
    }

    let matched = false
    for (const mark of INLINE_MARKS) {
      if (!src.startsWith(mark.delim, i)) continue
      const contentStart = i + mark.delim.length
      if (contentStart >= src.length || /\s/.test(src[contentStart]!)) continue
      const end = findClosing(src, mark.delim, contentStart)
      if (end <= contentStart) continue
      if (/\s/.test(src[end - 1]!)) continue
      const inner = parseInline(src.slice(contentStart, end), depth + 1)
      if (!inner.text) continue
      append(inner.text, inner.entities, { type: mark.type })
      i = end + mark.delim.length
      matched = true
      break
    }
    if (matched) continue

    if ((char === 'h' || char === 'H') && (src.startsWith('http://', i) || src.startsWith('https://', i))) {
      const previous = src[i - 1]
      if (!previous || /\s|\(|\[|>/.test(previous)) {
        const raw = URL_RE.exec(src.slice(i))?.[0] ?? ''
        let url = raw
        while (url && /[.,;:!?]$/.test(url)) url = url.slice(0, -1)
        while (url.endsWith(')') && (url.match(/\(/g)?.length ?? 0) < (url.match(/\)/g)?.length ?? 0)) {
          url = url.slice(0, -1)
        }
        if (url && isSafeHttpUrl(url)) {
          append(url, undefined, { type: 'link', url })
          i += url.length
          continue
        }
      }
    }

    append(char)
    i += 1
  }

  return { text, entities }
}

// parseRichTextSource turns Markdown-like input into the plain text + entity
// model sent to the backend. Unmatched or escaped markers stay literal.
function parseRichTextSource(source: string): RichText {
  const lines = source.split('\n')
  const entities: RichEntity[] = []
  let text = ''
  let started = false

  const appendBlock = (parsed: ParsedInline, wrapper?: string) => {
    if (started) text += '\n'
    started = true
    const base = text.length
    text += parsed.text
    for (const entity of parsed.entities) {
      entities.push({ ...entity, offset: entity.offset + base })
    }
    if (wrapper && parsed.text.length) {
      entities.push({ type: wrapper, offset: base, length: parsed.text.length, url: '' })
    }
  }

  for (let i = 0; i < lines.length;) {
    const line = lines[i]!
    if (/^\s*```/.test(line)) {
      let close = -1
      for (let j = i + 1; j < lines.length; j++) {
        if (/^\s*```/.test(lines[j]!)) {
          close = j
          break
        }
      }
      if (close !== -1) {
        appendBlock({ text: lines.slice(i + 1, close).join('\n'), entities: [] }, 'pre')
        i = close + 1
        continue
      }
    }
    const quote = /^\s*>\s?(.*)$/.exec(line)
    if (quote) appendBlock(parseInline(quote[1] ?? '', 0), 'quote')
    else appendBlock(parseInline(line, 0))
    i += 1
  }

  return { text, entities: mergeEntities(entities) }
}

// parseRichTextSyntax parses Markdown-like input while shielding the given
// mention spans from syntax parsing; mentions carry a `user:<id>` entity URL.
export function parseRichTextSyntax(source: string, mentions: MentionSpan[] = []): RichText {
  const valid = mentions
    .filter(
      (m) =>
        Number.isInteger(m.userId) &&
        m.userId > 0 &&
        m.length > 0 &&
        m.start >= 0 &&
        m.start + m.length <= source.length,
    )
    .sort((a, b) => a.start - b.start)
  const chosen: MentionSpan[] = []
  let lastEnd = 0
  for (const mention of valid) {
    if (mention.start < lastEnd) continue
    chosen.push(mention)
    lastEnd = mention.start + mention.length
  }
  if (!chosen.length) return parseRichTextSource(source)
  let protectedSource = ''
  let cursor = 0
  const tokens = chosen.map((mention, index) => {
    const char = String.fromCharCode(0xe000 + index)
    protectedSource += source.slice(cursor, mention.start) + char
    cursor = mention.start + mention.length
    return { char, text: source.slice(mention.start, cursor), userId: mention.userId }
  })
  protectedSource += source.slice(cursor)
  const parsed = parseRichTextSource(protectedSource)
  const tokenByChar = new Map(tokens.map((token) => [token.char, token]))
  const tokenIndex = new Map<string, number>()
  const boundary: number[] = new Array(parsed.text.length + 1)
  boundary[0] = 0
  let text = ''
  for (let i = 0; i < parsed.text.length; i++) {
    const char = parsed.text[i]!
    const token = tokenByChar.get(char)
    if (token) tokenIndex.set(char, i)
    text += token ? token.text : char
    boundary[i + 1] = text.length
  }
  const entities: RichEntity[] = []
  for (const entity of parsed.entities) {
    const start = boundary[entity.offset]
    const end = boundary[entity.offset + entity.length]
    if (start === undefined || end === undefined || end <= start) continue
    entities.push({ ...entity, offset: start, length: end - start })
  }
  for (const token of tokens) {
    const index = tokenIndex.get(token.char)
    if (index === undefined) continue
    const start = boundary[index]
    if (start === undefined) continue
    entities.push({
      type: 'mention',
      offset: start,
      length: token.text.length,
      url: mentionUrl(token.userId),
    })
  }
  return { text, entities: mergeEntities(entities) }
}

// validateRichText mirrors the backend rules and returns null when valid.
export function validateRichText(rt: RichText): 'too_long' | 'too_many_entities' | 'invalid_entity' | null {
  if (rt.text.length > RICH_TEXT_LIMIT) return 'too_long'
  if (rt.entities.length > RICH_ENTITY_LIMIT) return 'too_many_entities'
  for (const entity of rt.entities) {
    if (ALLOWED_TYPES[entity.type] !== true) return 'invalid_entity'
    if (entity.offset < 0 || entity.length <= 0 || entity.offset + entity.length > rt.text.length) {
      return 'invalid_entity'
    }
    if (entity.type === 'link' && !isSafeHttpUrl(entity.url)) return 'invalid_entity'
    if (entity.type === 'mention' && mentionUserId(entity.url) === null) return 'invalid_entity'
  }
  return null
}

export type RichSegment = {
  key: string
  text: string
  start: number
  end: number
  marks: RichEntity[]
}

// segmentRichText splits text at every entity boundary and attaches the active
// entities to each slice. Rendering joins the slices without v-html.
export function segmentRichText(text: string, entities: RichEntity[]): RichSegment[] {
  if (!text) return []
  const bounds = new Set<number>([0, text.length])
  const valid = entities.filter((e) => e.offset >= 0 && e.length > 0 && e.offset + e.length <= text.length)
  for (const e of valid) {
    bounds.add(e.offset)
    bounds.add(e.offset + e.length)
  }
  const points = [...bounds].sort((a, b) => a - b)
  const segments: RichSegment[] = []
  for (let i = 0; i < points.length - 1; i++) {
    const start = points[i]!
    const end = points[i + 1]!
    if (end <= start) continue
    const marks = valid.filter((e) => e.offset <= start && e.offset + e.length >= end)
    segments.push({
      key: `${start}-${end}`,
      text: text.slice(start, end),
      start,
      end,
      marks,
    })
  }
  return segments
}
