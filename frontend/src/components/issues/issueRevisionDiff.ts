type DiffPart = { kind: 'unchanged' | 'removed' | 'added'; text: string }

export function issueRevisionDiff(previous: string, current: string): DiffPart[] {
  const tokens = /\s+|[\p{L}\p{N}\p{M}_]+|[^\s]/gu
  const before = previous.match(tokens) ?? []
  const after = current.match(tokens) ?? []
  // Message lengths are bounded. Store the longest shared sequence for each suffix.
  const shared = Array.from({ length: before.length + 1 }, () => new Uint16Array(after.length + 1))
  for (let i = before.length - 1; i >= 0; i--) {
    for (let j = after.length - 1; j >= 0; j--) {
      shared[i][j] = before[i] === after[j] ? 1 + shared[i + 1][j + 1] : Math.max(shared[i + 1][j], shared[i][j + 1])
    }
  }

  const parts: DiffPart[] = []
  function append(kind: DiffPart['kind'], text: string) {
    const last = parts[parts.length - 1]
    if (last?.kind === kind) last.text += text
    else parts.push({ kind, text })
  }
  let i = 0
  let j = 0
  while (i < before.length || j < after.length) {
    if (i < before.length && j < after.length && before[i] === after[j]) {
      append('unchanged', before[i])
      i++
      j++
    } else if (i < before.length && (j === after.length || shared[i + 1][j] >= shared[i][j + 1])) {
      append('removed', before[i++])
    } else {
      append('added', after[j++])
    }
  }
  return parts
}
