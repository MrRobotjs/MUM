import type { DiscoverBrowseQuery, DiscoverMediaType } from './discover'

/** What typed words such as "80s horror rated 7+ no anime" ask for. */
export type DescribedTitles = {
  filters: DiscoverBrowseQuery
  /** What was understood, in a few words each. */
  parts: string[]
  /** A title typed before the description, as in "batman from the 80s". */
  name?: string
  /** What the titles are about, to be looked up among TMDB's keywords. */
  topic?: string
}

/** Descriptions offered under an empty search box. */
export const SEARCH_EXAMPLES: Record<DiscoverMediaType, readonly string[]> = {
  movie: ['80s horror rated 7+', 'korean thrillers since 2015', 'movies about time travel'],
  tv: ['korean dramas', 'kids shows from the 2010s', 'crime series rated 8+'],
}

/** The same on a genre's page, where the genre is already known. */
export const GENRE_SEARCH_EXAMPLES: Record<DiscoverMediaType, readonly string[]> = {
  movie: ['movies from the 90s', 'movies rated 8+', 'movies under 90 minutes'],
  tv: ['shows from the 2000s', 'shows rated 8+', 'shows since 2020'],
}

type Genre = { words: string; label: string; movie?: number; tv?: number }

// TMDB's genres by what people call them. Shows have fewer, some of them joined.
const GENRES: readonly Genre[] = [
  { words: 'science fiction|sci-?fi|sci fi', label: 'Science Fiction', movie: 878, tv: 10765 },
  { words: 'action', label: 'Action', movie: 28, tv: 10759 },
  { words: 'adventures?', label: 'Adventure', movie: 12, tv: 10759 },
  { words: 'animation|animated|cartoons?', label: 'Animation', movie: 16, tv: 16 },
  { words: 'comedy|comedies|funny', label: 'Comedy', movie: 35, tv: 35 },
  { words: 'crime', label: 'Crime', movie: 80, tv: 80 },
  { words: 'documentary|documentaries', label: 'Documentary', movie: 99, tv: 99 },
  { words: 'dramas?', label: 'Drama', movie: 18, tv: 18 },
  { words: 'family', label: 'Family', movie: 10751, tv: 10751 },
  { words: "kids?'?|children'?s?", label: 'Kids', movie: 10751, tv: 10762 },
  { words: 'fantasy', label: 'Fantasy', movie: 14, tv: 10765 },
  { words: 'historical|history', label: 'History', movie: 36 },
  { words: 'horror|scary', label: 'Horror', movie: 27 },
  { words: 'musicals?', label: 'Music', movie: 10402 },
  { words: 'mystery|mysteries', label: 'Mystery', movie: 9648, tv: 9648 },
  { words: 'reality', label: 'Reality', tv: 10764 },
  { words: 'romance|romantic', label: 'Romance', movie: 10749 },
  { words: 'thrillers?', label: 'Thriller', movie: 53 },
  { words: 'war', label: 'War', movie: 10752, tv: 10768 },
  { words: 'westerns?', label: 'Western', movie: 37, tv: 37 },
]

const LANGUAGES = new Map(Object.entries({
  arabic: 'ar', chinese: 'zh', danish: 'da', dutch: 'nl', english: 'en', french: 'fr', german: 'de', hindi: 'hi', italian: 'it', japanese: 'ja',
  korean: 'ko', norwegian: 'no', polish: 'pl', portuguese: 'pt', russian: 'ru', spanish: 'es', swedish: 'sv', thai: 'th', turkish: 'tr',
}))

const NOUNS = { movie: { many: /^(?:movies|films)\b/, one: /^(?:movie|film)\b/ }, tv: { many: /^(?:tv )?(?:shows|series)\b/, one: /^(?:tv )?show\b|^tv\b/ } }
const FILLER = /^(?:and|&|the|from|in|a|an|with)(?= |$)/
const YEAR = '(19\\d\\d|20\\d\\d)'

type Found = { length: number; parts: string[]; filters?: DiscoverBrowseQuery; topic?: string }

const decade = (digits: string) => {
  const start = digits.length === 4 ? Number(digits) : Number(digits) + (Number(digits) >= 30 ? 1900 : 2000)
  return { from: `${start}-01-01`, to: `${start + 9}-12-31`, label: `${start}s` }
}
const years = (from?: number, to?: number): DiscoverBrowseQuery => ({ ...(from ? { from: `${from}-01-01` } : {}), ...(to ? { to: `${to}-12-31` } : {}) })

const genreAt = (text: string) => {
  for (const genre of GENRES) {
    const length = new RegExp(`^(?:${genre.words})(?= |$)`).exec(text)?.[0].length
    if (length) return { genre, length }
  }
  return null
}

