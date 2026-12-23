/** A run of message text with the Discord formatting it shows with. */
export type DiscordSegment = {
  text: string
  bold?: true
  italic?: true
  underline?: true
  strike?: true
  code?: true
  spoiler?: true
  link?: string
}

type Style = Omit<DiscordSegment, 'text'>

// Two-character marks come first so ** isn't read as two *.
const MARKS: [string, keyof Style][] = [['**', 'bold'], ['__', 'underline'], ['~~', 'strike'], ['||', 'spoiler'], ['*', 'italic'], ['_', 'italic'], ['`', 'code']]

const STYLE_KEYS: (keyof Style)[] = ['bold', 'italic', 'underline', 'strike', 'code', 'spoiler', 'link']
const sameStyle = (a: Style, b: Style) => STYLE_KEYS.every((k) => a[k] === b[k])

const escaped = (s: string, at: number) => {
  let slashes = 0
  for (let i = at - 1; i >= 0 && s[i] === '\\'; i--) slashes++
  return slashes % 2 === 1
}

// The closing mark after from, skipping escaped ones and, for a single *,
// the start of a **.
function closing(s: string, mark: string, from: number) {
  for (let at = s.indexOf(mark, from); at !== -1; at = s.indexOf(mark, at + 1)) {
    if (escaped(s, at)) continue
    if (mark.length === 1 && mark !== '`' && s[at + 1] === mark) { at++; continue }
    return at
  }
  return -1
}

function parse(s: string, style: Style, out: DiscordSegment[]) {
  let plain = ''
  const flush = () => {
    if (!plain) return
    const last = out[out.length - 1]
    if (last && sameStyle(last, style)) last.text += plain
    else out.push({ text: plain, ...style })
    plain = ''
  }
  for (let i = 0; i < s.length;) {
    if (s[i] === '\\' && i + 1 < s.length && /[!-/:-@[-`{-~]/.test(s[i + 1])) {
      plain += s[i + 1]
      i += 2
      continue
    }
    if (s[i] === '[') {
      const middle = s.indexOf('](', i + 1)
      const end = middle === -1 ? -1 : s.indexOf(')', middle + 2)
      const url = end === -1 ? '' : s.slice(middle + 2, end)
      if (middle > i + 1 && /^https?:\/\/\S+$/.test(url)) {
        flush()
        out.push({ text: s.slice(i + 1, middle), ...style, link: url })
        i = end + 1
        continue
      }
    }
    const mark = MARKS.find(([m]) => s.startsWith(m, i))
    if (mark) {
      const [m, key] = mark
      const end = closing(s, m, i + m.length)
      if (end > i + m.length) {
        flush()
        const inner = s.slice(i + m.length, end)
        if (key === 'code') out.push({ text: inner, ...style, code: true })
        else parse(inner, { ...style, [key]: true }, out)
        i = end + m.length
        continue
      }
      plain += m
      i += m.length
      continue
    }
    plain += s[i]
    i++
  }
  flush()
}

/**
 * Reads message text the way Discord shows it: backslash escapes, bold,
 * italic, underline, strikethrough, inline code, spoilers and masked links.
 * An unclosed mark stays as plain text.
 */
export function discordMarkdown(text: string): DiscordSegment[] {
  const out: DiscordSegment[] = []
  parse(text, {}, out)
  return out
}
