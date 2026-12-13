import type { IconDefinition } from '@fortawesome/fontawesome-svg-core'

const fits = new Map<string, number>()

/** Fits the visible artwork inside a circle without changing its proportions. */
export function timelineIconFit(icon: IconDefinition): number {
  const key = `${icon.prefix}:${icon.iconName}`
  const cached = fits.get(key)
  if (cached !== undefined) return cached
  if (typeof document === 'undefined' || typeof Path2D === 'undefined') return 1
  const context = document.createElement('canvas').getContext('2d')
  if (!context) return 1
  const [width, height, , , drawing] = icon.icon
  const paths = (Array.isArray(drawing) ? drawing : [drawing]).map(path => new Path2D(path))
  const side = Math.max(width, height)
  let radius = 0
  // Sampling in SVG coordinates keeps the calculation independent of screen zoom.
  const steps = 128
  for (let y = 0; y < steps; y++) {
    for (let x = 0; x < steps; x++) {
      const px = (x + 0.5) * width / steps
      const py = (y + 0.5) * height / steps
      if (paths.some(path => context.isPointInPath(path, px, py))) {
        radius = Math.max(radius, Math.hypot(px - width / 2, py - height / 2) / side)
      }
    }
  }
  const fit = radius > 0.5 ? 0.5 / radius : 1
  fits.set(key, fit)
  return fit
}
