import { requestJson } from '../util/apiClient'
import { RELEASE_STATUSES, localDay, releaseSpan, tidyRelease, type ReleaseDates } from './releaseDates'
import { REQUEST_STAGE_LABELS, parseDownloadStage, requestStage, type DownloadStage, type RequestStage, type RequestStatus } from './requestStage'

export type DiscoverMediaType = 'movie' | 'tv'

export type DiscoverLink = { server_id: number; library_id: number; media_id: number }

/** A server and library that have the title; color is the server's own badge colour, empty for its service's. */
export type DiscoverAvailability = { server: string; service_type: string; color: string; library: string; link: DiscoverLink | null; is_4k: boolean }

/** An open request for the title: its furthest status, the seasons asked for and whether you asked. Requesters' names are never shown. */
/** An open request for a title: mine when you made it, following when you follow someone else's. */
export type DiscoverRequestState = { status: OpenStatus; download_stage: DownloadStage | null; seasons: number[]
  /** Where each of a show's requested seasons stands. */
  season_states: DiscoverSeasonState[]; mine: boolean; following: boolean }
type OpenStatus = Extract<RequestStatus, 'pending' | 'approved' | 'processing'>
export type DiscoverSeasonState = { season_number: number; status: OpenStatus; download_stage: DownloadStage | null }

export type DiscoverTitle = {
  media_type: DiscoverMediaType
  tmdb_id: number
  tvdb_id: number | null
  title: string
  year: number | null
  overview: string
  poster_url: string | null
  availability: DiscoverAvailability[]
  request: DiscoverRequestState | null
  /** The open 4K request; 4K requests are separate from standard ones. */
  request_4k: DiscoverRequestState | null
  /** A media server has the movie in 4K. */
  available_4k: boolean
  /** On the request blocklist; only administrators see blocked titles. */
  blocked: boolean
}

/** Available is true when a media server has every episode of the season; available_4k when it has them in 4K. */
export type DiscoverSeason = { season_number: number; name: string; episode_count: number; air_date: string | null; available: boolean; available_4k: boolean }

export type DiscoverDetails = DiscoverTitle & {
  /** Who described the title: TMDB, or Radarr or Sonarr when TMDB isn't available. */
  source: DiscoverSource
  backdrop_url: string | null
  runtime: number | null
  rating: number | null
  status: string
  genres: string[]
  cast: DiscoverCast[]
  trailer_url: string | null
  imdb_id: string | null
  seasons: DiscoverSeason[]
  tagline: string
  /** A movie's release date or a show's first air date. */
  release_date: string | null
  crew: DiscoverCrew[]
  /** A movie's production companies or a show's networks. */
  studios: string[]
  budget: number | null
  revenue: number | null
  recommendations: DiscoverTitle[]
  /** TMDB's tags for the title. */
  keywords: DiscoverKeyword[]
  /** An ISO 639-1 code such as "en"; empty when unknown. */
  original_language: string
  countries: string[]
  collection: DiscoverCollectionRef | null
  /** Why an administrator blocked it, if they said. */
  blocked_reason: string | null
  /** Subscription services carrying it in the viewer's region. */
  streaming: DiscoverProvider[]
}

export type DiscoverCollectionRef = { id: number; name: string; backdrop_url: string | null }
export type DiscoverProvider = { name: string; logo_url: string | null }

/** A movie series from TMDB, oldest first. */
export type DiscoverCollection = { id: number; name: string; overview: string; poster_url: string | null; backdrop_url: string | null; parts: DiscoverTitle[] }

/** A person's id is 0 when the title came from Radarr or Sonarr, which don't link people. */
export type DiscoverCast = { id: number; name: string; character: string; profile_url: string | null }
export type DiscoverKeyword = { id: number; name: string }
/** One person's job; two directors are two entries. Headline jobs come first. */
export type DiscoverCrew = { id: number; job: string; department: string; name: string; profile_url: string | null }

/** Where results came from: TMDB, or the Radarr and Sonarr servers when TMDB isn't available. */
export type DiscoverSource = 'tmdb' | 'arr'

export type DiscoverSearch = { source: DiscoverSource; page: number; total_pages: number; results: DiscoverTitle[] }

export const MEDIA_TYPE_LABELS: Record<DiscoverMediaType, string> = { movie: 'Movie', tv: 'Show' }

const id = (v: unknown, max = 2147483648): v is number => Number.isSafeInteger(v) && (v as number) > 0 && (v as number) <= max
const text = (v: unknown, max: number): v is string => typeof v === 'string' && v.length <= max
// Image links come from MUM's own picture route only.
/** A signed Discover picture link, as the server makes them. */
export const isDiscoverImage = (v: unknown): v is string => typeof v === 'string' && v.length <= 1024 && v.startsWith('/api/discover/images?')
const image = (v: unknown): v is string | null => v === null || isDiscoverImage(v)
const personId = (v: unknown) => v === 0 || id(v)
const keyword = (k: DiscoverKeyword) => Boolean(k) && id(k.id) && text(k.name, 60) && k.name !== ''
const year = (v: unknown) => v === null || (Number.isSafeInteger(v) && (v as number) >= 1870 && (v as number) <= 2200)

