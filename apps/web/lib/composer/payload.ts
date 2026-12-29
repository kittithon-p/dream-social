import type { PostContentInput, PostMediaInput, PostTargetInput } from '@/lib/api/content-endpoints'
import type { ContentKind, PostDetail, SocialAccount, VersionMedia } from '@/lib/api/content-schemas'

import { formatFor } from './capabilities'
import { compactOverrides, normalizeHashtags, overrideFromSaved, overrideToSave, ownOrMain, renderForProvider, UTM_KEYS, type OverrideText, type Utm } from './render'
import { localDateTimeInputToUtc, utcToLocalDateTimeInput } from './schedule'

/** Composer state ⇄ PostContentInput conversion (the body of POST/PATCH /posts and POST /posts/preview). */

export interface ComposerMedia {
  assetId: string
  altText: string
  kind: string
  status: string
  url: string | null
  thumbnailUrl: string | null
  name: string
}

export interface ComposerState {
  brandId: string
  title: string
  contentKind: ContentKind
  caption: string
  firstComment: string
  linkUrl: string
  utm: Utm
  hashtags: string[]
  /** Per-provider overrides (platform tabs). */
  overrides: Record<string, OverrideText>
  /** Per-account overrides kept from existing versions (not edited in the UI, preserved on save). */
  targetOverrides: Record<string, OverrideText>
  /** Provider-specific target options (e.g. Pinterest board_id), preserved on save. */
  targetOptions: Record<string, Record<string, unknown>>
  accountIds: string[]
  media: ComposerMedia[]
  /** datetime-local value (YYYY-MM-DDTHH:MM) in the viewer's time zone; '' = no expiry. */
  expiresAt: string
  campaignId: string
  changeNote: string
}

export function emptyComposerState(brandId = ''): ComposerState {
  return {
    brandId,
    title: '',
    contentKind: 'feed',
    caption: '',
    firstComment: '',
    linkUrl: '',
    utm: {},
    hashtags: [],
    overrides: {},
    targetOverrides: {},
    targetOptions: {},
    accountIds: [],
    media: [],
    expiresAt: '',
    campaignId: '',
    changeNote: '',
  }
}

export function compactUtm(utm: Utm): Record<string, string> {
  const out: Record<string, string> = {}
  for (const key of UTM_KEYS) {
    const value = (utm[key] ?? '').trim()
    if (value) out[key] = value
  }
  return out
}

export interface BuildOptions {
  accounts: ReadonlyArray<Pick<SocialAccount, 'id' | 'provider'>>
  timeZone: string
  mode: 'create' | 'update'
  lockVersion?: number
  /** The saved post the state comes from. It holds what the page does not show, such as pictures of a single account. */
  base?: SavedContent | null
  /** Somebody else's change is overwritten: also send what was not changed here. */
  overwrite?: boolean
}

export type SavedContent = Pick<PostDetail, 'post' | 'version'>

/** The shared pictures of the page and the pictures the API gave to a single account. */
function mediaInput(state: ComposerState, saved: readonly VersionMedia[]): PostMediaInput[] {
  const own = saved.filter((item) => item.target_social_account_id !== null && state.accountIds.includes(item.target_social_account_id))
  return [
    ...state.media.map((item, position) => ({
      media_asset_id: item.assetId,
      alt_text: item.altText.trim(),
      position,
      ...withCrop(saved.find((old) => old.target_social_account_id === null && old.media_asset_id === item.assetId)),
    })),
    ...own.map((item) => ({ media_asset_id: item.media_asset_id, target_social_account_id: item.target_social_account_id, alt_text: item.alt_text, position: item.position, ...withCrop(item) })),
  ]
}

const withCrop = (item: VersionMedia | undefined) => (item && Object.keys(item.crop).length > 0 ? { crop: item.crop } : {})

/** Whether a save would leave the pictures as they are. */
function sameMedia(state: ComposerState, was: ComposerState, saved: readonly VersionMedia[]): boolean {
  const list = (media: readonly ComposerMedia[]) => JSON.stringify(media.map((item) => [item.assetId, item.altText]))
  return list(state.media) === list(was.media) && saved.every((item) => item.target_social_account_id === null || state.accountIds.includes(item.target_social_account_id))
}

/** The platforms of the saved destinations, for when the accounts themselves could not be read. */
export function targetProviders(version: PostDetail['version']): Pick<SocialAccount, 'id' | 'provider'>[] {
  return version.targets.map((target) => ({ id: target.social_account_id, provider: target.provider }))
}

