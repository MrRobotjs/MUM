import { useMemo } from "react"
import { encode } from "uqr"

/** A QR code, always dark on white so every camera reads it. */
export function QrCode({ text, label, className }: { text: string; label: string; className?: string }) {
  const { size, path } = useMemo(() => {
    const { data, size } = encode(text, { ecc: "M", border: 2 })
    // One horizontal run of dark squares per path step.
    let path = ""
    data.forEach((row, y) => {
      for (let x = 0; x < size; x++) {
        const from = x
        while (x < size && row[x]) x++
        if (x > from) path += `M${from} ${y}h${x - from}v1H${from}z`
      }
    })
    return { size, path }
  }, [text])
  return (
    <svg role="img" aria-label={label} viewBox={`0 0 ${size} ${size}`} shapeRendering="crispEdges" className={className}>
      <rect width={size} height={size} rx={1} fill="#fff" />
      <path d={path} fill="#000" />
    </svg>
  )
}
