'use client'

import QRCode from 'qrcode'
import { useMemo } from 'react'

/**
 * Renders a QR code as inline SVG, generated client-side (the otpauth secret never leaves the browser
 * for a third-party renderer). Dark modules on a white quiet zone so scanners work in dark mode too.
 */
export function QrCode({ value, label, size = 192 }: { value: string; label: string; size?: number }) {
  const path = useMemo(() => {
    const qr = QRCode.create(value, { errorCorrectionLevel: 'M' })
    const count = qr.modules.size
    const segments: string[] = []
    for (let row = 0; row < count; row += 1) {
      for (let col = 0; col < count; col += 1) {
        if (qr.modules.data[row * count + col]) segments.push(`M${col + 4} ${row + 4}h1v1h-1z`)
      }
    }
    return { d: segments.join(''), dimension: count + 8 }
  }, [value])

  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${path.dimension} ${path.dimension}`}
      width={size}
      height={size}
      shapeRendering="crispEdges"
      className="rounded-md border border-border"
    >
      <rect width="100%" height="100%" fill="#FFFFFF" />
      <path d={path.d} fill="#1B2138" />
    </svg>
  )
}