/** Builds the request body. Targets carry an explicit content_format (YouTube reels go out as Shorts). */
export function buildContentInput(state: ComposerState, options: BuildOptions): PostContentInput {
  const { base } = options
  const was = base ? stateFromDetail(base, options.timeZone) : null
  const providerOf = new Map(options.accounts.map((account) => [account.id, account.provider]))
  const targets: PostTargetInput[] = state.accountIds.map((id) => {
    const provider = providerOf.get(id)
    const target: PostTargetInput = { social_account_id: id }
    // A format chosen through the API for one account stays while the kind of the post stays.
    const format = was?.contentKind === state.contentKind ? base?.version.targets.find((old) => old.social_account_id === id)?.content_format : undefined
    if (format && format !== formatFor('', state.contentKind)) target.content_format = format
    else if (provider) target.content_format = formatFor(provider, state.contentKind)
    Object.assign(target, overrideToSave(state.targetOverrides[id] ?? {}))
    const extra = state.targetOptions[id]
    if (extra && Object.keys(extra).length > 0) target.options = extra
    return target
  })
  const body: PostContentInput = {
    title: state.title.trim(),
    content_kind: state.contentKind,
    caption: state.caption,
    first_comment: state.firstComment,
    link_url: state.linkUrl.trim() || null,
    utm: compactUtm(state.utm),
    hashtags: normalizeHashtags(state.hashtags),
    platform_overrides: compactOverrides(state.overrides),
    targets,
    media: mediaInput(state, base?.version.media ?? []),
    // The field shows minutes, and an hour that comes twice in autumn only once: an untouched expiry stays as it was saved.
    expires_at: base && state.expiresAt === was?.expiresAt ? base.post.expires_at : localDateTimeInputToUtc(state.expiresAt, options.timeZone),
    campaign_id: state.campaignId || null,
  }
  if (state.changeNote.trim()) body.change_note = state.changeNote.trim()
  if (options.mode === 'create') body.brand_id = state.brandId
  if (options.mode === 'update' && options.lockVersion !== undefined) body.lock_version = options.lockVersion
  if (options.mode === 'update' && base && was && !options.overwrite && sameMedia(state, was, base.version.media)) delete body.media
  return body
}

/**
 * Whether a chosen account would get nothing at all. Each counts by itself: a text for one platform, or a picture the API
 * gave to one account, is enough for that one. Only Facebook takes a link without a text.
 */
export function sendsNothing(state: ComposerState, options: Omit<BuildOptions, 'mode'>): boolean {
  if (state.accountIds.length === 0) return !state.caption.trim() && state.media.length === 0
  const providerOf = new Map(options.accounts.map((account) => [account.id, account.provider]))
  const media = mediaInput(state, options.base?.version.media ?? [])
  return state.accountIds.some((id) => {
    const provider = providerOf.get(id) ?? ''
    const own = state.targetOverrides[id]?.caption
    const text = renderForProvider({ ...state, caption: ownOrMain(own, state.caption), overrides: own === undefined ? state.overrides : {} }, provider, '')
    const pictures = media.some((item) => !item.target_social_account_id || item.target_social_account_id === id)
    return !text.caption && !pictures && !(provider === 'facebook' && text.linkUrl)
  })
}

/** The chosen campaign was deleted meanwhile: the server refuses the post until the writer chooses again. */
export function campaignIsGone(campaignId: string, query: { isSuccess: boolean; isFetching: boolean; data?: readonly { id: string }[] }): boolean {
  return campaignId !== '' && query.isSuccess && !query.isFetching && !query.data?.some((campaign) => campaign.id === campaignId)
}

/** Composer state of an existing post's current version. */
export function stateFromDetail(detail: SavedContent, timeZone: string): ComposerState {
  const { post, version } = detail
  const targetOverrides: Record<string, OverrideText> = {}
  const targetOptions: Record<string, Record<string, unknown>> = {}
  for (const target of version.targets) {
    if (Object.keys(target.options).length > 0) targetOptions[target.social_account_id] = { ...target.options }
    const own = overrideFromSaved(target)
    if (Object.keys(own).length > 0) targetOverrides[target.social_account_id] = own
  }
  const kinds = ['feed', 'reel', 'story', 'poster', 'carousel', 'video', 'text'] as const
  const kind = (kinds as readonly string[]).includes(post.content_kind) ? (post.content_kind as ContentKind) : 'feed'
  return {
    brandId: post.brand_id,
    title: post.title,
    contentKind: kind,
    caption: version.caption,
    firstComment: version.first_comment,
    linkUrl: version.link_url ?? '',
    utm: { ...version.utm },
    hashtags: [...version.hashtags],
    overrides: Object.fromEntries(Object.entries(version.platform_overrides).map(([provider, value]) => [provider, overrideFromSaved(value)])),
    targetOverrides,
    targetOptions,
    accountIds: Array.from(new Set(version.targets.map((target) => target.social_account_id))),
    media: [...version.media]
      .filter((item) => item.target_social_account_id === null)
      .sort((a, b) => a.position - b.position)
      .map((item) => ({
        assetId: item.media_asset_id,
        altText: item.alt_text,
        kind: item.kind,
        status: item.status,
        url: item.url,
        thumbnailUrl: null,
        name: '',
      })),
    expiresAt: utcToLocalDateTimeInput(post.expires_at, timeZone),
    campaignId: post.campaign_id ?? '',
    changeNote: '',
  }
}