/** "no horror or anime": every kind left out in a row. */
const leftOut = (text: string, type: DiscoverMediaType): Found | null => {
  let length = /^(?:no|without|not) /.exec(text)?.[0].length ?? 0
  if (!length) return null
  const found: Found = { length: 0, parts: [], filters: {} }
  for (;;) {
    const rest = text.slice(length)
    const at = genreAt(rest), id = at?.genre[type]
    if (/^anime(?= |$)/.test(rest)) {
      found.filters = { ...found.filters, anime: 'hide' }
      found.parts.push('no Anime')
      length += 5
    } else if (at && id) {
      found.filters = { ...found.filters, exclude_genres: [...(found.filters?.exclude_genres ?? []), id] }
      found.parts.push(`no ${at.genre.label}`)
      length += at.length
    } else break
    found.length = length
    length += /^ (?:or|and|no) /.exec(text.slice(length))?.[0].length ?? 1
  }
  return found.length ? found : null
}

/** Words that hardly ever belong to a title, so they count after one too. */
const plainly = (text: string, type: DiscoverMediaType): Found | null => {
  const read = (pattern: string) => new RegExp(`^${pattern}(?= |$)`).exec(text)
  let m = read(`(?:from |in |of )?(?:the )?'?((?:19|20)?\\d0)'?s`)
  if (m) {
    const { label, ...dates } = decade(m[1])
    return { length: m[0].length, parts: [label], filters: dates }
  }
  m = read(`(?:from |between )?${YEAR} ?(?:to|and|-|–) ?${YEAR}`)
  if (m) {
    const [from, to] = [Number(m[1]), Number(m[2])].sort((x, y) => x - y)
    return { length: m[0].length, parts: [`${from} to ${to}`], filters: years(from, to) }
  }
  m = read(`(from|after|since|before|until) ${YEAR}`)
  if (m) {
    const year = Number(m[2])
    const [filters, part] = m[1] === 'from' ? [years(year, year), `${year}`] : m[1] === 'after' ? [years(year + 1), `after ${year}`]
      : m[1] === 'since' ? [years(year), `since ${year}`] : m[1] === 'before' ? [years(undefined, year - 1), `before ${year}`] : [years(undefined, year), `until ${year}`]
    return { length: m[0].length, parts: [part], filters }
  }
  m = read('(?:(?:rated|rating|score|scored) (?:above |over |at least )?(10|[1-9](?:\\.\\d)?)\\+?|(10|[1-9](?:\\.\\d)?)\\+)')
  if (m) return { length: m[0].length, parts: [`score ${m[1] ?? m[2]}+`], filters: { score_min: Number(m[1] ?? m[2]) } }
  return leftOut(text, type)
}

const described = (text: string, type: DiscoverMediaType): Found | null => {
  if (/^anime(?= |$)/.test(text)) return { length: 5, parts: ['Anime'], filters: { anime: 'only' } }
  const romcom = /^rom-?coms?(?= |$)/.exec(text)
  if (romcom && type === 'movie') return { length: romcom[0].length, parts: ['Romance', 'Comedy'], filters: { genres: [10749, 35] } }
  const at = genreAt(text)
  if (at) {
    const id = at.genre[type]
    // A genre shows don't have is looked up as what they're about.
    return id ? { length: at.length, parts: [at.genre.label], filters: { genres: [id] } } : { length: at.length, parts: [], topic: at.genre.label.toLowerCase() }
  }
  const word = /^[^ ]+/.exec(text)?.[0] ?? ''
  const language = LANGUAGES.get(word)
  if (language) return { length: word.length, parts: [`in ${word[0].toUpperCase()}${word.slice(1)}`], filters: { language: [language] } }
  const length = /^(under|less than|over|more than) (\d{1,3}) ?(minutes|mins?|hours?|hrs?)(?= |$)/.exec(text)
  if (length) {
    const minutes = Number(length[2]) * (length[3].startsWith('h') ? 60 : 1)
    const longest = length[1] === 'under' || length[1] === 'less than'
    return minutes > 0 && minutes <= 400 ? { length: length[0].length, parts: [`${longest ? 'up to' : 'at least'} ${minutes} min`], filters: longest ? { runtime_max: minutes } : { runtime_min: minutes } } : null
  }
  const year = new RegExp(`^${YEAR}(?= |$)`).exec(text)
  return year ? { length: 4, parts: [year[1]], filters: years(Number(year[1]), Number(year[1])) } : null
}

const LISTS = ['genres', 'exclude_genres', 'keywords', 'language'] as const

