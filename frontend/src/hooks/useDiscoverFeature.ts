import { useAuth } from '../contexts/AuthContext'
import { discoverFeatureFrom, type DiscoverFeature } from '../lib/discoverSettings'

/** Whether Discover is on and which media types can be requested, in standard quality or in 4K. */
export function useDiscoverFeature(): DiscoverFeature & { allows: (kind: 'movie' | 'tv', fourK?: boolean) => boolean } {
  const { session } = useAuth()
  const feature = discoverFeatureFrom(session?.feature_flags)
  return { ...feature, allows: (kind, fourK = false) => (kind === 'movie' ? (fourK ? feature.movies4K : feature.movies) : (fourK ? feature.tv4K : feature.tv)) }
}
