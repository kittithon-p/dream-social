/** Minimal, dependency-free user-agent summary for the sessions list (e.g. “Chrome · macOS”). */
export function describeUserAgent(userAgent: string): { label: string; mobile: boolean } {
  const ua = userAgent || ''
  if (!ua) return { label: '', mobile: false }
  const browser = /Edg\//.test(ua)
    ? 'Edge'
    : /OPR\/|Opera/.test(ua)
      ? 'Opera'
      : /Firefox\//.test(ua)
        ? 'Firefox'
        : /Chrome\//.test(ua)
          ? 'Chrome'
          : /Safari\//.test(ua)
            ? 'Safari'
            : /curl\//i.test(ua)
              ? 'curl'
              : ''
  const os = /iPhone|iPad|iPod/.test(ua)
    ? 'iOS'
    : /Android/.test(ua)
      ? 'Android'
      : /Mac OS X|Macintosh/.test(ua)
        ? 'macOS'
        : /Windows/.test(ua)
          ? 'Windows'
          : /Linux/.test(ua)
            ? 'Linux'
            : ''
  const mobile = /Mobi|iPhone|Android/.test(ua)
  const label = [browser, os].filter(Boolean).join(' · ')
  return { label: label || ua.slice(0, 60), mobile }
}
