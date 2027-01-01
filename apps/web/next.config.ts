import type { NextConfig } from 'next'

/**
 * API_ORIGIN is read when the config loads. Rewrites are serialized at build time into the standalone
 * output, so Docker builds must pass API_ORIGIN as a build argument. In production Caddy routes /api/*
 * straight to the Go API, so these rewrites only matter for local development.
 */
const apiOrigin = (process.env.API_ORIGIN ?? 'http://localhost:8080').replace(/\/+$/, '')

const securityHeaders = [
  { key: 'X-Content-Type-Options', value: 'nosniff' },
  { key: 'X-Frame-Options', value: 'DENY' },
  { key: 'Referrer-Policy', value: 'strict-origin-when-cross-origin' },
  { key: 'Permissions-Policy', value: 'camera=(), microphone=(), geolocation=(), browsing-topics=()' },
]

const nextConfig: NextConfig = {
  output: 'standalone',
  poweredByHeader: false,
  reactStrictMode: true,
  async redirects() {
    // The page is singular; people type the plural that the API uses.
    return [{ source: '/automations', destination: '/automation', permanent: false }]
  },
  async rewrites() {
    // The discovery document of the MCP server too, which the proxy in front sends to the API as well.
    return [
      { source: '/api/:path*', destination: `${apiOrigin}/api/:path*` },
      { source: '/.well-known/oauth-protected-resource/:path*', destination: `${apiOrigin}/.well-known/oauth-protected-resource/:path*` },
    ]
  },
  async headers() {
    return [{ source: '/:path*', headers: securityHeaders }]
  },
}

export default nextConfig
