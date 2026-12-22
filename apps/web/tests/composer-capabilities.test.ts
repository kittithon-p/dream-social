import { describe, expect, it } from 'vitest'

import { capabilityMatrixSchema } from '@/lib/api/content-schemas'
import { thDict } from './dicts'
import { accountGate, canConnectProvider, capabilityGate, formatCapability, formatFor, groupByProvider } from '@/lib/composer/capabilities'

const matrix = capabilityMatrixSchema.parse({
  schema_version: 1,
  verified_at: '2026-12-21',
  capability_keys: ['text', 'image', 'video', 'carousel', 'reels_short', 'stories', 'first_comment'],
  platforms: {
    instagram: {
      display_name: 'Instagram',
      capabilities: {
        text: { status: 'not_supported', reason_th: 'Instagram ต้องมีรูปหรือวิดีโอทุกโพสต์' },
        image: { status: 'supported' },
        stories: { status: 'partial', reason_th: 'Stories ใช้ได้กับบัญชี Business' },
        first_comment: { status: 'supported' },
      },
    },
    youtube: { display_name: 'YouTube', capabilities: { video: { status: 'supported' } } },
    youtube_shorts: { display_name: 'YouTube Shorts', capabilities: { reels_short: { status: 'partial', reason_th: 'แนวตั้ง ≤ 3 นาที' } } },
  },
})

const account = (provider: string, extra: Partial<{ status: 'active' | 'needs_reconnect' | 'disabled'; provider_available: boolean }> = {}) => ({
  provider,
  status: extra.status ?? ('active' as const),
  provider_available: extra.provider_available ?? true,
})

describe('format mapping', () => {
  it('maps content kinds to target formats (YouTube reels → Shorts)', () => {
    expect(formatFor('instagram', 'reel')).toBe('reel')
    expect(formatFor('youtube', 'reel')).toBe('short')
    expect(formatFor('facebook', 'poster')).toBe('feed')
  })

  it('derives the needed capability from format and media', () => {
    expect(formatCapability('feed', [])).toBe('text')
    expect(formatCapability('feed', ['image'])).toBe('image')
    expect(formatCapability('feed', ['image', 'image'])).toBe('carousel')
    expect(formatCapability('feed', ['image', 'video'])).toBe('video')
    expect(formatCapability('short', [])).toBe('reels_short')
    expect(formatCapability('text', [])).toBe('text')
  })
})

describe('capability gating', () => {
  it('blocks unsupported capabilities with the dictionary reason for that platform', () => {
    expect(capabilityGate(matrix, 'instagram', 'text', 'feed', thDict)).toEqual({ level: 'blocked', capability: 'text', reason: thDict.capabilityReasons['instagram.text'] })
  })

  it('warns on partial capabilities and passes supported ones', () => {
    expect(capabilityGate(matrix, 'instagram', 'stories', 'feed', thDict).level).toBe('warning')
    expect(capabilityGate(matrix, 'instagram', 'image', 'feed', thDict).level).toBe('ok')
    expect(capabilityGate(matrix, 'mock', 'anything', 'feed', thDict).level).toBe('ok')
  })

  it('uses the youtube_shorts row for Shorts', () => {
    expect(capabilityGate(matrix, 'youtube', 'reels_short', 'short', thDict)).toMatchObject({ level: 'warning', reason: thDict.capabilityReasons['youtube_shorts.reels_short'] ?? thDict.gates.partial })
  })

  it('blocks missing capability rows', () => {
    expect(capabilityGate(matrix, 'youtube', 'carousel', 'feed', thDict).level).toBe('blocked')
    expect(capabilityGate(null, 'facebook', 'text', 'feed', thDict).level).toBe('blocked')
  })

  it('gates accounts by content, health and provider availability', () => {
    const text = { dict: thDict, matrix, kind: 'feed', mediaKinds: [], hasFirstComment: false }
    expect(accountGate(account('instagram'), text).level).toBe('blocked')
    expect(accountGate(account('instagram'), { ...text, mediaKinds: ['image'] }).level).toBe('ok')
    expect(accountGate(account('instagram', { status: 'needs_reconnect' }), { ...text, mediaKinds: ['image'] }).level).toBe('warning')
    expect(accountGate(account('instagram', { status: 'disabled' }), { ...text, mediaKinds: ['image'] }).level).toBe('blocked')
    expect(accountGate(account('instagram', { provider_available: false }), { ...text, mediaKinds: ['image'] }).level).toBe('blocked')
    expect(accountGate(account('mock', { provider_available: false }), text).level).toBe('ok')
  })

  it('groups accounts in platform order with mock last', () => {
    const groups = groupByProvider([
      { provider: 'mock', display_name: 'M' },
      { provider: 'x', display_name: 'B' },
      { provider: 'facebook', display_name: 'Z' },
      { provider: 'facebook', display_name: 'A' },
    ])
    expect(groups.map((group) => group.provider)).toEqual(['facebook', 'x', 'mock'])
    expect(groups[0]?.accounts.map((a) => a.display_name)).toEqual(['A', 'Z'])
  })

  it('allows connecting only registered real providers', () => {
    expect(canConnectProvider('facebook', ['mock'])).toBe(false)
    expect(canConnectProvider('facebook', ['facebook', 'mock'])).toBe(true)
    expect(canConnectProvider('mock', ['mock'])).toBe(false)
  })
})
