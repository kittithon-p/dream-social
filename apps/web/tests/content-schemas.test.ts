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
import { buildContentInput, composerSignature, emptyComposerState, firstCommentFor, sendsNothing, stateFromDetail } from '@/lib/composer/payload'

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
    expect(queueResponseSchema.parse({ items: null, pauses: null })).toEqual({ items: [], pauses: [], has_more: false })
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

  it('keeps what the page does not show when a saved post is edited', () => {
    const raw = structuredClone(detail) as unknown as { post: Record<string, unknown>; version: Record<string, unknown> & { targets: Record<string, unknown>[]; media: Record<string, unknown>[] } }
    // 01:30 comes twice on this night in New York; the page can only show it once, and without the seconds.
    raw.post.expires_at = '2027-11-07T06:30:15Z'
    raw.version.targets = [{ ...raw.version.targets[0], content_format: 'story' }, { ...raw.version.targets[0], id: 't2', social_account_id: 'a2', provider: 'instagram' }]
    raw.version.media = [{ ...raw.version.media[0], crop: { ratio: '4:5' } }, { ...raw.version.media[0], media_asset_id: 'm2', target_social_account_id: 'a2', alt_text: 'own' }]
    const base = postDetailSchema.parse(raw)
    const options = { accounts: [{ id: 'a1', provider: 'facebook' }, { id: 'a2', provider: 'instagram' }], timeZone: 'America/New_York', mode: 'update' as const, lockVersion: 3, base }
    const state = { ...stateFromDetail(base, 'America/New_York'), caption: 'New text' }
    const own = { media_asset_id: 'm2', target_social_account_id: 'a2', alt_text: 'own', position: 0 }
    const shared = { media_asset_id: 'm1', alt_text: 'โปสเตอร์', position: 0, crop: { ratio: '4:5' } }

    const body = buildContentInput(state, options)
    expect(body).not.toHaveProperty('media')
    expect(body.expires_at).toBe('2027-11-07T06:30:15Z')
    expect(body.targets?.map((target) => target.content_format)).toEqual(['story', 'feed'])
    // A check of the text and an overwritten version need all of it.
    expect(buildContentInput(state, { ...options, mode: 'create' }).media).toEqual([shared, own])
    expect(buildContentInput(state, { ...options, overwrite: true }).media).toEqual([shared, own])
    // Other shared pictures leave those of the account alone; without the account its pictures go too.
    expect(buildContentInput({ ...state, media: [] }, options).media).toEqual([own])
    expect(buildContentInput({ ...state, accountIds: ['a1'] }, options).media).toEqual([shared])
    // Another kind of post starts with the usual format, and a new expiry is used as typed.
    expect(buildContentInput({ ...state, contentKind: 'reel', expiresAt: '2027-11-08T10:00' }, options)).toMatchObject({ expires_at: '2027-11-08T15:00:00Z', targets: [{ content_format: 'reel' }, { content_format: 'reel' }] })
    expect(buildContentInput({ ...state, expiresAt: '' }, options).expires_at).toBeNull()
  })

  it('keeps the accounts and platforms that get no text', () => {
    const raw = structuredClone(detail) as unknown as { version: Record<string, unknown> & { targets: Record<string, unknown>[]; media: unknown[] } }
    raw.version.media = []
    raw.version.platform_overrides = { instagram: { caption: '', first_comment: 'own' } }
    raw.version.targets = [{ ...raw.version.targets[0], caption: '', first_comment: '' }, { ...raw.version.targets[0], id: 't2', social_account_id: 'a2', provider: 'instagram', caption: null, first_comment: null }]
    const base = postDetailSchema.parse(raw)
    const options = { accounts: [{ id: 'a1', provider: 'facebook' }, { id: 'a2', provider: 'instagram' }], timeZone: 'UTC', base }
    const state = { ...stateFromDetail(base, 'UTC'), caption: 'New text', firstComment: 'main', hashtags: [], linkUrl: '' }
    const body = buildContentInput(state, { ...options, mode: 'update', lockVersion: 1 })
    expect(body.platform_overrides).toEqual({ instagram: { caption: '', first_comment: 'own' } })
    expect(body.targets?.map((target) => [target.caption, target.first_comment])).toEqual([['', ''], [undefined, undefined]])
    expect([firstCommentFor(state, { id: 'a1', provider: 'facebook' }), firstCommentFor(state, { id: 'a2', provider: 'instagram' })]).toEqual(['', 'own'])
    expect(sendsNothing({ ...state, accountIds: ['a1'] }, options)).toBe(true)
    expect(sendsNothing({ ...state, accountIds: ['a2'] }, options)).toBe(true)
    expect(sendsNothing({ ...state, accountIds: ['a2'], overrides: {} }, options)).toBe(false)
  })

  it('restores composer state from a post detail', () => {
    const state = stateFromDetail(postDetailSchema.parse(detail), 'Asia/Bangkok')
    expect(state).toMatchObject({ brandId: 'b1', caption: 'สวัสดี', accountIds: ['a1'], expiresAt: '2026-12-31T23:59' })
    expect(state.overrides).toEqual({ x: { caption: 'X only' } })
    expect(state.media).toHaveLength(1)
    expect(composerSignature(state)).toBe(composerSignature({ ...state, changeNote: 'ignored' }))
  })
})