export function parseAvailability(value: unknown): DiscoverAvailability {
  const v = value as DiscoverAvailability
  if (!v || !text(v.server, 1000) || !text(v.library, 1000) || !(typeof v.service_type === 'string' && /^[a-z]{1,40}$/.test(v.service_type)) ||
    !(v.color === '' || (typeof v.color === 'string' && /^#[0-9a-f]{6}$/i.test(v.color))) ||
    (v.link !== null && (!v.link || !id(v.link.server_id, Number.MAX_SAFE_INTEGER) || !id(v.link.library_id, Number.MAX_SAFE_INTEGER) || !id(v.link.media_id, Number.MAX_SAFE_INTEGER))) ||
    typeof v.is_4k !== 'boolean')
    throw Error('Invalid availability')
  return { server: v.server, service_type: v.service_type, color: v.color, library: v.library, link: v.link ? { server_id: v.link.server_id, library_id: v.link.library_id, media_id: v.link.media_id } : null, is_4k: v.is_4k }
}

const openStatus = (v: unknown): v is OpenStatus => v === 'pending' || v === 'approved' || v === 'processing'
const seasonNumber = (n: unknown): n is number => Number.isSafeInteger(n) && (n as number) >= 0 && (n as number) <= 1000

function parseSeasonState(value: unknown): DiscoverSeasonState {
  const v = value as DiscoverSeasonState
  if (!v || !seasonNumber(v.season_number) || !openStatus(v.status)) throw Error('Invalid request state')
  return { season_number: v.season_number, status: v.status, download_stage: parseDownloadStage(v.download_stage) }
}

export function parseRequestState(value: unknown): DiscoverRequestState | null {
  if (value === null || value === undefined) return null
  const v = value as DiscoverRequestState
  if (!openStatus(v.status) || typeof v.mine !== 'boolean' || typeof v.following !== 'boolean' ||
    !Array.isArray(v.seasons) || v.seasons.length > 100 || !v.seasons.every(seasonNumber) ||
    !Array.isArray(v.season_states) || v.season_states.length > 100)
    throw Error('Invalid request state')
  return { status: v.status, download_stage: parseDownloadStage(v.download_stage), seasons: [...v.seasons], season_states: v.season_states.map(parseSeasonState), mine: v.mine, following: v.following }
}

export function parseDiscoverTitle(value: unknown): DiscoverTitle {
  const v = value as DiscoverTitle
  if (!v || (v.media_type !== 'movie' && v.media_type !== 'tv') || !id(v.tmdb_id) || (v.tvdb_id !== null && !id(v.tvdb_id)) || !text(v.title, 300) || v.title === '' ||
    !year(v.year) || !text(v.overview, 2000) || !image(v.poster_url) || !Array.isArray(v.availability) || v.availability.length > 100 || typeof v.available_4k !== 'boolean' ||
    typeof v.blocked !== 'boolean')
    throw Error('Invalid title')
  return { media_type: v.media_type, tmdb_id: v.tmdb_id, tvdb_id: v.tvdb_id, title: v.title, year: v.year, overview: v.overview, poster_url: v.poster_url,
    availability: v.availability.map(parseAvailability), request: parseRequestState(v.request), request_4k: parseRequestState(v.request_4k), available_4k: v.available_4k, blocked: v.blocked }
}

export function parseDiscoverSearch(value: unknown): DiscoverSearch {
  const v = value as DiscoverSearch
  if (!v || (v.source !== 'tmdb' && v.source !== 'arr') || !id(v.page, 500) || !id(v.total_pages, 500) || !Array.isArray(v.results) || v.results.length > 40)
    throw Error('Invalid search results')
  return { source: v.source, page: v.page, total_pages: v.total_pages, results: v.results.map(parseDiscoverTitle) }
}

export function parseDiscoverDetails(value: unknown): DiscoverDetails {
  const v = value as DiscoverDetails
  const base = parseDiscoverTitle(v)
  if ((v.source !== 'tmdb' && v.source !== 'arr') || !image(v.backdrop_url) || (v.runtime !== null && !id(v.runtime, 2000)) || (v.rating !== null && (typeof v.rating !== 'number' || v.rating < 0 || v.rating > 10)) ||
    !text(v.status, 60) || !Array.isArray(v.genres) || v.genres.length > 20 || !v.genres.every((g) => text(g, 60)) ||
    !Array.isArray(v.cast) || v.cast.length > 200 || !v.cast.every((c) => c && personId(c.id) && text(c.name, 120) && text(c.character, 120) && image(c.profile_url)) ||
    !text(v.tagline, 300) || (v.release_date !== null && !(typeof v.release_date === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v.release_date))) ||
    !Array.isArray(v.crew) || v.crew.length > 500 || !v.crew.every((c) => c && personId(c.id) && text(c.job, 60) && c.job !== '' && text(c.department, 60) && text(c.name, 120) && c.name !== '' && image(c.profile_url)) ||
    !Array.isArray(v.studios) || v.studios.length > 5 || !v.studios.every((n) => text(n, 120)) ||
    (v.budget !== null && !id(v.budget, Number.MAX_SAFE_INTEGER)) || (v.revenue !== null && !id(v.revenue, Number.MAX_SAFE_INTEGER)) ||
    !Array.isArray(v.recommendations) || v.recommendations.length > 20 ||
    !Array.isArray(v.keywords) || v.keywords.length > 30 || !v.keywords.every(keyword) ||
    !(v.original_language === '' || (typeof v.original_language === 'string' && /^[a-z]{2}$/.test(v.original_language))) ||
    !Array.isArray(v.countries) || v.countries.length > 5 || !v.countries.every((c) => text(c, 120)) ||
    (v.collection !== null && !(v.collection && id(v.collection.id) && text(v.collection.name, 200) && v.collection.name !== '' && image(v.collection.backdrop_url))) ||
    !Array.isArray(v.streaming) || v.streaming.length > 20 || !v.streaming.every((p) => p && text(p.name, 80) && p.name !== '' && image(p.logo_url)) ||
    (v.trailer_url !== null && !(typeof v.trailer_url === 'string' && /^https:\/\/www\.youtube\.com\/watch\?v=[A-Za-z0-9_-]{6,20}$/.test(v.trailer_url))) ||
    (v.imdb_id !== null && !(typeof v.imdb_id === 'string' && /^tt\d{6,10}$/.test(v.imdb_id))) ||
    (v.blocked_reason !== null && (!v.blocked || !text(v.blocked_reason, 200) || v.blocked_reason === '')) ||
    !Array.isArray(v.seasons) || v.seasons.length > 100 ||
    !v.seasons.every((s) => s && Number.isSafeInteger(s.season_number) && s.season_number >= 0 && s.season_number <= 1000 && text(s.name, 120) &&
      Number.isSafeInteger(s.episode_count) && s.episode_count >= 0 && typeof s.available === 'boolean' && typeof s.available_4k === 'boolean' && (s.air_date === null || (typeof s.air_date === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(s.air_date)))))
    throw Error('Invalid title details')
  return { ...base, source: v.source, backdrop_url: v.backdrop_url, runtime: v.runtime, rating: v.rating, status: v.status, genres: [...v.genres], cast: v.cast.map((c) => ({ id: c.id, name: c.name, character: c.character, profile_url: c.profile_url })),
    trailer_url: v.trailer_url, imdb_id: v.imdb_id, seasons: v.seasons.map((s) => ({ season_number: s.season_number, name: s.name, episode_count: s.episode_count, air_date: s.air_date, available: s.available, available_4k: s.available_4k })),
    tagline: v.tagline, release_date: v.release_date, crew: v.crew.map((c) => ({ id: c.id, job: c.job, department: c.department, name: c.name, profile_url: c.profile_url })), studios: [...v.studios], budget: v.budget, revenue: v.revenue,
    recommendations: v.recommendations.map(parseDiscoverTitle), keywords: v.keywords.map((k) => ({ id: k.id, name: k.name })), original_language: v.original_language, countries: [...v.countries],
    collection: v.collection ? { id: v.collection.id, name: v.collection.name, backdrop_url: v.collection.backdrop_url } : null,
    streaming: v.streaming.map((p) => ({ name: p.name, logo_url: p.logo_url })), blocked_reason: v.blocked_reason }
}

export function parseDiscoverCollection(value: unknown): DiscoverCollection {
  const v = value as DiscoverCollection
  if (!v || !id(v.id) || !text(v.name, 200) || v.name === '' || !text(v.overview, 2000) || !image(v.poster_url) || !image(v.backdrop_url) || !Array.isArray(v.parts) || v.parts.length > 40)
    throw Error('Invalid collection')
  return { id: v.id, name: v.name, overview: v.overview, poster_url: v.poster_url, backdrop_url: v.backdrop_url, parts: v.parts.map(parseDiscoverTitle) }
}

/** The search text as the server accepts it, or null when there's nothing to search. */
export function searchText(input: string): string | null {
  const query = input.trim()
  return query === '' || [...query].length > 200 ? null : query
}

/** The search in an address; a typed link may carry a title like 1989 as a number. */
export const addressSearch = (v: unknown) => (typeof v === 'number' || typeof v === 'string' ? searchText(String(v)) : null)

export const discoverSearchPath = (query: string, page: number, type?: DiscoverMediaType) => `/api/discover/search?${new URLSearchParams({ query, page: String(page), ...(type ? { type } : {}) })}`
export const discoverDetailsPath = (title: Pick<DiscoverTitle, 'media_type' | 'tmdb_id'> & { tvdb_id?: number | null }, region: string) => {
  const search = new URLSearchParams({ region })
  if (title.media_type === 'tv' && title.tvdb_id) search.set('tvdb', String(title.tvdb_id))
  return `/api/discover/${title.media_type}/${title.tmdb_id}?${search}`
}
export const discoverCollectionPath = (id: number) => `/api/discover/collection/${id}`
export const discoverKeywordPath = (keyword: number, type: DiscoverMediaType, page: number) => `/api/discover/keyword/${keyword}?${new URLSearchParams({ type, page: String(page) })}`
export const discoverPersonPath = (person: number) => `/api/discover/person/${person}`
export const discoverSeasonPath = (show: Pick<DiscoverTitle, 'tmdb_id' | 'tvdb_id'>, season: number) =>
  `/api/discover/tv/${show.tmdb_id}/season/${season}${show.tvdb_id ? `?tvdb=${show.tvdb_id}` : ''}`

/** One episode of a season; available when a media server has it. */
export type DiscoverEpisode = { episode_number: number; name: string; overview: string; air_date: string | null; runtime: number | null; still_url: string | null; available: boolean }
export type DiscoverSeasonDetails = { season_number: number; name: string; overview: string; air_date: string | null; episodes: DiscoverEpisode[] }

const date = (v: unknown) => v === null || (typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v))

