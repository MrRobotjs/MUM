import { useAuth } from '../contexts/AuthContext'
import type { RequestMediaType } from '../lib/requests'
import { discoverFeatureFrom, type DiscoverFeature } from '../lib/discoverSettings'

/** Whether Discover is on and which media types can be requested, in standard quality or in 4K. */
export function useDiscoverFeature(): DiscoverFeature & { allows: (kind: RequestMediaType, fourK?: boolean) => boolean } {
  const { session } = useAuth()
  const feature = discoverFeatureFrom(session?.feature_flags)
  const standard = { movie: feature.movies, tv: feature.tv, album: feature.music }
  const in4K = { movie: feature.movies4K, tv: feature.tv4K, album: false }
  return { ...feature, allows: (kind, fourK = false) => (fourK ? in4K : standard)[kind] }
}
