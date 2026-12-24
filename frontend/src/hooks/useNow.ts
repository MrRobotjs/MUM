import { useEffect, useState } from 'react'

/** The time, updated each second while something counts down. */
export const useNow = (counting: boolean) => {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    if (!counting) return
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [counting])
  return now
}