export function parseDiscoverSeason(value: unknown): DiscoverSeasonDetails {
  const v = value as DiscoverSeasonDetails
  if (!v || !Number.isSafeInteger(v.season_number) || v.season_number < 0 || v.season_number > 1000 || !text(v.name, 120) || !text(v.overview, 2000) || !date(v.air_date) ||
    !Array.isArray(v.episodes) || v.episodes.length > 500 ||
    !v.episodes.every((e) => e && Number.isSafeInteger(e.episode_number) && e.episode_number >= 0 && e.episode_number <= 10000 && text(e.name, 200) && text(e.overview, 2000) &&
      date(e.air_date) && (e.runtime === null || id(e.runtime, 2000)) && image(e.still_url) && typeof e.available === 'boolean'))
    throw Error('Invalid season')
  return { season_number: v.season_number, name: v.name, overview: v.overview, air_date: v.air_date,
    episodes: v.episodes.map((e) => ({ episode_number: e.episode_number, name: e.name, overview: e.overview, air_date: e.air_date, runtime: e.runtime, still_url: e.still_url, available: e.available })) }
}

/** One page of the titles with a tag. */
export type DiscoverKeywordPage = { keyword: DiscoverKeyword; page: number; total_pages: number; results: DiscoverTitle[] }

export function parseDiscoverKeywordPage(value: unknown): DiscoverKeywordPage {
  const v = value as DiscoverKeywordPage
  if (!v || !keyword(v.keyword) || !id(v.page, 500) || !id(v.total_pages, 500) || !Array.isArray(v.results) || v.results.length > 40) throw Error('Invalid tag')
  return { keyword: { id: v.keyword.id, name: v.keyword.name }, page: v.page, total_pages: v.total_pages, results: v.results.map(parseDiscoverTitle) }
}

