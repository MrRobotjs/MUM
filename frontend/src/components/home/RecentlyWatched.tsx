import type { ReactNode } from 'react'
import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import { playTitle, type HomePlay } from '../../lib/home'
import { PosterGrid } from './PosterGrid'

/** The titles the signed-in person played last. */
export const RecentlyWatched = ({ plays, more }: { plays: HomePlay[]; more?: ReactNode }) => {
  const { formatRelative } = useAccountDisplay()
  return <PosterGrid title="Recently watched" more={more} items={plays.map((play) => {
    const { title, episode } = playTitle(play)
    return { ...play, title, subtitle: episode, when: formatRelative(play.played_at) }
  })} />
}
