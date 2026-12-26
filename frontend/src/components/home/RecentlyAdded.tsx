import { useAccountDisplay } from '../../hooks/useAccountDisplay'
import type { HomeTitle } from '../../lib/home'
import { PosterGrid } from './PosterGrid'

/** The newest titles in the libraries the signed-in person can open. */
export const RecentlyAdded = ({ titles }: { titles: HomeTitle[] }) => {
  const { formatRelative } = useAccountDisplay()
  return <PosterGrid title="Recently added" items={titles.map((title) => ({ ...title, subtitle: title.year ? String(title.year) : null, when: formatRelative(title.added_at) }))} />
}