/** A title on a person's page with their characters or jobs on it. */
export type DiscoverCredit = DiscoverTitle & { role: string }
export type DiscoverPerson = {
  id: number; name: string; biography: string; birthday: string | null; deathday: string | null; place_of_birth: string; known_for_department: string
  also_known_as: string[]; profile_url: string | null; imdb_id: string | null; cast: DiscoverCredit[]; crew: DiscoverCredit[]
  /** Backdrops of the titles shown first, for the page header. */
  backdrops: string[]
}

const credits = (v: unknown): v is DiscoverCredit[] => Array.isArray(v) && v.length <= 200 && v.every((c) => c && text(c.role, 300))

export function parseDiscoverPerson(value: unknown): DiscoverPerson {
  const v = value as DiscoverPerson
  if (!v || !id(v.id) || !text(v.name, 120) || v.name === '' || !text(v.biography, 10000) || !date(v.birthday) || !date(v.deathday) || !text(v.place_of_birth, 200) ||
    !text(v.known_for_department, 60) || !Array.isArray(v.also_known_as) || v.also_known_as.length > 10 || !v.also_known_as.every((n) => text(n, 120)) ||
    !image(v.profile_url) || !(v.imdb_id === null || (typeof v.imdb_id === 'string' && /^nm\d{6,10}$/.test(v.imdb_id))) || !credits(v.cast) || !credits(v.crew) ||
    !Array.isArray(v.backdrops) || v.backdrops.length > 6 || !v.backdrops.every((b) => b !== null && image(b)))
    throw Error('Invalid person')
  const credit = (c: DiscoverCredit): DiscoverCredit => ({ ...parseDiscoverTitle(c), role: c.role })
  return { id: v.id, name: v.name, biography: v.biography, birthday: v.birthday, deathday: v.deathday, place_of_birth: v.place_of_birth, known_for_department: v.known_for_department,
    also_known_as: [...v.also_known_as], profile_url: v.profile_url, imdb_id: v.imdb_id, cast: v.cast.map(credit), crew: v.crew.map(credit), backdrops: [...v.backdrops] }
}

export async function fetchDiscoverKeywordPage(path: string): Promise<DiscoverKeywordPage> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDiscoverKeywordPage(data)
}

export async function fetchDiscoverPerson(path: string): Promise<DiscoverPerson> {
  const { data } = await requestJson<{ data: { person?: unknown } }>(path)
  return parseDiscoverPerson(data?.person)
}

/** "Born September 2, 1964" or "September 2, 1964 – June 1, 2020"; dates are calendar days, read in UTC. */
export function describeLifespan(person: Pick<DiscoverPerson, 'birthday' | 'deathday'>, locale?: string) {
  const day = (iso: string) => new Date(`${iso}T00:00:00Z`).toLocaleDateString(locale, { year: 'numeric', month: 'long', day: 'numeric', timeZone: 'UTC' })
  if (!person.birthday) return null
  return person.deathday ? `${day(person.birthday)} – ${day(person.deathday)}` : `Born ${day(person.birthday)}`
}

export async function fetchDiscoverSeason(path: string): Promise<DiscoverSeasonDetails> {
  const { data } = await requestJson<{ data: { season?: unknown } }>(path)
  return parseDiscoverSeason(data?.season)
}

/** "English" for "en"; the code itself when the browser has no name for it. */
export function languageName(code: string) {
  if (!code) return null
  try {
    return new Intl.DisplayNames(['en'], { type: 'language' }).of(code) ?? code
  } catch {
    return code
  }
}

/** TMDB's 0–10 score as the percentage its site shows. */
export const tmdbScore = (rating: number | null) => (rating === null ? null : `${Math.round(rating * 10)}%`)

/** Links to the title on other sites, for the facts panel. */
export function externalLinks(details: Pick<DiscoverDetails, 'media_type' | 'tmdb_id' | 'tvdb_id' | 'imdb_id' | 'source'>) {
  const links: { label: string; href: string }[] = []
  links.push({ label: 'TMDB', href: `https://www.themoviedb.org/${details.media_type}/${details.tmdb_id}` })
  if (details.imdb_id) links.push({ label: 'IMDb', href: `https://www.imdb.com/title/${details.imdb_id}/` })
  if (details.media_type === 'tv' && details.tvdb_id) links.push({ label: 'TheTVDB', href: `https://thetvdb.com/dereferrer/series/${details.tvdb_id}` })
  links.push({ label: 'Trakt', href: `https://trakt.tv/search/tmdb/${details.tmdb_id}?id_type=${details.media_type === 'tv' ? 'show' : 'movie'}` })
  if (details.media_type === 'movie') links.push({ label: 'Letterboxd', href: `https://letterboxd.com/tmdb/${details.tmdb_id}` })
  return links
}

/** What a title's badge can say: where its request stands, that part of a show is there, or that it's blocked. */
export type TitleStatus = RequestStage | 'partial' | 'blocked'

/** The status pill for an open request. */
export function requestedStatus(state: DiscoverRequestState, prefix = '') {
  const status = requestStage(state)
  return { status, label: `${prefix}${REQUEST_STAGE_LABELS[status]}` }
}

/** The status pills on a title page: whether media servers have all of it or
 * only some seasons, and where an open request stands; 4K has its own. */