/**
 * The state with the brand the form shows. A preselected brand is not written into the state by anyone, so it has to
 * be filled in before the first save and after it: otherwise the saved post looks edited for ever and cannot be sent.
 */
export function withBrand(state: ComposerState, savedBrandId: string | undefined, fallbackBrandId: string): ComposerState {
  // A saved post keeps the brand it was saved for, whatever the form was first handed.
  const brandId = savedBrandId ?? (state.brandId || fallbackBrandId)
  return brandId === state.brandId ? state : { ...state, brandId }
}

/**
 * Text handed over from elsewhere names a brand. If that brand cannot be written for any more (archived, deleted or
 * not the person's), it is forgotten so that another can be chosen, with everything that belongs to it, as when the
 * person changes the brand. `usable` is null while the brands are unknown.
 */
export function dropUnusableBrand(state: ComposerState, usable: readonly string[] | null): ComposerState {
  if (!state.brandId || usable === null || usable.includes(state.brandId)) return state
  return { ...state, brandId: '', accountIds: [], media: [], campaignId: '' }
}

/**
 * The first comment one account gets when this state is saved: its own text, else its platform's, else the main one.
 * An empty field means "use the main text" here, as in compactOverrides; null means none.
 */
export function firstCommentFor(state: Pick<ComposerState, 'firstComment' | 'overrides' | 'targetOverrides'>, account: Pick<SocialAccount, 'id' | 'provider'>): string {
  return ownOrMain(state.targetOverrides[account.id]?.first_comment, ownOrMain(state.overrides[account.provider]?.first_comment, state.firstComment)).trim()
}

/**
 * Whether a first comment stands in the way of choosing an account. A comment written for one platform is edited in that
 * platform's tab, and the tab is only there while one of its accounts is chosen: it must not keep them from being chosen
 * again, or the comment could never be taken away.
 */
export function commentStopsChoice(state: Pick<ComposerState, 'firstComment' | 'overrides' | 'targetOverrides'>, account: Pick<SocialAccount, 'id' | 'provider'>, chosenProviders: readonly string[]): boolean {
  if (firstCommentFor(state, account) === '') return false
  return chosenProviders.includes(account.provider) || state.firstComment.trim() !== ''
}

/** Whether using a template would take away text that was written here: the caption or the text of one platform. */
export function templateReplaces(state: Pick<ComposerState, 'caption' | 'overrides'>, template: { body: string; platform_overrides: Readonly<Record<string, OverrideText>> }): boolean {
  const lost = (written: string | null | undefined, next: string | null | undefined) => Boolean(written?.trim()) && written !== (next ?? '')
  return (
    lost(state.caption, template.body) ||
    Object.entries(template.platform_overrides).some(([provider, next]) => lost(state.overrides[provider]?.caption, next.caption) || lost(state.overrides[provider]?.first_comment, next.first_comment))
  )
}

/**
 * What using a template changes. Its text for a platform takes the place of the one written here, also when it is empty:
 * a template holds empty texts from fields that were emptied while it was written, and they mean the main text.
 */
export function templatePatch(state: Pick<ComposerState, 'hashtags' | 'overrides'>, template: { body: string; hashtags: readonly string[]; platform_overrides: Readonly<Record<string, OverrideText>> }): Pick<ComposerState, 'caption' | 'hashtags' | 'overrides'> {
  const texts = Object.entries(template.platform_overrides).map(([provider, value]) => [provider, overrideToSave(value)] as const)
  return { caption: template.body, hashtags: normalizeHashtags([...state.hashtags, ...template.hashtags]), overrides: { ...state.overrides, ...Object.fromEntries(texts) } }
}

/** Stable string of everything that is saved (used for dirty detection / autosave). */
export function composerSignature(state: ComposerState): string {
  return JSON.stringify({
    ...state,
    changeNote: undefined,
    media: state.media.map((item) => [item.assetId, item.altText]),
    hashtags: normalizeHashtags(state.hashtags),
    overrides: compactOverrides(state.overrides),
    utm: compactUtm(state.utm),
  })
}

/** True when two signatures differ in what gets approved. The title is only a name: the server keeps the approval and the schedule. */
export function contentChanged(before: string, after: string): boolean {
  const content = (signature: string) => JSON.stringify({ ...(JSON.parse(signature) as ComposerState), title: '' })
  return content(before) !== content(after)
}

/** True when the composer holds anything worth saving, also a text for one platform or a setting of one account only. */
export function hasContent(state: ComposerState): boolean {
  const texts = [state.caption, state.title, state.firstComment, state.linkUrl, state.expiresAt]
  const sets = [compactOverrides(state.overrides), compactUtm(state.utm), ...state.accountIds.map((id) => state.targetOptions[id] ?? {})]
  return texts.some((text) => text.trim() !== '') || state.media.length > 0 || state.hashtags.length > 0 || sets.some((set) => Object.keys(set).length > 0)
}
