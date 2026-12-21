'use client'

export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  return (
    <html lang="th">
      <body style={{ fontFamily: 'system-ui, sans-serif', padding: '3rem 1.5rem', maxWidth: 520, margin: '0 auto', lineHeight: 1.7 }}>
        <h1 style={{ fontSize: '1.5rem' }}>เกิดข้อผิดพลาดที่ไม่คาดคิด</h1>
        <p lang="en">Something unexpected happened.</p>
        {error.digest ? <p style={{ fontFamily: 'monospace', fontSize: 12 }}>Ref: {error.digest}</p> : null}
        <button type="button" onClick={reset} style={{ marginTop: 16, padding: '8px 16px' }}>
          ลองอีกครั้ง · Try again
        </button>
      </body>
    </html>
  )
}