/** Both sets of filters; where they disagree, the second one counts. */
export const mergeFilters = (first: DiscoverBrowseQuery, second: DiscoverBrowseQuery): DiscoverBrowseQuery => {
  const merged = { ...first, ...second }
  // Dates belong together: half of a picked range means nothing beside a described one.
  if (second.from || second.to) Object.assign(merged, { from: second.from, to: second.to, release: second.release })
  for (const key of LISTS) {
    const list = [...new Set<number | string>([...(first[key] ?? []), ...(second[key] ?? [])])].slice(0, 20)
    if (list.length) Object.assign(merged, { [key]: list })
  }
  // Typed genres are all meant, also beside picked ones, unless it said "or".
  if (second.genres) merged.genre_match = first.genres?.some((id) => !second.genres?.includes(id)) ? 'all' : second.genre_match
  if (second.exclude_genres) merged.genres = merged.genres?.filter((id) => !second.exclude_genres?.includes(id))
  if (second.genres) merged.exclude_genres = merged.exclude_genres?.filter((id) => !second.genres?.includes(id))
  for (const key of Object.keys(merged) as (keyof DiscoverBrowseQuery)[]) {
    const value = merged[key]
    if (value === undefined || (key === 'genre_match' && (merged.genres?.length ?? 0) < 2) || (Array.isArray(value) && !value.length)) delete merged[key]
  }
  return merged
}

/**
 * Reads typed words as a description of titles, or gives null when they are
 * more likely a title: a single genre ("Family"), "Scary Movie", or anything
 * with words it doesn't know, unless a plain phrase follows them ("batman
 * from the 80s").
 */
export const describeTitles = (typed: string, type: DiscoverMediaType): DescribedTitles | null => {
  const text = typed.toLowerCase().replace(/[’‘]/g, "'").replace(/[,.;](?= |$)/g, ' ').replace(/\s+/g, ' ').trim()
  const parts: string[] = []
  let filters: DiscoverBrowseQuery = {}, about = '', name = '', many = false, plain = true, either = false, joined = false, at = 0
  const next = (length: number) => {
    at += length
    while (text[at] === ' ') at++
  }
  const add = (found: Found) => {
    filters = mergeFilters(filters, found.filters ?? {})
    if (joined && found.filters?.genres) parts.push(`${parts.pop()} or ${found.parts[0]}`, ...found.parts.slice(1))
    else parts.push(...found.parts)
    joined = false
    next(found.length)
  }
  let aboutOn = false
  while (at < text.length) {
    const rest = text.slice(at)
    const certain = plainly(rest, type)
    if (certain) {
      add(certain)
      aboutOn = false
      continue
    }
    const word = /^[^ ]+/.exec(rest)?.[0] ?? ''
    if (aboutOn) {
      about = `${about} ${word}`.trim()
      next(word.length)
      continue
    }
    if (name && parts.length) return null
    if (!name && word === 'about' && rest.length > 6) {
      if (about) return null
      aboutOn = true
      next(word.length)
      continue
    }
    const found = name ? null : described(rest, type)
    if (found?.topic) {
      if (about) return null
      about = found.topic
    }
    if (found) {
      plain = false
      add(found)
      continue
    }
    const nouns = NOUNS[type]
    const noun = nouns.many.exec(rest)?.[0] ?? nouns.one.exec(rest)?.[0]
    if (!name && noun) {
      many ||= nouns.many.test(rest)
      plain = false
      next(noun.length)
      continue
    }
    if (!name && parts.length + about.length > 0 && FILLER.test(rest)) {
      next(word.length)
      continue
    }
    // "action or family": one of the genres is enough.
    if (!name && filters.genres && /^or /.test(rest) && described(rest.slice(3), type)?.filters?.genres) {
      either = joined = true
      next(2)
      continue
    }
    // A word it doesn't know starts a title, but only at the beginning.
    if (parts.length || about || many) return null
    name = text.slice(0, at + word.length)
    plain = true
    next(word.length)
  }
  if (name) {
    if (!parts.length || !plain) return null
    // The title is everything before the first plain phrase, as it was typed.
    name = name.replace(type === 'movie' ? / (?:movies|films)$/ : / (?:tv )?(?:shows|series)$/, '')
    return { filters, parts, name }
  }
  if (either) delete filters.genre_match
  else if (filters.genres && filters.genres.length > 1) filters.genre_match = 'all'
  if (about) parts.push(`about ${about}`)
  if (!parts.length || (parts.length < 2 && !many && !either)) return null
  return { filters, parts, ...(about ? { topic: about } : {}) }
}

/** The keyword that names a topic best: the same word, or it in the singular, before anything else found. */
export const topicKeyword = (topic: string, found: readonly { id: number; name: string }[]) => {
  const names = [topic, topic.replace(/s$/, ''), topic.replace(/ies$/, 'y')]
  return (names.map((name) => found.find((k) => k.name.toLowerCase() === name)).find(Boolean) ?? found[0])?.id ?? null
}