export function titleStatuses(details: Pick<DiscoverDetails, 'media_type' | 'availability' | 'request' | 'seasons' | 'request_4k' | 'available_4k' | 'blocked'>) {
  const statuses: { status: TitleStatus; label: string }[] = []
  if (details.blocked) statuses.push({ status: 'blocked', label: 'Blocked' })
  const regular = details.seasons.filter((s) => s.season_number > 0 && s.episode_count > 0)
  if (details.availability.length) {
    const missing = details.media_type === 'tv' && regular.some((s) => !s.available)
    statuses.push(missing ? { status: 'partial', label: 'Partially available' } : { status: 'available', label: 'Available' })
  }
  if (details.request) statuses.push(requestedStatus(details.request))
  const fourK = details.media_type === 'movie' ? details.available_4k : regular.some((s) => s.available_4k)
  if (fourK) statuses.push(details.media_type === 'tv' && regular.some((s) => !s.available_4k) ? { status: 'partial', label: '4K partially available' } : { status: 'available', label: '4K available' })
  if (details.request_4k) statuses.push(requestedStatus(details.request_4k, '4K '))
  return statuses
}

/** The status a poster shows in its corner: on a media server, blocked from requests, or requested and waiting or on its way. */
export function posterStatus(title: Pick<DiscoverTitle, 'availability' | 'request' | 'blocked'>): TitleStatus | null {
  if (title.availability.length) return 'available'
  if (title.blocked) return 'blocked'
  return title.request ? requestStage(title.request) : null
}

/** Whether a poster offers Request: nobody has asked for the title, no media
 * server has it and it isn't blocked. A show with some seasons is requested
 * from its page. */
export const posterRequestable = (title: Pick<DiscoverTitle, 'availability' | 'request' | 'blocked'>) =>
  title.availability.length === 0 && !title.request && !title.blocked

