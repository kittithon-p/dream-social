import { describe, expect, it } from 'vitest'

import {
  capabilitiesResponseSchema,
  mediaAssetSchema,
  notificationsEnvelopeSchema,
  postDetailSchema,
  postPreviewSchema,
  queueResponseSchema,
  socialAccountSchema,
} from '@/lib/api/content-schemas'
import { buildContentInput, composerSignature, emptyComposerState, stateFromDetail } from '@/lib/composer/payload'

const ts = '2026-12-21T03:00:00Z'

const detail = {
  post: {
    id: 'p1',
    brand_id: 'b1',
    campaign_id: null,
    title: 'Sale',
    content_kind: 'feed',
    status: 'DRAFT',
    status_reason: null,
    status_changed_at: ts,
    current_version_id: 'v1',
    approved_version_id: null,
    expires_at: '2026-12-31T16:59:00Z',
    source: 'web',
    duplicated_from: null,
    created_by_type: 'user',
    created_by_user_id: 'u1',
    first_published_at: null,
    lock_version: 3,
    created_at: ts,
    updated_at: ts,
  },
  version: {
    id: 'v1',
    version_no: 2,
    caption: 'สวัสดี',
    first_comment: '',
    link_url: null,
    utm: null,
    hashtags: null,
    platform_overrides: { x: { caption: 'X only' } },
    content_hash: 'abc',
    change_note: '',
    created_by_type: 'user',
    created_by_user_id: 'u1',
    created_at: ts,
    targets: [
      {
        id: 't1',
        post_version_id: 'v1',
        social_account_id: 'a1',
        account_name: 'FB',
        account_username: null,
        publish_mode: 'validate_only',
        provider: 'facebook',
        content_format: 'feed',
        caption: null,
        first_comment: null,
        options: {},
        status: 'DRAFT',
        status_reason: null,
        scheduled_at: null,
        external_post_id: null,
        external_url: null,
        published_at: null,
        attempt_count: 0,
        last_error_code: null,
        last_error_message: null,
      },
    ],
    media: [{ media_asset_id: 'm1', target_social_account_id: null, position: 0, alt_text: 'โปสเตอร์', crop: null, kind: 'image', mime_type: 'image/jpeg', status: 'ready', width: 1080, height: 1350, duration_ms: null }],
  },
  versions: null,
  approvals: [],
  issues: null,
}

describe('content response schemas', () => {
  it('parses a post detail and tolerates JSON nulls for lists', () => {
    const parsed = postDetailSchema.parse(detail)
    expect(parsed.version.hashtags).toEqual([])
    expect(parsed.version.utm).toEqual({})
    expect(parsed.versions).toEqual([])
    expect(parsed.version.targets[0]?.last_attempt).toBeNull()
    expect(parsed.version.media[0]?.url).toBeNull()
  })

  it('falls back on unknown enum values instead of failing the page', () => {
    const parsed = postDetailSchema.parse({ ...detail, post: { ...detail.post, status: 'SOMETHING_NEW' } })
    expect(parsed.post.status).toBe('UNKNOWN')
  })

  it('parses social accounts with optional credential', () => {
    const account = socialAccountSchema.parse({
      id: 'a1',
      brand_id: 'b1',
      provider: 'mock',
      external_account_id: 'mock-1',
      display_name: 'Mock',
      status: 'active',
      publish_mode: 'validate_only',
      capability_flags: null,
      provider_available: true,
      created_at: ts,
      updated_at: ts,
    })
    expect(account.credential).toBeNull()
    expect(account.capability_flags).toEqual({})
  })

  it('parses capabilities, preview, queue, media and notifications envelopes', () => {
    const caps = capabilitiesResponseSchema.parse({
      matrix: { schema_version: 1, verified_at: '2026-12-21', capability_keys: ['text'], platforms: { x: { display_name: 'X', api_version: 'v2', capabilities: { text: { status: 'supported', source: 's' } } } } },
      registered_providers: ['mock'],
    })
    expect(caps.matrix.platforms.x?.capabilities.text?.status).toBe('supported')
    const preview = postPreviewSchema.parse({
      content_hash: 'h',
      blocking: true,
      issues: [{ severity: 'error', code: 'no_targets', reason_th: 'เลือกบัญชี' }],
      targets: [],
    })
    expect(preview.issues[0]?.social_account_id).toBeNull()
    expect(queueResponseSchema.parse({ items: null, pauses: null })).toEqual({ items: [], pauses: [] })
    const media = mediaAssetSchema.parse({ id: 'm', brand_id: 'b', kind: 'image', status: 'ready', created_at: ts, updated_at: ts, variants: { thumbnail: { key: 'k', width: 400, height: 300, url: '/x' } } })
    expect(media.variants.thumbnail?.width).toBe(400)
    expect(notificationsEnvelopeSchema.parse({ data: null, unread_count: 2 })).toEqual({ data: [], unread_count: 2 })
  })
})

describe('composer payload', () => {
  it('builds a create body with formats, compact UTM/overrides and UTC expiry', () => {
    const state = {
      ...emptyComposerState('b1'),
      contentKind: 'reel' as const,
      caption: 'คลิปใหม่',
      utm: { utm_campaign: 'sale24', utm_term: ' ' },
      overrides: { x: { caption: '' }, youtube: { caption: 'YT' } },
      hashtags: ['#Summer', 'summer'],
      accountIds: ['a1', 'a2'],
      expiresAt: '2026-12-31T23:59',
    }
    const body = buildContentInput(state, {
      accounts: [
        { id: 'a1', provider: 'youtube' },
        { id: 'a2', provider: 'instagram' },
      ],
      timeZone: 'Asia/Bangkok',
      mode: 'create',
    })
    expect(body.brand_id).toBe('b1')
    expect(body.targets).toEqual([
      { social_account_id: 'a1', content_format: 'short' },
      { social_account_id: 'a2', content_format: 'reel' },
    ])
    expect(body.utm).toEqual({ utm_campaign: 'sale24' })
    expect(body.platform_overrides).toEqual({ youtube: { caption: 'YT' } })
    expect(body.hashtags).toEqual(['Summer'])
    expect(body.expires_at).toBe('2026-12-31T16:59:00Z')
    expect(body.link_url).toBeNull()
    expect(body.lock_version).toBeUndefined()
  })

  it('omits brand_id on update and sends lock_version', () => {
    const body = buildContentInput(emptyComposerState('b1'), { accounts: [], timeZone: 'Asia/Bangkok', mode: 'update', lockVersion: 4 })
    expect(body.brand_id).toBeUndefined()
    expect(body.lock_version).toBe(4)
  })

  it('restores composer state from a post detail', () => {
    const state = stateFromDetail(postDetailSchema.parse(detail), 'Asia/Bangkok')
    expect(state).toMatchObject({ brandId: 'b1', caption: 'สวัสดี', accountIds: ['a1'], expiresAt: '2026-12-31T23:59' })
    expect(state.overrides).toEqual({ x: { caption: 'X only' } })
    expect(state.media).toHaveLength(1)
    expect(composerSignature(state)).toBe(composerSignature({ ...state, changeNote: 'ignored' }))
  })
})
