import type { DiscoverStreamingService } from './discover'

/**
 * The streaming services with a tab under Popular on streaming, in order. TMDB
 * lists some under a different number per country or plan; a title on any of
 * them counts.
 */
export const POPULAR_SERVICES = [
  { id: 'netflix', name: 'Netflix', providers: [8] },
  { id: 'prime-video', name: 'Prime Video', providers: [9, 119] },
  { id: 'apple-tv', name: 'Apple TV', providers: [350] },
  { id: 'disney', name: 'Disney+', providers: [337] },
  { id: 'hulu', name: 'Hulu', providers: [15] },
  { id: 'hbo-max', name: 'HBO Max', providers: [1899] },
  { id: 'paramount', name: 'Paramount+', providers: [531, 2303, 2616] },
  { id: 'crunchyroll', name: 'Crunchyroll', providers: [283] },
  { id: 'starz', name: 'Starz', providers: [43] },
  { id: 'peacock', name: 'Peacock', providers: [386, 387] },
  { id: 'tubi', name: 'Tubi', providers: [73] },
]

export type PopularService = typeof POPULAR_SERVICES[number]

/** The ones a country has. */
export const popularServicesIn = (available: readonly Pick<DiscoverStreamingService, 'id'>[]) =>
  POPULAR_SERVICES.filter((service) => available.some(({ id }) => service.providers.includes(id)))