/** "$63,000,000" for a movie's budget or revenue. */
export const describeMoney = (amount: number | null) => (amount ? amount.toLocaleString('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 }) : null)

/** The crew a title page shows under the overview; the rest is on the full crew page. */
export const featuredCrew = (crew: DiscoverCrew[]) => crew.slice(0, 6)

/** The cast in the title page's row; the rest is on the full cast page. */
export const featuredCast = (cast: DiscoverCast[]) => cast.slice(0, 20)

export async function fetchDiscoverSearch(path: string): Promise<DiscoverSearch> {
  const { data } = await requestJson<{ data: unknown }>(path)
  return parseDiscoverSearch(data)
}

export async function fetchDiscoverCollection(path: string): Promise<DiscoverCollection> {
  const { data } = await requestJson<{ data: { collection?: unknown } }>(path)
  return parseDiscoverCollection(data?.collection)
}

export async function fetchDiscoverDetails(path: string): Promise<DiscoverDetails> {
  const { data } = await requestJson<{ data: { title?: unknown; source?: unknown } }>(path)
  return parseDiscoverDetails({ ...(data?.title as object), source: data?.source })
}

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`

/** "2h 16m" for a movie; "60 min episodes" for a show. */
export function describeRuntime(title: Pick<DiscoverDetails, 'media_type' | 'runtime'>) {
  if (!title.runtime) return null
  if (title.media_type === 'tv') return `${title.runtime} min episodes`
  const hours = Math.floor(title.runtime / 60), minutes = title.runtime % 60
  return hours ? `${hours}h${minutes ? ` ${minutes}m` : ''}` : `${minutes}m`
}

/** Seasons without specials (season 0), with their episode count. */
export function describeSeasons(seasons: DiscoverSeason[]) {
  const regular = seasons.filter((s) => s.season_number > 0)
  if (regular.length === 0) return null
  return `${plural(regular.length, 'season')} · ${plural(regular.reduce((sum, s) => sum + s.episode_count, 0), 'episode')}`
}

/** "Available on Plex Home" for the result tiles; null when no server has it. */
export function availabilityLabel(availability: DiscoverAvailability[]) {
  const servers = [...new Set(availability.map((a) => a.server))]
  if (servers.length === 0) return null
  return servers.length === 1 ? `On ${servers[0]}` : `On ${servers.length} servers`
}

/** The rows on Discover, in order. They need TMDB and are hidden without it. */
export const DISCOVER_LISTS = [
  { id: 'trending', title: 'Trending' },
  { id: 'popular-movies', title: 'Popular movies' },
  { id: 'popular-tv', title: 'Popular TV shows' },
  { id: 'upcoming', title: 'Upcoming movies' },
] as const

export type DiscoverListId = typeof DISCOVER_LISTS[number]['id']

export const discoverListPath = (list: DiscoverListId, page = 1) => `/api/discover/lists/${list}?page=${page}`

/** A list's title, or null when there is no such list. */
export const discoverListTitle = (list: string) => DISCOVER_LISTS.find((l) => l.id === list)?.title ?? null

/** Which Discover page the sidebar marks: Movies, TV Shows, Music, or Discover itself for every other Discover page. */
export const discoverNav = (pathname: string) => {
  const inDiscover = pathname === '/discover' || pathname.startsWith('/discover/')
  const movies = inDiscover && /^\/discover\/movies(\/genre\/[^/]+)?\/?$/.test(pathname)
  const tv = inDiscover && /^\/discover\/tv(\/genre\/[^/]+)?\/?$/.test(pathname)
  const music = inDiscover && /^\/discover\/music(\/genre\/[^/]+)?\/?$/.test(pathname)
  return { inDiscover, home: inDiscover && !movies && !tv && !music, movies, tv, music }
}

/** How the Movies and TV Shows pages can be sorted. */
const SORT_IDS = ['popularity-desc', 'popularity-asc', 'release-desc', 'release-asc', 'rating-desc', 'rating-asc', 'title-asc', 'title-desc'] as const
export type DiscoverSort = typeof SORT_IDS[number]

/** The sort menu's choices; a show's release is its first air date. */
export const browseSorts = (type: DiscoverMediaType): { id: DiscoverSort; label: string }[] => {
  const release = type === 'tv' ? 'First Air Date' : 'Release Date'
  return [
    { id: 'popularity-desc', label: 'Popularity Descending' }, { id: 'popularity-asc', label: 'Popularity Ascending' },
    { id: 'release-desc', label: `${release} Descending` }, { id: 'release-asc', label: `${release} Ascending` },
    { id: 'rating-desc', label: 'TMDB Rating Descending' }, { id: 'rating-asc', label: 'TMDB Rating Ascending' },
    { id: 'title-asc', label: 'Title (A-Z) Ascending' }, { id: 'title-desc', label: 'Title (Z-A) Descending' },
  ]
}

/** What the Movies and TV Shows pages keep in their address: the search, the sort and the filters. */
export type DiscoverBrowseQuery = ReleaseDates & {
  /** A search. The sort, and the filters it can't use, wait until it is cleared. */
  q?: string
  /** The search is for exactly these words, even when they read like a description. */
  exact?: true
  sort?: DiscoverSort
  studio?: number
  genres?: number[]; exclude_genres?: number[]; status?: number[]; keywords?: number[]; exclude_keywords?: number[]
  /** Titles must have every genre shown; one is enough otherwise. */
  genre_match?: 'all'
  /** Only anime, or none; TMDB has no genre for it. */
  anime?: 'only' | 'hide'
  language?: string[]
  rating?: string[]
  runtime_min?: number; runtime_max?: number
  score_min?: number; score_max?: number
  votes_min?: number; votes_max?: number
  providers?: number[]
  /** The country the streaming services are for, when it isn't the viewer's. */
  watch_region?: string
}

/** The query's keys in the order they are sent; Out now and Upcoming are sent as dates. */
const BROWSE_KEYS = ['sort', 'from', 'to', 'studio', 'genres', 'exclude_genres', 'anime', 'status', 'keywords', 'exclude_keywords', 'language', 'rating',
  'runtime_min', 'runtime_max', 'score_min', 'score_max', 'votes_min', 'votes_max', 'providers'] as const

/** The filters a search can use, because TMDB says enough about each title it finds. */
const SEARCH_KEYS = ['from', 'to', 'release', 'genres', 'genre_match', 'exclude_genres', 'anime', 'language', 'score_min', 'score_max', 'votes_min', 'votes_max'] as const

/** Anime among the genres to pick from, by TMDB's keyword for it. */
export const ANIME = { id: 210024, name: 'Anime' }

const browseDate = (v: unknown): v is string => typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(Date.parse(`${v}T00:00:00Z`)) && new Date(`${v}T00:00:00Z`).toISOString().startsWith(v)
const browseList = (v: unknown, limit: number, valid: (n: number) => boolean): number[] | undefined => {
  const parts = Array.isArray(v) ? v : typeof v === 'string' ? v.split(',') : typeof v === 'number' ? [v] : null
  if (!parts || parts.length === 0 || parts.length > limit) return undefined
  const list = parts.map((p) => (typeof p === 'string' && /^\d+$/.test(p) ? Number(p) : p))
  return list.every((n) => typeof n === 'number' && Number.isSafeInteger(n) && valid(n)) ? list as number[] : undefined
}
const browseNumber = (v: unknown, valid: (n: number) => boolean) => {
  const n = typeof v === 'string' && v.trim() !== '' ? Number(v) : v
  return typeof n === 'number' && Number.isFinite(n) && valid(n) ? n : undefined
}
const tmdbID = (n: number) => n > 0 && n <= 2147483648
const browseRating = (v: unknown): v is string => typeof v === 'string' && /^[A-Za-z0-9+-]{1,8}$/.test(v)
// A typed link may carry a rating like 12 as a number.
const ratingText = (v: unknown) => (typeof v === 'number' && Number.isInteger(v) && v >= 0 ? String(v) : v)
/** A list of codes from the address, kept only when every one is valid. */
const browseCodes = (v: unknown, limit: number, valid: (code: unknown) => code is string): string[] | undefined => {
  const parts = Array.isArray(v) ? v : typeof v === 'string' ? v.split(',') : typeof v === 'number' ? [v] : null
  if (!parts || parts.length === 0 || parts.length > limit) return undefined
  const codes = parts.map(ratingText)
  return codes.every(valid) ? [...new Set(codes)] : undefined
}
const languageCode = (v: unknown): v is string => typeof v === 'string' && /^[a-z]{2}$/.test(v)

/**
 * Reads the address's query, keeping only valid values. A number range that
 * runs high to low is dropped; a To date before From drops To. Given a type,
 * filters the other type has (studio for movies, status for TV shows) are dropped.
 */
export const browseSearch = (search: Record<string, unknown>, type?: DiscoverMediaType): DiscoverBrowseQuery => {
  const q: DiscoverBrowseQuery = {}
  const typed = addressSearch(search.q)
  if (typed) q.q = typed
  if (typed && search.exact === true) q.exact = true
  if (search.genre_match === 'all') q.genre_match = 'all'
  if (search.anime === 'only' || search.anime === 'hide') q.anime = search.anime
  if ((SORT_IDS as readonly unknown[]).includes(search.sort)) q.sort = search.sort as DiscoverSort
  if (browseDate(search.from)) q.from = search.from
  if (browseDate(search.to)) q.to = search.to
  if (q.from && q.to && q.from > q.to) delete q.to
  // A status that has run out, such as upcoming titles until a day now past, is dropped.
  const status = RELEASE_STATUSES.find((s) => s.id === search.release)?.id
  if (status && tidyRelease({ ...q, release: status }).release) q.release = status
  const studio = browseList(search.studio, 1, tmdbID)
  if (studio && type !== 'tv') q.studio = studio[0]
  for (const key of ['genres', 'exclude_genres', 'keywords', 'exclude_keywords', 'providers'] as const) {
    const list = browseList(search[key], 20, tmdbID)
    if (list) q[key] = list
  }
  const showStatus = browseList(search.status, 6, (n) => n >= 0 && n <= 5)
  if (showStatus && type !== 'movie') q.status = showStatus
  const language = browseCodes(search.language, 20, languageCode)
  if (language) q.language = language
  const rating = browseCodes(search.rating, 30, browseRating)
  if (rating) q.rating = rating
  if (typeof search.watch_region === 'string' && /^[A-Z]{2}$/.test(search.watch_region)) q.watch_region = search.watch_region
  const ranges = [['runtime', (n: number) => Number.isInteger(n) && n >= 0 && n <= 400], ['votes', (n: number) => Number.isInteger(n) && n >= 0 && n <= 1000000],
    ['score', (n: number) => n >= 0 && n <= 10 && Math.round(n * 10) === n * 10]] as const
  for (const [name, valid] of ranges) {
    const low = browseNumber(search[`${name}_min`], valid)
    const high = browseNumber(search[`${name}_max`], valid)
    if (low !== undefined && high !== undefined && low > high) continue
    if (low !== undefined) q[`${name}_min`] = low
    if (high !== undefined) q[`${name}_max`] = high
  }
  return q
}

/** How many filters are on: every genre, language, service and other pick counts, and each range once; the sort isn't a filter. */
export const countActiveFilters = (q: DiscoverBrowseQuery) => {
  const lists = [q.genres, q.exclude_genres, q.status, q.keywords, q.exclude_keywords, q.language, q.rating, q.providers]
  const single = [['release'], ['from', 'to'], ['studio'], ['anime'], ['runtime_min', 'runtime_max'], ['score_min', 'score_max'], ['votes_min', 'votes_max']] as const
  return lists.reduce((count, list) => count + (list?.length ?? 0), 0) + single.filter((keys) => keys.some((key) => q[key] !== undefined)).length
}

/** Only the filters that work during a search. */
export const searchableFilters = (q: DiscoverBrowseQuery): DiscoverBrowseQuery =>
  Object.fromEntries(SEARCH_KEYS.flatMap((key) => (q[key] === undefined ? [] : [[key, q[key]]])))

/** The query without the filters that work during a search, which leaves the rest for later. */
export const withoutSearchableFilters = (q: DiscoverBrowseQuery): DiscoverBrowseQuery =>
  Object.fromEntries(Object.entries(q).filter(([key]) => !(SEARCH_KEYS as readonly string[]).includes(key)))

/** Sent only when it matters; the server wants every genre unless told otherwise. */
const setGenreMatch = (search: URLSearchParams, { genres, genre_match }: DiscoverBrowseQuery) => {
  if (genres && genres.length > 1 && genre_match !== 'all') search.set('genre_match', 'any')
}

/** A page of what a search finds, narrowed by the filters it can use. */
export const filteredSearchPath = (query: string, page: number, type: DiscoverMediaType, filters: DiscoverBrowseQuery) => {
  const usable = searchableFilters(filters)
  const sent = { ...usable, ...releaseSpan(usable) }
  const search = new URLSearchParams({ query, page: String(page), type })
  for (const key of SEARCH_KEYS) if (key !== 'release' && key !== 'genre_match' && sent[key] !== undefined) search.set(key, String(sent[key]))
  setGenreMatch(search, usable)
  return `/api/discover/search?${search}`
}

/** A page of Movies or TV Shows; content ratings are for the viewer's region, streaming services for the picked country. */
export const discoverBrowsePath = (type: DiscoverMediaType, query: DiscoverBrowseQuery, page: number, region = 'US') => {
  const search = new URLSearchParams()
  const sent = { ...query, ...releaseSpan(query) }
  for (const key of BROWSE_KEYS) {
    const value = sent[key]
    if (value === undefined) continue
    search.set(key, Array.isArray(value) ? value.join(',') : String(value))
  }
  setGenreMatch(search, query)
  if (query.providers && query.watch_region) search.set('watch_region', query.watch_region)
  if (query.rating || query.providers) search.set('region', region)
  search.set('page', String(page))
  return `/api/discover/browse/${type}?${search}`
}

export type DiscoverChoice = { id: number; name: string }
export type DiscoverLanguage = { code: string; name: string }
export type DiscoverRating = { code: string; order: number }
export type DiscoverStreamingService = { id: number; name: string; logo_url: string | null }
export type DiscoverCountry = { code: string; name: string }

const choices = (v: unknown): DiscoverChoice[] => {
  if (!Array.isArray(v) || v.length > 300 || !v.every((c) => c && id(c.id) && text(c.name, 120) && c.name !== '')) throw Error('Invalid choices')
  return v.map((c) => ({ id: c.id, name: c.name }))
}

/** A picture for each genre that has one, by the genre's ID. */
export async function fetchGenrePictures(path: string): Promise<Map<number, string>> {
  const { data } = await requestJson<{ data: { pictures?: unknown } }>(path)
  const v = data?.pictures
  if (!Array.isArray(v) || v.length > 100 || !v.every((p) => p && id(p.id) && image(p.image_url))) throw Error('Invalid genre pictures')
  return new Map(v.flatMap((p) => (p.image_url ? [[p.id, p.image_url]] : [])))
}

/** TMDB's genres with anime after animation. */
export const withAnime = (genres: readonly DiscoverChoice[]) => genres.flatMap((genre) => (genre.name === 'Animation' ? [genre, ANIME] : [genre]))

/** What shows a genre on Movies or TV Shows; anime is a filter of its own. */
export const genreFilter = (genre: number): DiscoverBrowseQuery => (genre === ANIME.id ? { anime: 'only' } : { genres: [genre] })

/** What is typed on a genre's page, kept in its address. */
export const genreSearch = (search: Record<string, unknown>): Pick<DiscoverBrowseQuery, 'q' | 'exact'> => {
  const { q, exact } = browseSearch(search)
  return { ...(q ? { q } : {}), ...(exact ? { exact } : {}) }
}

/** "Comedy Movies"; one of TMDB's genres is already called TV Movie. */
export const genrePageTitle = (type: DiscoverMediaType, genre: string) => (type === 'tv' ? `${genre} TV Shows` : genre === 'TV Movie' ? 'TV Movies' : `${genre} Movies`)

/** A row on a genre's page. */
export type DiscoverGenreRow = {
  id: string
  title: string
  /** What lists everything in the row on Movies or TV Shows; null when no list does. */
  browse: DiscoverBrowseQuery | null
  results: DiscoverTitle[]
}
export type DiscoverGenrePage = { genre: DiscoverChoice; rows: DiscoverGenreRow[] }

/**
 * Movies and TV Shows' best new releases: out in the last year and well rated
 * by enough people. Shows get fewer votes than movies.
 */
export const bestNewReleases = (type: DiscoverMediaType): DiscoverBrowseQuery => ({ from: localDay(-365), release: 'out', score_min: 7, votes_min: type === 'tv' ? 100 : 300 })

/** What a row's name leaves open; the smaller styles speak for themselves. */
export const genreRowNote = (type: DiscoverMediaType, row: string) =>
  ({ trending: 'What people are looking at this week', 'best-new': `Well rated and ${type === 'tv' ? 'started' : 'out'} in the last year`, 'top-rated': 'The highest rated of all time' } as Record<string, string>)[row]

/** A genre's page; the rows' queries are read like an address, so only filters the pages have come through. */
export function parseDiscoverGenre(value: unknown, type: DiscoverMediaType): DiscoverGenrePage {
  const data = value as { genre?: unknown; rows?: unknown } | null
  const [genre] = choices([data?.genre])
  const rows = data?.rows
  if (!Array.isArray(rows) || rows.length > 20 || !rows.every((r) => r && text(r.id, 60) && text(r.title, 120) && (r.browse === null || typeof r.browse === 'object') && Array.isArray(r.results) && r.results.length <= 40)) throw Error('Invalid genre')
  return { genre, rows: rows.map((r) => ({ id: r.id, title: r.title, browse: r.browse && browseSearch({ ...r.browse, genre_match: 'all' }, type), results: r.results.map(parseDiscoverTitle) })) }
}

export async function fetchDiscoverGenre([path, type]: readonly [string, DiscoverMediaType]): Promise<DiscoverGenrePage> {
  return parseDiscoverGenre((await requestJson<{ data: unknown }>(path)).data, type)
}

/** The filters' lookups, each strict about its shape. */
export async function fetchDiscoverChoices(path: string): Promise<DiscoverChoice[]> {
  const { data } = await requestJson<{ data: Record<string, unknown> }>(path)
  return choices(data?.genres ?? data?.companies ?? data?.keywords)
}
export async function fetchDiscoverLanguages(path: string): Promise<DiscoverLanguage[]> {
  const { data } = await requestJson<{ data: { languages?: unknown } }>(path)
  const v = data?.languages
  if (!Array.isArray(v) || v.length > 300 || !v.every((l) => l && typeof l.code === 'string' && /^[a-z]{2}$/.test(l.code) && text(l.name, 60) && l.name !== '')) throw Error('Invalid languages')
  return v.map((l) => ({ code: l.code, name: l.name }))
}
export async function fetchDiscoverCountries(path: string): Promise<DiscoverCountry[]> {
  const { data } = await requestJson<{ data: { regions?: unknown } }>(path)
  const v = data?.regions
  if (!Array.isArray(v) || v.length > 300 || !v.every((c) => c && typeof c.code === 'string' && /^[A-Z]{2}$/.test(c.code) && text(c.name, 80) && c.name !== '')) throw Error('Invalid countries')
  return v.map((c) => ({ code: c.code, name: c.name }))
}
export async function fetchDiscoverRatings(path: string): Promise<DiscoverRating[]> {
  const { data } = await requestJson<{ data: { certifications?: unknown } }>(path)
  const v = data?.certifications
  if (!Array.isArray(v) || v.length > 30 || !v.every((c) => c && browseRating(c.code) && Number.isInteger(c.order))) throw Error('Invalid content ratings')
  return v.map((c) => ({ code: c.code, order: c.order }))
}
export async function fetchDiscoverStreamingServices(path: string): Promise<DiscoverStreamingService[]> {
  const { data } = await requestJson<{ data: { providers?: unknown } }>(path)
  const v = data?.providers
  if (!Array.isArray(v) || v.length > 500 || !v.every((p) => p && id(p.id) && text(p.name, 80) && p.name !== '' && image(p.logo_url))) throw Error('Invalid streaming services')
  return v.map((p) => ({ id: p.id, name: p.name, logo_url: p.logo_url }))
}

/**
 * Where the search box above a page searches: Movies and TV Shows, with their
 * genre pages, search their own kind, and the pages opened from them keep to
 * it. Nothing means all of Discover.
 */
export const searchPlace = (pathname: string, searchIn: unknown): DiscoverMediaType | undefined => {
  if (/^\/discover\/movies(\/|$)/.test(pathname)) return 'movie'
  if (/^\/discover\/tv(\/genre\/.*|\/?)$/.test(pathname)) return 'tv'
  if (/^\/discover\/?$/.test(pathname)) return undefined
  return searchIn === 'movie' || searchIn === 'tv' ? searchIn : undefined
}
