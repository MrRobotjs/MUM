import { useEffect, useState } from 'react'
import { cn } from '@/lib/utils'

const picture = 'absolute inset-0 h-full w-full object-cover'

/**
 * The picture behind a title's header: its wide pictures, fading from one to
 * the next when there are several (one stays put when motion is reduced), or its
 * poster, enlarged and blurred, when there are none or none can be loaded. The
 * header needs `relative overflow-hidden`; give this a key per title.
 */
export const HeaderBackdrop = ({ wide, poster }: { wide: (string | null | undefined)[]; poster?: string | null }) => {
  const [turn, setTurn] = useState(0)
  // By position, since the same picture's address changes when a page refreshes.
  const [failed, setFailed] = useState<number[]>([])
  const [posterFailed, setPosterFailed] = useState(false)
  const pictures = wide.flatMap((url, position) => url && !failed.includes(position) ? [{ url, position }] : [])
  const count = pictures.length
  useEffect(() => {
    if (count < 2 || window.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return
    const timer = window.setInterval(() => setTurn((n) => n + 1), 6000)
    return () => window.clearInterval(timer)
  }, [count])
  return (
    <>
      {pictures.map(({ url, position }, i) => (
        <img key={position} src={url} alt="" onError={() => setFailed((positions) => [...positions, position])}
          className={cn(picture, 'transition-opacity duration-1000', i === turn % count ? 'opacity-40' : 'opacity-0')} />
      ))}
      {count === 0 && poster && !posterFailed ? <img src={poster} alt="" onError={() => setPosterFailed(true)} className={cn(picture, 'scale-110 opacity-40 blur-2xl')} /> : null}
      <div className="absolute inset-0 bg-linear-to-t from-surface via-surface/80 to-surface/20" />
    </>
  )
}
