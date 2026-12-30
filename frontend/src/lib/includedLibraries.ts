import { serverLayout } from './serverLibraryLayout'

export type IncludedLibrary = { name: string; library_type: string | null; item_count: number | null }
export type PlanLibrary = IncludedLibrary & { server_id: number }

export function includedLibrary(value: unknown): IncludedLibrary {
  const l = value as IncludedLibrary
  if (!l || typeof l.name !== 'string' || (l.library_type != null && typeof l.library_type !== 'string') ||
      (l.item_count != null && (!Number.isSafeInteger(l.item_count) || l.item_count < 0))) throw Error('Invalid invitation library')
  return { name: l.name, library_type: l.library_type ?? null, item_count: l.item_count ?? null }
}

export function libraryUnit(service: string, type: string | null): [string, string] {
  const layout = serverLayout(service.toLowerCase())
  if (layout.item[0] !== 'item') return layout.item
  switch (type?.toLowerCase()) {
    case 'movie': case 'movies': return ['movie', 'movies']
    case 'show': case 'shows': case 'tvshows': case 'series': return ['show', 'shows']
    case 'artist': return ['artist', 'artists']
    case 'album': return ['album', 'albums']
    case 'book': case 'books': return ['book', 'books']
    case 'audiobook': case 'audiobooks': return ['audiobook', 'audiobooks']
    default: return layout.item
  }
}
