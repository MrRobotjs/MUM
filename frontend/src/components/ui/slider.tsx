import * as React from "react"

import { cn } from "@/lib/utils"

type Range = [number, number]

// Half a thumb's width in pixels: thumb centres stay this far inside each end
// of the track, so a thumb at either end never hangs over the edge.
const THUMB_HALF = 8

/** Rounds to the nearest step from `min`, inside the bounds, without float drift (0.1 + 0.2 is 0.3). */
export function snapToStep(raw: number, min: number, max: number, step: number) {
  const places = (String(step).split(".")[1] ?? "").length
  const snapped = Number((min + Math.round((Math.min(max, Math.max(min, raw)) - min) / step) * step).toFixed(places))
  return Math.min(max, snapped)
}

/** The value under a pointer at `clientX` on a track at `left` that is `width` wide. */
export function valueAtPosition(clientX: number, track: { left: number; width: number }, min: number, max: number, step: number) {
  const inner = Math.max(1, track.width - THUMB_HALF * 2)
  const ratio = Math.min(1, Math.max(0, (clientX - track.left - THUMB_HALF) / inner))
  return snapToStep(min + ratio * (max - min), min, max, step)
}

/** Which thumb a press at `value` takes: the nearer one; on a tie the upper one, unless both sit at the top. */
export function nearestThumb(value: number, [low, high]: Range, max: number): 0 | 1 {
  if (low === high) return value < low || (value === low && low === max) ? 0 : 1
  return Math.abs(value - low) <= Math.abs(value - high) ? 0 : 1
}

/** Moves one thumb, stopping it at the other so the two never cross. */
export function moveThumb([low, high]: Range, index: 0 | 1, next: number): Range {
  return index === 0 ? [Math.min(next, high), high] : [low, Math.max(next, low)]
}

/** The value a key moves to: a step for the arrows, ten for Page Up/Down, an end for Home/End; null for other keys. */
export function keyedValue(key: string, value: number, min: number, max: number, step: number) {
  const moves: Record<string, number> = {
    ArrowRight: value + step, ArrowUp: value + step, ArrowLeft: value - step, ArrowDown: value - step,
    PageUp: value + step * 10, PageDown: value - step * 10, Home: min, End: max,
  }
  return key in moves ? snapToStep(moves[key], min, max, step) : null
}

const position = (value: number, min: number, max: number) => {
  const ratio = max > min ? (value - min) / (max - min) : 0
  return `calc(${THUMB_HALF}px + (100% - ${THUMB_HALF * 2}px) * ${ratio})`
}

/**
 * A slider with two thumbs for a range. Dragging takes the nearer thumb and
 * follows the pointer even off the track; `onValueChange` reports each move
 * and `onValueCommit` the final range once the pointer is let go or a key is
 * pressed.
 */
function RangeSlider({ min, max, step, value, labels, valueText = String, onValueChange, onValueCommit, className }: {
  min: number; max: number; step: number; value: Range; labels: [string, string]; valueText?: (value: number) => string
  onValueChange: (value: Range) => void; onValueCommit: (value: Range) => void; className?: string
}) {
  const root = React.useRef<HTMLDivElement>(null)
  const thumbs = React.useRef<(HTMLSpanElement | null)[]>([])
  const drag = React.useRef<{ index: 0 | 1; value: Range } | null>(null)

  const update = (index: 0 | 1, next: number, from: Range) => {
    const moved = moveThumb(from, index, next)
    if (moved[0] !== from[0] || moved[1] !== from[1]) onValueChange(moved)
    return moved
  }
  const at = (clientX: number) => {
    const rect = root.current!.getBoundingClientRect()
    return valueAtPosition(clientX, rect, min, max, step)
  }

  const onPointerDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return
    e.preventDefault()
    const next = at(e.clientX)
    const index = nearestThumb(next, value, max)
    e.currentTarget.setPointerCapture(e.pointerId)
    thumbs.current[index]?.focus()
    drag.current = { index, value: update(index, next, value) }
  }
  const onPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const current = drag.current
    if (!current) return
    current.value = update(current.index, at(e.clientX), current.value)
  }
  const onPointerEnd = (e: React.PointerEvent<HTMLDivElement>) => {
    const current = drag.current
    if (!current) return
    drag.current = null
    if (e.currentTarget.hasPointerCapture(e.pointerId)) e.currentTarget.releasePointerCapture(e.pointerId)
    onValueCommit(current.value)
  }
  const onKeyDown = (index: 0 | 1) => (e: React.KeyboardEvent<HTMLSpanElement>) => {
    const next = keyedValue(e.key, value[index], min, max, step)
    if (next === null) return
    e.preventDefault()
    const moved = moveThumb(value, index, next)
    if (moved[0] === value[0] && moved[1] === value[1]) return
    onValueChange(moved)
    onValueCommit(moved)
  }

  return (
    <div
      ref={root}
      data-slot="slider"
      className={cn("relative flex h-4 w-full cursor-pointer touch-none items-center select-none", className)}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={onPointerEnd}
      onPointerCancel={onPointerEnd}
    >
      <div data-slot="slider-track" className="relative h-1.5 w-full grow overflow-hidden rounded-full bg-muted">
        <div data-slot="slider-range" className="absolute h-full bg-primary"
          style={{ left: position(value[0], min, max), right: `calc(100% - ${position(value[1], min, max)})` }} />
      </div>
      {([0, 1] as const).map((index) => (
        <span
          key={index}
          ref={(el) => { thumbs.current[index] = el }}
          data-slot="slider-thumb"
          role="slider"
          tabIndex={0}
          aria-label={labels[index]}
          aria-valuemin={min}
          aria-valuemax={max}
          aria-valuenow={value[index]}
          aria-valuetext={valueText(value[index])}
          aria-orientation="horizontal"
          onKeyDown={onKeyDown(index)}
          style={{ left: position(value[index], min, max) }}
          className="absolute top-1/2 block size-4 shrink-0 -translate-1/2 rounded-full border border-primary bg-background shadow-sm outline-none transition-[color,box-shadow] hover:ring-[3px] hover:ring-ring/50 focus-visible:ring-[3px] focus-visible:ring-ring/50"
        />
      ))}
    </div>
  )
}

export { RangeSlider }
