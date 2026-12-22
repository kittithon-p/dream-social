/** Direct-to-storage upload (presigned S3 or the API's signed local URL) with progress reporting. */

export const MAX_IMAGE_BYTES = 20 * 1024 * 1024
export const MAX_VIDEO_BYTES = 1024 * 1024 * 1024

export const ACCEPTED_TYPES: Record<string, 'image' | 'video'> = {
  'image/jpeg': 'image',
  'image/png': 'image',
  'image/webp': 'image',
  'image/gif': 'image',
  'video/mp4': 'video',
  'video/quicktime': 'video',
}

export type FileCheck = { ok: true; kind: 'image' | 'video' } | { ok: false; reason: 'type' | 'size' }

export function checkFile(file: { type: string; size: number }): FileCheck {
  const kind = ACCEPTED_TYPES[file.type]
  if (!kind) return { ok: false, reason: 'type' }
  const max = kind === 'image' ? MAX_IMAGE_BYTES : MAX_VIDEO_BYTES
  if (file.size <= 0 || file.size > max) return { ok: false, reason: 'size' }
  return { ok: true, kind }
}

/** Purpose the API stores the file under (posters/, reels/, images/, videos/). */
export function purposeFor(kind: 'image' | 'video', contentKind?: string): 'poster' | 'reel' | 'image' | 'video' {
  if (kind === 'video') return contentKind === 'reel' ? 'reel' : 'video'
  return contentKind === 'poster' ? 'poster' : 'image'
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  const units = ['KB', 'MB', 'GB']
  let value = bytes / 1024
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit += 1
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${units[unit]}`
}

/** PUTs the file with the signed headers, reporting progress 0–1. Rejects on non-2xx or network failure. */
export function putWithProgress(
  url: string,
  file: Blob,
  headers: Record<string, string>,
  onProgress: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    for (const [name, value] of Object.entries(headers)) {
      // Browsers manage these themselves.
      if (['host', 'content-length'].includes(name.toLowerCase())) continue
      xhr.setRequestHeader(name, value)
    }
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(event.loaded / event.total)
    }
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`upload_failed_${xhr.status}`)))
    xhr.onerror = () => reject(new Error('upload_network_error'))
    xhr.onabort = () => reject(new DOMException('Aborted', 'AbortError'))
    signal?.addEventListener('abort', () => xhr.abort(), { once: true })
    xhr.send(file)
  })
}
