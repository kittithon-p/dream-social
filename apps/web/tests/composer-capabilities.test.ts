import { describe, expect, it } from 'vitest'

import { capabilityMatrixSchema } from '@/lib/api/content-schemas'
import { thDict } from './dicts'
import { accountGate, canConnectProvider, capabilityGate, formatCapability, formatFor, groupByProvider, withoutFirstComment } from '@/lib/composer/capabilities'
import { commentStopsChoice, emptyComposerState, firstCommentFor, sendsNothing, templatePatch, templateReplaces, type ComposerState, type SavedContent } from '@/lib/composer/payload'
import { composerProblems, unansweredProblems } from '@/lib/forms/content-schemas'

const matrix = capabilityMatrixSchema.parse({
  schema_version: 1,
  verified_at: '2026-12-21',
  capability_keys: ['text', 'image', 'video', 'carousel', 'reels_short', 'stories', 'first_comment'],
  platforms: {
    instagram: {
      display_name: 'Instagram',
      capabilities: {
        text: { status: 'not_supported' },
        image: { status: 'supported' },
        stories: { status: 'partial' },
        first_comment: { status: 'supported' },
      },
    },
    youtube: { display_name: 'YouTube', capabilities: { video: { status: 'supported' } } },
    youtube_shorts: { display_name: 'YouTube Shorts', capabilities: { reels_short: { status: 'partial' } } },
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

describe('first comment', () => {
  it('names the chosen platforms that cannot take one, and claims nothing before the matrix is known', () => {
    expect(withoutFirstComment(matrix, ['instagram', 'youtube', 'mock'], 'feed', thDict)).toEqual(['youtube'])
    expect(withoutFirstComment(matrix, [], 'feed', thDict)).toEqual([])
    // LINE is known without the matrix, nothing is claimed about the others.
    expect(withoutFirstComment(null, ['youtube', 'line_oa'], 'feed', thDict)).toEqual(['line_oa'])
  })

  it('counts only for the accounts that would get it', () => {
    const line = { id: 'a1', provider: 'line_oa' as const }
    const facebook = { id: 'a2', provider: 'facebook' as const }
    const onlyFacebook = { ...emptyComposerState('b'), overrides: { facebook: { first_comment: 'Details here' } } }
    expect(firstCommentFor(onlyFacebook, facebook)).toBe('Details here')
    expect(firstCommentFor(onlyFacebook, line)).toBe('')
    const everyone = { ...onlyFacebook, firstComment: ' Main ', targetOverrides: { a1: { first_comment: 'Own' } } }
    expect(firstCommentFor(everyone, facebook)).toBe('Details here')
    expect(firstCommentFor(everyone, line)).toBe('Own')
    expect(firstCommentFor({ ...everyone, overrides: { facebook: { first_comment: '  ' } } }, facebook)).toBe('Main')
  })
})

describe('a comment written for one platform', () => {
  const line = { id: 'a1', provider: 'line_oa' as const }

  it('does not keep the platform from being chosen again once its tab is gone', () => {
    const state = { ...emptyComposerState('b'), overrides: { line_oa: { first_comment: 'Left over' } } }
    expect(commentStopsChoice(state, line, [])).toBe(false)
    expect(commentStopsChoice(state, line, ['line_oa'])).toBe(true)
    // The main comment is always on the page, so it still counts.
    expect(commentStopsChoice({ ...state, firstComment: 'Main' }, line, [])).toBe(true)
    // The API can say that this platform or this account gets no comment at all.
    expect(commentStopsChoice({ ...state, firstComment: 'Main', overrides: { line_oa: { first_comment: null } } }, line, [])).toBe(false)
    expect(commentStopsChoice({ ...state, firstComment: 'Main', overrides: {}, targetOverrides: { a1: { first_comment: null } } }, line, [])).toBe(false)
  })
})

describe('using a template', () => {
  const template = { body: 'Template', platform_overrides: { x: { caption: 'Short' } } }

  it('asks before it takes away the caption or the text of one platform', () => {
    const empty = emptyComposerState('b')
    expect(templateReplaces(empty, template)).toBe(false)
    expect(templateReplaces({ ...empty, caption: 'Mine' }, template)).toBe(true)
    expect(templateReplaces({ ...empty, overrides: { x: { caption: 'Mine for X' } } }, template)).toBe(true)
    expect(templateReplaces({ ...empty, overrides: { x: { first_comment: 'Comment' } } }, template)).toBe(true)
  })

  it('takes the place of the text of a platform, also with an empty one', () => {
    const state = { ...emptyComposerState('b'), caption: 'Mine', hashtags: ['a'], overrides: { x: { caption: 'Mine for X', first_comment: 'Mine' }, facebook: { caption: 'Stays' } } }
    const patch = templatePatch(state, { body: 'Template', hashtags: ['b'], platform_overrides: { x: { caption: '' }, threads: { caption: 'Short', first_comment: ' ' } } })
    expect(patch).toEqual({ caption: 'Template', hashtags: ['a', 'b'], overrides: { x: {}, facebook: { caption: 'Stays' }, threads: { caption: 'Short' } } })
  })

  it('does not ask when nothing would be lost', () => {
    const state = { ...emptyComposerState('b'), caption: 'Template', overrides: { x: { caption: 'Short' }, facebook: { caption: 'Stays' } } }
    expect(templateReplaces(state, template)).toBe(false)
  })
})

const nothing = (state: ComposerState, base: SavedContent | null = null) =>
  sendsNothing(state, { accounts: [{ id: 'fb', provider: 'facebook' }, { id: 'x', provider: 'x' }, { id: 'ig', provider: 'instagram' }], timeZone: 'Asia/Bangkok', base })

describe('whether an account would get nothing', () => {
  const state = emptyComposerState('b')
  const picture = { assetId: 'm', altText: '', kind: 'image', status: 'ready', url: null, thumbnailUrl: null, name: '' }

  it('takes a text for the platform or for the account as well as the main one', () => {
    expect(nothing({ ...state, accountIds: ['fb'] })).toBe(true)
    expect(nothing({ ...state, accountIds: ['fb'], caption: 'Hi' })).toBe(false)
    expect(nothing({ ...state, accountIds: ['fb'], overrides: { facebook: { caption: 'Hi' } } })).toBe(false)
    expect(nothing({ ...state, accountIds: ['fb'], overrides: { facebook: { caption: '  ' } } })).toBe(true)
    expect(nothing({ ...state, accountIds: ['fb'], targetOverrides: { fb: { caption: 'Hi' } } })).toBe(false)
    expect(nothing({ ...state, accountIds: ['fb'], media: [picture] })).toBe(false)
  })

  it('asks for something for every account', () => {
    expect(nothing({ ...state, accountIds: ['fb', 'x'], overrides: { facebook: { caption: 'Hi' } } })).toBe(true)
    expect(nothing({ ...state, accountIds: ['fb', 'x'], overrides: { facebook: { caption: 'Hi' }, x: { caption: 'Hi' } } })).toBe(false)
  })

  it('counts a link only where it goes out', () => {
    const link = { ...state, linkUrl: 'https://example.com/a' }
    expect([['fb'], ['x'], ['ig']].map((accountIds) => nothing({ ...link, accountIds }))).toEqual([false, false, true])
  })

  it('knows the pictures the API gave to one account', () => {
    const base = { post: {}, version: { media: [{ media_asset_id: 'm', target_social_account_id: 'fb', alt_text: '', position: 0, kind: 'image', status: 'ready', url: null, crop: {} }] } } as unknown as SavedContent
    expect(nothing({ ...state, accountIds: ['fb'] }, base)).toBe(false)
    expect(nothing({ ...state, accountIds: ['fb', 'x'] }, base)).toBe(true)
  })

  it('looks at the main text while no account is chosen', () => {
    expect(nothing(state)).toBe(true)
    expect(nothing({ ...state, caption: 'Hi' })).toBe(false)
  })
})

describe('what a refused submit shows', () => {
  const state = { ...emptyComposerState('b'), caption: 'Hello' }

  it('asks for an account only when the post is sent for approval', () => {
    expect(composerProblems(state, false, thDict, nothing(state))).toEqual({})
    expect(composerProblems(state, true, thDict, nothing(state))).toEqual({ accountIds: thDict.composer.validation.accountsRequired })
    expect(Object.keys(composerProblems({ ...state, caption: ' ' }, true, thDict, nothing({ ...state, caption: ' ' }))).sort()).toEqual(['accountIds', 'caption'])
  })

  it('keeps the message through an autosave until an account is chosen', () => {
    const shown = composerProblems(state, true, thDict, nothing(state))
    expect(unansweredProblems(shown, state, thDict, nothing(state))).toEqual(shown)
    expect(unansweredProblems(shown, { ...state, accountIds: ['a'] }, thDict, nothing({ ...state, accountIds: ['a'] }))).toEqual({})
    expect(unansweredProblems({}, state, thDict, nothing(state))).toEqual({}) // an autosave never brings up a new one
    expect(unansweredProblems({ targets: 'old' }, state, thDict, nothing(state))).toEqual({})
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
