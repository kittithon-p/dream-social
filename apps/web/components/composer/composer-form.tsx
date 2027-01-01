'use client'

import { useIsMutating, useMutation, useQueries, useQuery } from '@tanstack/react-query'
import { CalendarClock, Copy, Plus, Save, Send, Zap } from 'lucide-react'
import Link from 'next/link'
import { useRouter, useSearchParams } from 'next/navigation'
import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react'
import { toast } from 'sonner'

import { Glyph } from '@/components/common/glyph'
import { kindIcon } from '@/lib/icons/map'
import { SaveAsTemplate, UseTemplate } from '@/components/templates/composer-templates'
import { useApp, useViewerTimeZone } from '@/components/app/app-context'
import { BottomBar } from '@/components/common/bottom-bar'
import { ConfirmDialog } from '@/components/common/confirm-dialog'
import { Field, FormError } from '@/components/common/field'
import { PageHeader } from '@/components/common/page-header'
import { ErrorState, ForbiddenState, LoadingState } from '@/components/common/states'
import { Waiting } from '@/components/common/waiting'
import { GettingStarted } from '@/components/onboarding/getting-started'
import { useI18n } from '@/components/providers/i18n-provider'
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button, buttonVariants } from '@/components/ui/button'
import { DateTimeField } from '@/components/ui/date-field'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { isApiError } from '@/lib/api/client'
import { contentApi, type PostContentInput } from '@/lib/api/content-endpoints'
import { postPreviewQuery, tiktokCreatorQuery, useCampaigns, useCapabilities, usePost, usePostApprovals, useSocialAccounts, whileBlocked } from '@/lib/api/content-hooks'
import { CONTENT_KINDS, type ContentKind, type MediaAsset, type Post, type PostDetail, type PostVersion, type SocialAccount } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { createOnce, type Unanswered } from '@/lib/composer/create-once'
import { contentIssues, isEngineUnavailable, isVersionConflict, ruleViolations, validationDetails } from '@/lib/composer/errors'
import { buildContentInput, sendsNothing, commentStopsChoice, composerSignature, contentChanged, emptyComposerState, hasContent, stateFromDetail, targetProviders, withBrand, dropUnusableBrand, campaignIsGone, type ComposerMedia, type ComposerState } from '@/lib/composer/payload'
import { isHttpUrl, normalizeHashtags } from '@/lib/composer/render'
import { YOUTUBE_LEVELS, audienceGone, tiktokAudiences } from '@/lib/composer/target-options'
import { formatDateTime, isBuddhistEraInput } from '@/lib/datetime'
import { errorHeadline, errorMessage } from '@/lib/errors'
import { fieldText } from '@/lib/i18n/field-text'
import { withoutFirstComment } from '@/lib/composer/capabilities'
import { composerProblems, unansweredProblems } from '@/lib/forms/content-schemas'
import { useDebouncedValue } from '@/lib/hooks/use-debounced-value'
import { useKeptStep } from '@/lib/hooks/use-kept-step'
import { useSlow } from '@/lib/hooks/use-slow'
import { useLeft } from '@/lib/hooks/use-left'
import { useUnsaved } from '@/lib/hooks/use-unsaved'
import { reviewNote } from '@/lib/pages/post-review'
import { clearPrefill, readPrefill } from '@/lib/pages/prefill'
import { adoptPost, composerTarget, followUrl, INITIAL_COMPOSER_SESSION } from '@/lib/pages/composer-session'
import { cn } from '@/lib/utils'

import { AUTOSAVE_STATUSES, EDITABLE_STATUSES, isApprovedCurrent, releaseNotice, RESET_ON_EDIT_STATUSES, scheduleWaitsFor, sentBySaving, SUBMITTABLE_STATUSES, TIMED_STATUSES } from '../posts/post-labels'
import { ContentIssueList, RuleViolationList } from '../posts/rule-violations'
import { ScheduleDialog, scheduleMutation } from '../posts/schedule-dialog'
import { StatusBadge } from '../posts/status-badge'
import { useInvalidateContent } from '../posts/use-content-invalidate'
import { VersionText } from '../posts/version-text'
import { AccountPicker } from './account-picker'
import { CaptionEditor } from './caption-editor'
import { HashtagInput } from './hashtag-input'
import { HashtagSetsPicker } from './hashtag-sets-picker'
import { LinkSection, useLinkPreview } from './link-section'
import { useMediaUpload } from '../media/use-media-upload'
import { MediaSection, toComposerMedia } from './media-section'
import { AccountSettings, hasAccountSettings } from './account-settings'
import { PinterestBoards } from './pinterest-boards'
import { PreviewPanel } from './preview-panel'
import { WritingHelp } from './writing-help'

interface Saved {
  post: Post
  version: PostVersion
  signature: string
  savedAt: string
  /** The note about the change that went along with the last save or submit. */
  note?: string
}

/** /posts/new[?post=<id>]: the composer. A post created by autosave keeps the same form instance. */
export function ComposerPage() {
  const { dict } = useI18n()
  const { workspaceId, can, brands, brandsQuery } = useApp()
  const params = useSearchParams()
  const postParam = params.get('post')
  const nonce = params.get('n') ?? ''
  const [stored, setSession] = useState(INITIAL_COMPOSER_SESSION)
  const session = followUrl(stored, postParam)
  if (session !== stored) setSession(session)
  const { editingId, formKey } = composerTarget(session, postParam, nonce)
  const onCreated = (postId: string) => setSession((current) => adoptPost(current, postId, nonce))
  const detail = usePost(workspaceId, editingId)
  if (!can('posts.read')) return <ForbiddenState permission="posts.read" />
  // Without a brand there is nothing to write for yet: guide instead of showing a dead form.
  if (!editingId && brandsQuery.isSuccess && !brands.some((brand) => brand.status === 'active')) {
    return (
      <div className="space-y-6">
        <PageHeader title={dict.composer.title} description={dict.composer.subtitle} />
        <GettingStarted current="post" />
      </div>
    )
  }
  if (!editingId && !can('posts.draft')) return <ForbiddenState permission="posts.draft" />
  if (editingId) {
    if (detail.isPending) return <LoadingState label={dict.composer.loadingPost} rows={8} />
    if (unreadable(detail)) return <ErrorState error={detail.error} onRetry={() => void detail.refetch()} />
    return <ComposerForm key={formKey} initialDetail={detail.data} onCreated={onCreated} />
  }
  return <ComposerForm key={formKey} initialDetail={null} onCreated={onCreated} />
}

interface SaveVars {
  snapshot: ComposerState
  base: Saved | null
  lockOverride?: number
  silent?: boolean
  /** The page saving itself while somebody writes: nothing on it shows or locks for that. */
  auto?: boolean
}

type Step = 'save' | 'submit' | 'schedule' | 'publish'

function ComposerForm({ initialDetail, onCreated }: { initialDetail: PostDetail | null; onCreated: (id: string) => void }) {
  const { dict, t, locale } = useI18n()
  const { workspaceId, brands, brandsQuery, selectedBrand, can } = useApp()
  const timeZone = useViewerTimeZone()
  const router = useRouter()
  const left = useLeft()
  const invalidate = useInvalidateContent()
  const activeBrands = brands.filter((brand) => brand.status === 'active')

  const [state, setState] = useState<ComposerState>(() => {
    if (initialDetail) return stateFromDetail(initialDetail, timeZone)
    const prefill = readPrefill()
    const empty = emptyComposerState(prefill?.brandId ?? selectedBrand?.id ?? '')
    return prefill ? { ...empty, caption: prefill.caption, linkUrl: prefill.linkUrl, campaignId: prefill.campaignId ?? '' } : empty
  })
  // Used once: a later new post starts blank.
  useEffect(() => clearPrefill(), [])
  const [saved, setSaved] = useState<Saved | null>(() =>
    initialDetail
      ? { post: initialDetail.post, version: initialDetail.version, signature: composerSignature(stateFromDetail(initialDetail, timeZone)), savedAt: initialDetail.post.updated_at }
      : null,
  )
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [actionError, setActionError] = useState<unknown>(null)
  const [conflict, setConflict] = useState<string | null>(null)
  const [scheduleOpen, setScheduleOpen] = useState(false)
  const [confirm, setConfirm] = useState<'publish' | 'save-reset' | 'submit-reset' | 'schedule-reset' | 'publish-reset' | null>(null)
  const formRef = useRef<HTMLFieldSetElement>(null)
  const summaryRef = useRef<HTMLDivElement>(null)
  const [refused, setRefused] = useState(0)
  const accountsId = useId()
  const reasonId = useId()

  const fallbackBrand = selectedBrand?.id ?? (activeBrands.length === 1 ? (activeBrands[0]?.id ?? '') : '')
  const usableBrands = useMemo(() => (brandsQuery.isSuccess ? brands.filter((brand) => brand.status === 'active').map((brand) => brand.id) : null), [brandsQuery.isSuccess, brands])
  // A saved post keeps its brand; a new one only takes a brand that can still be written for.
  const written = saved ? state : dropUnusableBrand(state, usableBrands)
  // Kept, not only shown: what is chosen for the next brand must not be dropped again.
  if (written !== state) setState(written)
  const view = useMemo<ComposerState>(() => withBrand(written, saved?.post.brand_id, fallbackBrand), [written, saved, fallbackBrand])
  const patch = useCallback((value: Partial<ComposerState>) => setState((current) => ({ ...current, ...value })), [])
  const setMedia = useCallback((updater: (current: ComposerMedia[]) => ComposerMedia[]) => setState((current) => ({ ...current, media: updater(current.media) })), [])
  // Accounts, files and campaigns belong to a brand: from the first one on it no longer follows the top of the page.
  const chosenFor = (value: Partial<ComposerState>) => patch({ brandId: view.brandId, ...value })
  // A file belongs to the brand it was uploaded for: a post of another brand cannot use it.
  const onUploaded = useCallback((asset: MediaAsset) => setState((current) => (current.brandId === asset.brand_id ? { ...current, media: [...current.media, toComposerMedia(asset)] } : current)), [])
  const uploads = useMediaUpload({ brandId: view.brandId || null, contentKind: view.contentKind, onUploaded })
  const uploader = {
    ...uploads,
    upload: (files: File[]) => {
      chosenFor({})
      return uploads.upload(files)
    },
  }

  // Whoever may publish needs no approval; the server decides the same (internal/approval/direct.go).
  const mayPublish = can('posts.publish')
  const canReadAccounts = can('social_accounts.read')
  const accountsQuery = useSocialAccounts(workspaceId, view.brandId || undefined, canReadAccounts && Boolean(view.brandId))
  const capabilities = useCapabilities(workspaceId, canReadAccounts)
  const campaigns = useCampaigns(workspaceId, view.brandId || undefined, Boolean(view.brandId))
  const campaignsLong = useSlow(campaigns.isPending && Boolean(view.campaignId))
  const accounts = useMemo(() => accountsQuery.data ?? [], [accountsQuery.data])
  const selectedAccounts = accounts.filter((account) => view.accountIds.includes(account.id))
  const savedText = (now: string) => (AUTOSAVE_STATUSES.has(now) ? dict.composer.saved : dict.composer.changesSaved)
  const providers = Array.from(new Set(selectedAccounts.map((account) => account.provider)))
  const campaignGone = campaignIsGone(view.campaignId, campaigns)
  const mediaKinds = view.media.map((item) => item.kind)
  // Files the API gave to one account replace the shared ones there; without any file yet it may still become a video.
  const sendsVideo = (accountId: string) => {
    const own = (saved?.version.media ?? []).filter((item) => item.target_social_account_id === accountId).map((item) => item.kind)
    const kinds = own.length > 0 ? own : mediaKinds
    return kinds.length === 0 || kinds.includes('video')
  }

  const status = saved?.post.status ?? 'DRAFT'
  const readOnly = !can('posts.draft') || (saved !== null && !EDITABLE_STATUSES.has(status))
  const resetOnEdit = saved !== null && RESET_ON_EDIT_STATUSES.has(status)
  const approvals = usePostApprovals(workspaceId, saved && (status === 'DRAFT' || status === 'REJECTED') ? saved.post.id : null)
  const note = reviewNote(status, approvals.data?.history ?? [])
  const eraError = isBuddhistEraInput(view.expiresAt)
  // Nothing is saved before it is known that the brand can be written for.
  const autosaveAllowed = !readOnly && !eraError && !brandsQuery.isLoading && (!saved || AUTOSAVE_STATUSES.has(status)) && Boolean(view.brandId)
  const signature = composerSignature(view)
  const dirty = saved ? signature !== saved.signature : hasContent(view)
  // A note is not part of the post, so typing one saves nothing by itself.
  const noteLeft = view.changeNote.trim() !== (saved?.note ?? '')
  useUnsaved((dirty || noteLeft) && !readOnly)
  // Only then does saving give up the approval and the scheduled time.
  const edited = saved !== null && contentChanged(saved.signature, signature)
  const givesUpApproval = resetOnEdit && edited
  const losesTime = edited && TIMED_STATUSES.has(status)
  // A saved version keeps the value its campaign had; only new content takes the one of today.
  const campaignUtm = saved && !edited ? saved.version.campaign_utm : (campaigns.data?.find((campaign) => campaign.id === view.campaignId)?.utm_campaign ?? '')

  // Server-side validation preview (authoritative counts + capability issues).
  const previewBody = useMemo(() => buildContentInput(view, { accounts, timeZone, mode: 'create', base: saved }), [view, accounts, timeZone, saved])
  const debouncedPreviewBody = useDebouncedValue(JSON.stringify(previewBody), 900)
  // Unchanged content is checked as the version that goes out: a draft would be checked with the campaign of today.
  const asSaved = saved !== null && !edited
  const savedPreview = useQuery({ ...postPreviewQuery(workspaceId, saved?.post.id ?? 'none', saved?.version.id ?? 'none'), enabled: asSaved && view.accountIds.length > 0, retry: false, refetchInterval: confirm === 'publish' ? whileBlocked : false })
  const serverPreview = useQuery({
    queryKey: ['workspaces', workspaceId, 'posts', 'preview-draft', debouncedPreviewBody],
    queryFn: ({ signal }) => contentApi.posts.previewDraft(workspaceId, JSON.parse(debouncedPreviewBody) as typeof previewBody, signal),
    // Wait for the debounce to catch up: a stale body (no brand or targets yet) is rejected with 400.
    enabled: !asSaved && can('posts.draft') && Boolean(view.brandId) && view.accountIds.length > 0 && debouncedPreviewBody === JSON.stringify(previewBody),
    placeholderData: (previous) => previous ?? savedPreview.data,
    retry: false,
  })
  const checked = asSaved ? (savedPreview.data ?? serverPreview.data) : serverPreview.data
  const draftExact = serverPreview.isSuccess && !serverPreview.isPlaceholderData && debouncedPreviewBody === JSON.stringify(previewBody)
  const previewExact = asSaved ? savedPreview.data !== undefined || draftExact : draftExact
  const previewFailed = asSaved ? savedPreview.isError && !draftExact : serverPreview.isError && debouncedPreviewBody === JSON.stringify(previewBody)
  const previewExpected = view.accountIds.length > 0 && (asSaved || (can('posts.draft') && Boolean(view.brandId)))
  const unchecked = previewExpected && !previewExact && !previewFailed
  // "Checked" stays on the line up to 1.3s after the text changed: the 900ms before it is sent, during which the line
  // said so already, and the time of a quick answer. Nothing is released by that line: sending, planning and publishing
  // ask the server about the saved version. A first check says "checking" at once, there is nothing it could keep.
  // Once "checking" is said it stays until the text on the page has been checked.
  const checkingLong = useSlow(unchecked, checked === undefined ? 0 : 1300)
  const checking = checkingLong || (unchecked && checked === undefined)
  const checkLine = view.accountIds.length === 0 ? null : checking ? 'checking' : checked && !previewFailed ? 'checked' : null
  const linkPreview = useLinkPreview(view.linkUrl)
  // What TikTok offers each account now; the settings below the accounts show the same answers.
  const tiktokAccounts = readOnly ? [] : selectedAccounts.filter((account) => account.provider === 'tiktok')
  const creators = useQueries({ queries: tiktokAccounts.map((account) => tiktokCreatorQuery(workspaceId, account.id)) })
  // Without it nobody sees who the post is for, so it goes no further than a draft.
  // Platforms without first comments. The saved destinations stand in for accounts that could not be read.
  const unread = (saved?.version.targets ?? []).filter((target) => view.accountIds.includes(target.social_account_id) && !accounts.some((account) => account.id === target.social_account_id))
  const chosenProviders = Array.from(new Set([...providers, ...unread.map((target) => target.provider)]))
  // An account that is not in the list cannot be asked at all.
  const unseen = tiktokAccounts.find((_account, index) => creators[index]?.isPending || (creators[index] && unreadable(creators[index])))?.display_name ?? (readOnly || !canReadAccounts ? undefined : unread.find((target) => target.provider === 'tiktok')?.account_name)
  const noComment = withoutFirstComment(capabilities.data?.matrix, chosenProviders, view.contentKind, dict)

  const accountNames = useMemo(() => {
    const map = new Map<string, string>()
    for (const account of accounts) map.set(account.id, account.display_name)
    for (const target of saved?.version.targets ?? []) map.set(target.id, target.account_name)
    return map
  }, [accounts, saved])

  const askAboutConflict = (error: unknown): boolean => {
    if (!isVersionConflict(error)) return false
    setConflict(isApiError(error) ? (error.details.lock_version ?? '?') : '?')
    return true
  }

  const nothingToSend = (state: ComposerState) => sendsNothing(state, { accounts: [...accounts, ...(saved ? targetProviders(saved.version) : [])], timeZone, base: saved })
  const unanswered = useRef<Unanswered<PostContentInput, ComposerState> | null>(null)
  const save = useMutation({
    // The first save fixes the brand, also one that only followed the top of the page.
    onMutate: ({ snapshot, base }: SaveVars) => {
      if (!base) patch({ brandId: snapshot.brandId })
    },
    mutationFn: async ({ snapshot, base, lockOverride }: SaveVars) => {
      const update = async (base: Saved, lockOverride?: number) => {
        const lockVersion = lockOverride ?? base.post.lock_version
        // A new name alone is sent alone: anything else in the request could count as an edit and cancel the schedule.
        const renamed = lockOverride === undefined && !contentChanged(base.signature, composerSignature(snapshot))
        const updated = await contentApi.posts.update(
          workspaceId,
          base.post.id,
          renamed ? { title: snapshot.title.trim(), lock_version: lockVersion } : buildContentInput(snapshot, { accounts: [...accounts, ...targetProviders(base.version)], timeZone, mode: 'update', lockVersion, base, overwrite: lockOverride !== undefined }),
        )
        return { ...updated, created: false, sent: snapshot }
      }
      if (base) return update(base, lockOverride)
      // Another brand is another draft: the one of an unanswered try stays where it is.
      if (unanswered.current?.snapshot.brandId !== snapshot.brandId) unanswered.current = null
      const { result, sent } = await createOnce(unanswered, { body: buildContentInput(snapshot, { accounts, timeZone, mode: 'create' }), snapshot }, (body, key) => contentApi.posts.create(workspaceId, body, key))
      const made = { ...result, created: true, new_version: true, approval_reset: false, requires_reschedule: false, sent }
      if (composerSignature(sent) === composerSignature(snapshot)) return made
      // The draft is the one of the try that got no answer: what was typed since is saved to it.
      const draft: Saved = { post: result.post, version: result.version, signature: composerSignature(sent), savedAt: new Date().toISOString(), note: sent.changeNote.trim() }
      try {
        return { ...(await update(draft)), created: true }
      } catch (error) {
        // Saved by someone else in between: the page holds the post from here on, so that the question about it can be answered.
        if (isVersionConflict(error)) setSaved(draft)
        throw error
      }
    },
    onSuccess: async (result, vars) => {
      // A new name alone makes no version, and the note belongs to one: it is still to be sent.
      setSaved((previous) => ({ post: result.post, version: result.version, signature: composerSignature(result.sent), savedAt: new Date().toISOString(), note: result.new_version ? result.sent.changeNote.trim() : previous?.note }))
      // Autosave runs a moment after a refused submit: what it did not answer stays on the page.
      setFieldErrors((current) => (vars.silent ? unansweredProblems(current, vars.snapshot, dict, nothingToSend(vars.snapshot)) : {}))
      setConflict(null)
      if (result.created) {
        onCreated(result.post.id)
        // Whoever left while the draft was being saved stays where they are.
        if (!left.current) router.replace(`/posts/new?post=${result.post.id}`, { scroll: false })
        if (!vars.silent) toast.success(dict.composer.created)
      } else if (mayPublish && vars.base && vars.base.post.status !== 'PENDING_REVIEW' && RESET_ON_EDIT_STATUSES.has(vars.base.post.status) && (result.approval_reset || result.requires_reschedule || result.post.status === 'DRAFT')) {
        toast.warning(dict.composer.publisherReset)
      } else if (result.post.status === 'DRAFT' && vars.base && RESET_ON_EDIT_STATUSES.has(vars.base.post.status)) {
        // Incomplete now, for example without an account: nobody was asked to approve it again.
        toast.warning(dict.composer.backToDraft)
      } else if (result.requires_reschedule) {
        toast.warning(dict.composer.requiresReschedule)
      } else if (result.approval_reset) {
        toast.info(dict.composer.approvalReset)
      } else if (!vars.silent) {
        toast.success(savedText(result.post.status))
      }
      // After an autosave a step may be waiting: it goes on as soon as the server has answered, not after the refresh.
      if (vars.auto) void invalidate()
      else await invalidate()
    },
    onError: (error, vars) => {
      if (askAboutConflict(error)) return
      const details = Object.fromEntries(Object.entries(validationDetails(error)).map(([field, message]) => [field, fieldText(message, dict)]))
      if (Object.keys(details).length > 0) setFieldErrors((current) => ({ ...(vars.silent ? unansweredProblems(current, vars.snapshot, dict, nothingToSend(vars.snapshot)) : {}), ...details }))
      if (details.campaign_id) void campaigns.refetch()
      if (!vars.silent) {
        toast.error(errorHeadline(error, dict))
        setRefused((count) => count + 1)
      }
    },
  })

  /** Takes over the new state of the post. A version other than the one on the page is not taken over silently: nobody here has read it. */
  const refreshPost = async (postId: string, versionId: string) => {
    const detail = await contentApi.posts.get(workspaceId, postId)
    if (detail.version.id !== versionId) {
      setConflict(String(detail.post.lock_version))
      return
    }
    setSaved((previous) => (previous ? { ...previous, post: detail.post, version: detail.version } : previous))
  }
  /** After a step that went through. When only the newest state cannot be read, the step has not failed: the page shows the status it was answered with. */
  const refreshAfter = async (postId: string, versionId: string, answered: string) => {
    // At once, not after the refresh: while the page took the post for a draft, autosave would undo the step just made.
    setSaved((previous) => (previous?.post.id === postId ? { ...previous, post: { ...previous.post, status: answered as Post['status'] } } : previous))
    try {
      await refreshPost(postId, versionId)
    } catch {
      toast.warning(dict.states.stale)
    }
  }

  const cleared = saved !== null && !dirty && isApprovedCurrent(saved.post)
  // Only the platform knows which audiences it offers now, so the server cannot say this before the post is refused there.
  const audienceProblems = (): Record<string, string> => {
    if (readOnly) return {}
    const offered = (account: SocialAccount) => {
      if (account.provider === 'youtube') return YOUTUBE_LEVELS
      const creator = creators[tiktokAccounts.indexOf(account)]?.data
      return creator ? tiktokAudiences(creator) : null
    }
    const account = selectedAccounts.find((entry) => {
      const levels = offered(entry)
      return levels !== null && audienceGone(view.targetOptions[entry.id] ?? {}, levels)
    })
    if (!account) return {}
    const unreviewed = creators[tiktokAccounts.indexOf(account)]?.data?.reviewed === false
    return { accountSettings: t(unreviewed ? dict.issueCodes.privacy_level_unreviewed : dict.composer.accountSettings.audienceGone, { account: account.display_name }) }
  }
  const validate = (forSubmit: boolean): boolean => {
    // An approved version was checked before; only what the platform offers may have changed since.
    const checked = forSubmit && cleared ? {} : composerProblems(view, forSubmit, dict, nothingToSend(view))
    const errors = forSubmit ? { ...audienceProblems(), ...checked } : checked
    setFieldErrors(errors)
    const ok = Object.keys(errors).length === 0
    if (!ok) setRefused((count) => count + 1)
    return ok
  }
  // The buttons stay at the bottom while the field may be far above: without this a refused click looks like no answer.
  useEffect(() => {
    if (refused > 0) revealFirstError(formRef.current, summaryRef.current)
  }, [refused])

  // While the page is saved for the next step nothing on it changes: what goes on is what the person sees.
  const [held, setHeld] = useState(false)
  const submit = useMutation({
    onMutate: () => setHeld(true),
    mutationFn: async () => {
      let page: Pick<Saved, 'post' | 'version'> | null = saved
      if (!saved || dirty) {
        const result = await save.mutateAsync({ snapshot: view, base: saved, silent: true })
        page = result
        // Editing a post that was waiting, approved or scheduled sends it for approval again: a second time is refused.
        if (sentBySaving(result.post)) {
          const autoApproved = result.new_version && result.post.status === 'APPROVED'
          // The save has already said so when an approval or a scheduled time was given up.
          const told = result.approval_reset || result.requires_reschedule
          const sent = result.post.status === 'PENDING_REVIEW'
          return { ...page, noted: result.new_version, answered: result.post.status, message: autoApproved ? dict.composer.autoApproved : told ? null : sent ? dict.composer.submitted : savedText(result.post.status) }
        }
      }
      if (!page) throw new Error('missing post')
      const result = await contentApi.approvals.submit(workspaceId, page.post.id, page.version, view.changeNote.trim() || undefined)
      return { ...page, noted: true, answered: result.post_status, message: result.auto_approved ? dict.composer.autoApproved : dict.composer.submitted }
    },
    onSuccess: async ({ post, version, message, answered, noted }) => {
      setHeld(false)
      setActionError(null)
      if (noted) setSaved((previous) => (previous?.post.id === post.id ? { ...previous, note: view.changeNote.trim() } : previous))
      if (message) toast.success(message)
      await refreshAfter(post.id, version.id, answered)
      await invalidate()
    },
    onError: (error) => {
      setHeld(false)
      // Someone else saved in the meantime: the dialog asks what to do.
      if (askAboutConflict(error)) return
      setActionError(error)
      setRefused((count) => count + 1)
      toast.error(errorMessage(error, dict))
    },
  })

  const publishNow = useMutation({
    mutationFn: ({ postId, versionId }: { postId: string; versionId: string }) => contentApi.posts.publishNow(workspaceId, postId, versionId),
    onSuccess: async ({ post_status: answered }, { postId, versionId }) => {
      setActionError(null)
      setConfirm(null)
      toast.success(dict.composer.publishQueued)
      await refreshAfter(postId, versionId, answered)
      await invalidate()
    },
    onError: (error) => {
      setConfirm(null)
      if (askAboutConflict(error)) return
      setActionError(error)
      setRefused((count) => count + 1)
      toast.error(errorMessage(error, dict))
    },
  })

  // The last question and the time picker are about a saved version and show what it sends to each account, so what is
  // on the page is saved before they open: only then nothing goes out that nobody has read.
  const goOn = useMutation({
    onMutate: () => setHeld(true),
    mutationFn: async (_step: 'publish' | 'schedule') => {
      if (!saved || dirty) await save.mutateAsync({ snapshot: view, base: saved, silent: true })
    },
    onSuccess: (_result, step) => {
      setHeld(false)
      setActionError(null)
      if (step === 'publish') setConfirm('publish')
      else setScheduleOpen(true)
    },
    onError: (error) => {
      setHeld(false)
      if (isVersionConflict(error)) return
      setActionError(error)
      setRefused((count) => count + 1)
      toast.error(errorMessage(error, dict))
    },
  })

  const reloadLatest = async () => {
    if (!saved) return
    const detail = await contentApi.posts.get(workspaceId, saved.post.id)
    const next = stateFromDetail(detail, timeZone)
    setState(next)
    setSaved({ post: detail.post, version: detail.version, signature: composerSignature(next), savedAt: detail.post.updated_at })
    setConflict(null)
  }
  const overwrite = async () => {
    if (!saved) return
    const detail = await contentApi.posts.get(workspaceId, saved.post.id)
    // What is kept is measured against the version this page was opened with; only the status is the one of now.
    save.mutate({ snapshot: view, base: { ...saved, post: { ...saved.post, status: detail.post.status } }, lockOverride: detail.post.lock_version })
  }

  const doSave = () => {
    if (!validate(false)) return
    // Pressed while the autosave was already saving the last of it: there is nothing left to send.
    if (!dirty) toast.success(savedText(status))
    else if (givesUpApproval) setConfirm('save-reset')
    else save.mutate({ snapshot: view, base: saved })
  }
  const doSubmit = () => {
    if (!validate(true)) return
    // Like saving: a change gives up the approval and the scheduled time, so it is asked about first.
    if (givesUpApproval) setConfirm('submit-reset')
    else submit.mutate()
  }

  // Saving takes the present time away before the post is published or gets a new one. A post at a reviewer has none.
  const asksFirst = givesUpApproval && status !== 'PENDING_REVIEW'
  const doPublish = () => {
    if (!validate(true)) return
    if (asksFirst) setConfirm('publish-reset')
    else goOn.mutate('publish')
  }
  const doSchedule = () => {
    if (!validate(true)) return
    if (asksFirst) setConfirm('schedule-reset')
    else goOn.mutate('schedule')
  }

  const autosaving = save.isPending && Boolean(save.variables?.auto)
  const [kept, keep] = useKeptStep<Step>(autosaving, conflict !== null, (step) => {
    if (step === 'save') doSave()
    else if (step === 'submit') doSubmit()
    else if (step === 'publish') doPublish()
    else doSchedule()
  })
  const press = (step: Step, run: () => void) => {
    if (!autosaving) run()
    // What is wrong is said at once, not after the save.
    else if (validate(step !== 'save')) keep(step)
  }

  // The time picker can be closed before the answer is there.
  const scheduling = useIsMutating({ mutationKey: scheduleMutation(saved?.post.id ?? '') }) > 0
  // What locks the buttons. An autosave alone does not: what is pressed meanwhile is kept.
  const locked = (save.isPending && !autosaving) || submit.isPending || publishNow.isPending || goOn.isPending || scheduling || kept !== null
  const busy = locked || save.isPending
  const saveWaits = kept === 'save' || (save.isPending && !autosaving)
  const submitWaits = kept === 'submit' || submit.isPending
  const scheduleWaits = kept === 'schedule' || (goOn.isPending && goOn.variables === 'schedule')
  const publishWaits = kept === 'publish' || (goOn.isPending && goOn.variables === 'publish')
  // The autosave saved the last change: the button it would grey out stays as it was, and says so when pressed.
  const autosaved = AUTOSAVE_STATUSES.has(status) && save.isSuccess && Boolean(save.variables?.auto)

  const debouncedSignature = useDebouncedValue(signature, 2500)
  const lastFailed = save.isError && save.variables ? composerSignature(save.variables.snapshot) : null
  // Autosave (debounced PATCH) only for drafts/rejected posts: editing approved/scheduled posts resets approval.
  const shouldAutosave =
    autosaveAllowed &&
    !conflict &&
    // An open question or time picker is about what is on the page now; it saves by itself.
    confirm === null &&
    !scheduleOpen &&
    // Nor while a step is on its way: a save would give up what is just being done.
    !busy &&
    debouncedSignature === signature &&
    lastFailed !== signature &&
    (saved ? saved.signature !== signature : hasContent(view))
  const mutateSave = save.mutate
  useEffect(() => {
    if (shouldAutosave) mutateSave({ snapshot: view, base: saved, silent: true, auto: true })
  }, [shouldAutosave, mutateSave, view, saved])

  // A post that goes on without its picture would lose its time or approval as soon as the picture arrives.
  const waitsForFile = uploader.uploading
  const waits = waitsForFile || unseen !== undefined
  // A new title alone leaves an approved or scheduled post as it is: there is nothing to approve again.
  const submittable = saved === null || SUBMITTABLE_STATUSES.has(status) || givesUpApproval
  // Scheduling and publishing are greyed out until then, so the reason is there from the first moment.
  const waitsFor = scheduleWaitsFor(saved?.post ?? null, { dirty, edited }, mayPublish)
  // A saved post keeps its brand, and the server takes nothing new for an archived one.
  const brandClosed = saved !== null && brands.some((brand) => brand.id === view.brandId && brand.status !== 'active')
  const schedulable = waitsFor === null && !brandClosed
  const waitingFor = (can('posts.schedule') || mayPublish) && waitsFor && {
    submit: t(dict.composer.needsApproval, { button: dict.composer.actions.submit }),
    save: dict.composer.needsSave,
    approval: dict.composer.awaitingApproval,
    queued: dict.composer.publishQueued,
  }[waitsFor]
  const notice = mayPublish ? releaseNotice(saved?.post, dict.composer) : null
  // Why the buttons are grey, or that no approval is needed although the brand asks others for one.
  const barText = (brandClosed ? dict.errors.codes.brand_inactive : null) || (waitsForFile ? dict.mediaPage.statuses.uploading : null) || (unseen !== undefined ? t(dict.composer.accountSettings.unread, { account: unseen }) : null) || waitingFor || (mayPublish && !cleared ? (notice ?? dict.composer.mayPublish) : null)
  const savingLong = useSlow(save.isPending)
  const autosaveText = savingLong
    ? dict.composer.autosave.saving
    : conflict
      ? dict.composer.autosave.error
      : save.isError
        ? dict.composer.autosave.error
        : dirty
          ? dict.composer.autosave.dirty
          : saved
            ? t(dict.composer.autosave.saved, { time: formatDateTime(saved.savedAt, { locale, timeZone, style: 'time' }) })
            : dict.composer.autosave.idle
  const fieldError = (key: string) => fieldErrors[key] ?? Object.entries(fieldErrors).find(([k]) => k.startsWith(`${key}.`))?.[1]
  const accountsError = fieldError('accountIds') ?? fieldError('targets')
  const unmatched = Object.entries(fieldErrors).filter(
    ([key]) => !['caption', 'link_url', 'linkUrl', 'targets', 'accountIds', 'brand_id', 'brandId', 'title', 'media', 'expires_at', 'campaign_id', 'accountSettings'].some((known) => key === known || key.startsWith(`${known}.`)),
  )

  return (
    <div className="space-y-6">
      <PageHeader
        title={saved ? dict.composer.editTitle : dict.composer.title}
        description={dict.composer.subtitle}
        eyebrow={
          // As tall as the badge from the start, which only a saved post has.
          <span className="flex min-h-[1.375rem] flex-wrap items-center gap-2">
            {saved ? <StatusBadge status={status} /> : null}
            <span role="status" aria-live="polite">
              {autosaveText}
            </span>
          </span>
        }
        actions={
          saved ? (
            <Link href={`/posts/new?n=${saved.post.id.slice(0, 8)}`} className={buttonVariants({ variant: 'outline', size: 'sm' })}>
              <Plus aria-hidden />
              {dict.composer.actions.newPost}
            </Link>
          ) : (
            // Room for the button the first save brings, so that the page does not move then.
            <span aria-hidden className={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'invisible')}>
              <Plus aria-hidden />
              {dict.composer.actions.newPost}
            </span>
          )
        }
      />

      {/* Stays for a post started on this page: taking it away at the first autosave would move everything under the hand. */}
      {!initialDetail ? <GettingStarted current="post" /> : null}

      {note ? (
        <p className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm whitespace-pre-wrap break-words text-warning-subtle-foreground">
          <span className="font-medium">{note.decision === 'rejected' ? dict.approvalsPage.rejected : dict.approvalsPage.changesRequested}:</span> {note.comment}
        </p>
      ) : null}

      {saved && !EDITABLE_STATUSES.has(status) ? (
        <ReadOnlyBanner postId={saved.post.id} status={status} />
      ) : resetOnEdit ? (
        <p className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">{dict.composer.autosave.paused}</p>
      ) : null}

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)]">
        {/* While a step is on its way nothing here can be changed: what goes on is what the person saw. Inert, not
            disabled: a step that takes a moment must not turn the whole form grey and back. */}
        <fieldset ref={formRef} disabled={readOnly} inert={held || (kept !== null && kept !== 'save')} className="min-w-0 space-y-6">
          <legend className="sr-only">{dict.composer.title}</legend>
          <Section title={dict.composer.sections.setup}>
            <Field label={dict.composer.brand} error={fieldError('brandId') ?? fieldError('brand_id')} hint={saved || save.isPending ? dict.composer.brandLocked : uploads.uploading ? dict.mediaPage.statuses.uploading : <span aria-hidden className="invisible">{dict.composer.brandLocked}</span>} required>
              {(props) => (
                <NativeSelect
                  {...props}
                  className="w-full"
                  value={view.brandId}
                  disabled={saved !== null || save.isPending || uploads.uploading}
                  onChange={(event) => patch({ brandId: event.target.value, accountIds: [], media: [], campaignId: '' })}
                >
                  <NativeSelectOption value="">{dict.composer.validation.brandRequired}</NativeSelectOption>
                  {/* A saved post keeps its brand, also one that was archived since. */}
                  {brands.filter((brand) => brand.status === 'active' || (saved !== null && brand.id === view.brandId)).map((brand) => (
                    <NativeSelectOption key={brand.id} value={brand.id}>
                      {brand.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </Field>
            <fieldset className="grid gap-2">
              <legend className="mb-1 text-sm font-medium">{dict.composer.contentKind}</legend>
              <div className="flex flex-wrap gap-2">
                {CONTENT_KINDS.map((kind) => {
                  return (
                  <label
                    key={kind}
                    className={cn(
                      'flex min-h-10 cursor-pointer items-center gap-1.5 rounded-md border px-3 py-1.5 text-sm sm:min-h-0 has-[:focus-visible]:ring-[3px] has-[:focus-visible]:ring-ring/50',
                      view.contentKind === kind ? 'border-primary bg-accent font-medium text-accent-foreground' : 'border-border hover:bg-muted',
                    )}
                  >
                    <input type="radio" name="content-kind" value={kind} checked={view.contentKind === kind} onChange={() => patch({ contentKind: kind as ContentKind })} className="sr-only" />
                    <Glyph icon={kindIcon(kind)} className="size-4 shrink-0" />
                    {dict.contentKinds[kind]}
                  </label>
                  )
                })}
              </div>
            </fieldset>
          </Section>

          {/* Before the accounts: whether there is a picture or a video decides which of them can be chosen. */}
          <Section title={dict.composer.sections.media} description={dict.composer.mediaHint}>
            <MediaSection
              brandId={view.brandId}
              uploader={uploader}
              media={view.media}
              onChange={(updater) => {
                chosenFor({})
                setMedia(updater)
              }}
              disabled={readOnly}
              canUpload={can('media.manage')}
              canBrowse={can('media.read')}
            />
            {fieldError('media') ? <p data-field-error className="text-sm text-destructive">{fieldError('media')}</p> : null}
          </Section>

          <Section title={dict.composer.accounts} titleId={accountsId} description={dict.composer.accountsHint} invalid={Boolean(accountsError)}>
            {accountsError ? (
              <p id={`${accountsId}-error`} role="alert" className="text-sm text-destructive">
                {accountsError}
              </p>
            ) : null}
            {!view.brandId && brandsQuery.isPending ? (
              <LoadingState rows={2} />
            ) : !view.brandId ? (
              <p className="text-sm text-muted-foreground">{activeBrands.length === 0 ? dict.composer.noBrands : dict.composer.validation.brandRequired}</p>
            ) : !canReadAccounts ? (
              <ForbiddenState permission="social_accounts.read" />
            ) : accountsQuery.isPending ? (
              <LoadingState rows={2} />
            ) : unreadable(accountsQuery) ? (
              <ErrorState error={accountsQuery.error} onRetry={() => void accountsQuery.refetch()} compact />
            ) : (
              <AccountPicker
                accounts={accounts}
                matrix={capabilities.data?.matrix ?? null}
                selected={view.accountIds}
                onChange={(accountIds) => {
                  chosenFor({ accountIds })
                  // The choice answers the error above it.
                  setFieldErrors((current) => Object.fromEntries(Object.entries(current).filter(([key]) => !/^(accountIds|targets)(\.|$)/.test(key))))
                }}
                kind={view.contentKind}
                mediaKinds={mediaKinds}
                hasFirstComment={(account) => commentStopsChoice(view, account, providers)}
                labelledBy={accountsId}
                errorId={accountsError ? `${accountsId}-error` : undefined}
              />
            )}
            <PinterestBoards
              accounts={selectedAccounts.filter((account) => account.provider === 'pinterest')}
              values={Object.fromEntries(Object.entries(view.targetOptions).map(([id, options]) => [id, String(options.board_id ?? '')]))}
              onChange={(accountId, boardId) => {
                const rest = { ...view.targetOptions[accountId] }
                if (boardId) rest.board_id = boardId
                else delete rest.board_id
                patch({ targetOptions: { ...view.targetOptions, [accountId]: rest } })
              }}
            />
            {readOnly
              ? null
              : selectedAccounts.filter(hasAccountSettings).map((account) => (
                  <AccountSettings
                    key={account.id}
                    account={account}
                    options={view.targetOptions[account.id] ?? {}}
                    hasVideo={sendsVideo(account.id)}
                    timeZone={timeZone}
                    onChange={(options) => patch({ targetOptions: { ...view.targetOptions, [account.id]: options } })}
                  />
                ))}
          </Section>

          <Section title={dict.composer.sections.content}>
            <UseTemplate state={view} onPatch={patch} disabled={readOnly} />
            <CaptionEditor state={view} providers={providers} campaignUtm={campaignUtm} noComment={noComment} onPatch={patch} disabled={readOnly} captionError={fieldError('caption')} />
            <WritingHelp
              brandId={view.brandId}
              caption={view.caption}
              platform={providers[0]}
              onCaption={(caption) => patch({ caption })}
              onFirstComment={(firstComment) => patch({ firstComment })}
              onHashtags={(tags) => patch({ hashtags: normalizeHashtags([...view.hashtags, ...tags]) })}
            />
            <HashtagInput value={view.hashtags} onChange={(hashtags) => patch({ hashtags })} disabled={readOnly} />
            <HashtagSetsPicker brandId={view.brandId} caption={view.caption} value={view.hashtags} onChange={(hashtags) => patch({ hashtags })} disabled={readOnly} />
            <SaveAsTemplate state={view} />
          </Section>

          <Section title={dict.composer.sections.link}>
            {/* Before the link: the campaign fills in the link's utm_campaign. */}
            <Field label={dict.composer.campaign} error={campaignGone && !readOnly ? dict.composer.campaignDeleted : fieldError('campaign_id')} optional>
              {(props) => (
                <NativeSelect {...props} className="w-full" value={view.campaignId} onChange={(event) => chosenFor({ campaignId: event.target.value })}>
                  <NativeSelectOption value="">{dict.composer.noCampaign}</NativeSelectOption>
                  {/* Shown as chosen, so that another choice, also the empty one, is a change. */}
                  {view.campaignId && !campaigns.data?.some((campaign) => campaign.id === view.campaignId) ? (
                    <NativeSelectOption value={view.campaignId}>{campaignGone ? dict.composer.deletedCampaign : campaigns.isError ? dict.states.errorTitle : campaignsLong ? dict.common.loading : '\u00a0'}</NativeSelectOption>
                  ) : null}
                  {(campaigns.data ?? [])
                    .filter((campaign) => campaign.status !== 'archived' || campaign.id === view.campaignId)
                    .map((campaign) => (
                      <NativeSelectOption key={campaign.id} value={campaign.id}>
                        {campaign.name}
                      </NativeSelectOption>
                    ))}
                </NativeSelect>
              )}
            </Field>
            {unreadable(campaigns) ? <ErrorState compact error={campaigns.error} onRetry={() => void campaigns.refetch()} /> : null}
            <LinkSection state={view} providers={providers} campaignUtm={campaignUtm} onPatch={patch} disabled={readOnly} linkError={fieldError('linkUrl') ?? fieldError('link_url')} />
          </Section>

          <Section title={dict.composer.sections.details}>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label={dict.composer.postTitle} hint={dict.composer.postTitleHint} error={fieldError('title')} optional>
                {(props) => <Input {...props} value={view.title} maxLength={200} onChange={(event) => patch({ title: event.target.value })} />}
              </Field>
              <Field label={dict.composer.expiresAt} hint={t(dict.composer.expiresAtHint, { timezone: timeZone })} error={fieldError('expires_at')} optional>
                {/* A day alone means until its end. */}
                {(props) => <DateTimeField {...props} aria-label={dict.composer.expiresAt} value={view.expiresAt} defaultTime="23:59" onChange={(expiresAt) => patch({ expiresAt })} />}
              </Field>
              {saved ? (
                <Field label={dict.composer.changeNote} hint={dict.composer.changeNoteHint} className="sm:col-span-2" optional>
                  {(props) => <Input {...props} value={view.changeNote} maxLength={500} onChange={(event) => patch({ changeNote: event.target.value })} />}
                </Field>
              ) : null}
            </div>
          </Section>
        </fieldset>

        <aside className="min-w-0 lg:sticky lg:top-[calc(var(--below-bar)+1rem)] lg:max-h-[calc(100dvh-var(--below-bar)-2rem)] lg:self-start lg:overflow-y-auto">
          <PreviewPanel
            state={view}
            accounts={selectedAccounts}
            campaignUtm={campaignUtm}
            savedMedia={saved?.version.media ?? []}
            serverPreview={view.accountIds.length > 0 ? checked : undefined}
            exact={previewExact}
            line={checkLine}
            waiting={accountsQuery.isPending && view.accountIds.length > 0}
            linkPreview={isHttpUrl(view.linkUrl.trim()) ? (linkPreview.data ?? null) : null}
          />
        </aside>
      </div>

      <div ref={summaryRef} tabIndex={-1} className="scroll-mt-[calc(var(--below-bar)+1rem)] space-y-3 outline-none">
        {unmatched.length > 0 ? <FormError message={unmatched.map(([key, message]) => `${key}: ${message}`).join(' · ')} /> : null}
        {isEngineUnavailable(actionError) ? (
          <p role="alert" className="rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">
            {dict.errors.codes.engine_unavailable}
          </p>
        ) : null}
        <RuleViolationList violations={ruleViolations(actionError)} accountNames={accountNames} />
        <ContentIssueList issues={contentIssues(actionError)} accountNames={accountNames} />
        {actionError && !isEngineUnavailable(actionError) && ruleViolations(actionError).length === 0 && contentIssues(actionError).length === 0 ? (
          <FormError message={errorMessage(actionError, dict)} />
        ) : null}
      </div>

      {readOnly ? null : (
        <BottomBar className="flex-wrap gap-2">
          {barText ? (
            <p id={reasonId} role="status" className="me-auto text-xs text-muted-foreground">
              {barText}
            </p>
          ) : null}
          <Button type="button" variant="outline" onClick={() => press('save', doSave)} disabled={locked || (!dirty && !autosaved)} aria-busy={saveWaits}>
            <Waiting pending={saveWaits} icon={<Save aria-hidden />} label={dict.composer.actions.saving}>
              {AUTOSAVE_STATUSES.has(status) ? dict.composer.actions.saveDraft : dict.common.saveChanges}
            </Waiting>
          </Button>
          {submittable ? (
            <Button type="button" variant={schedulable ? 'outline' : 'default'} onClick={() => press('submit', doSubmit)} disabled={locked || waits || brandClosed} aria-busy={submitWaits} aria-describedby={waits || brandClosed ? reasonId : undefined}>
              <Waiting pending={submitWaits} icon={<Send aria-hidden />} label={dict.composer.actions.submitting}>
                {dict.composer.actions.submit}
              </Waiting>
            </Button>
          ) : null}
          {can('posts.schedule') ? (
            <Button type="button" onClick={() => press('schedule', doSchedule)} disabled={locked || waits || !schedulable} aria-busy={scheduleWaits} aria-describedby={barText ? reasonId : undefined}>
              <Waiting pending={scheduleWaits} icon={<CalendarClock aria-hidden />}>
                {dict.composer.actions.schedule}
              </Waiting>
            </Button>
          ) : null}
          {mayPublish ? (
            <Button type="button" variant="destructive" onClick={() => press('publish', doPublish)} disabled={locked || waits || !schedulable} aria-busy={publishWaits} aria-describedby={barText ? reasonId : undefined}>
              <Waiting pending={publishWaits} icon={<Zap aria-hidden />}>
                {dict.composer.actions.publishNow}
              </Waiting>
            </Button>
          ) : null}
        </BottomBar>
      )}

      {saved ? (
        <ScheduleDialog
          open={scheduleOpen}
          onOpenChange={setScheduleOpen}
          postId={saved.post.id}
          versionId={saved.version.id}
          notice={notice}
          read={isApprovedCurrent(saved.post) ? undefined : saved.version}
          targets={saved.version.targets}
          accountNames={accountNames}
          onScheduled={(result) => void refreshAfter(saved.post.id, saved.version.id, result.post_status)}
          onConflict={setConflict}
        />
      ) : null}
      {saved ? (
        <ConfirmDialog
          open={confirm === 'publish'}
          onOpenChange={(open) => setConfirm(open ? 'publish' : null)}
          title={dict.composer.publishConfirmTitle}
          description={[t(dict.composer.publishConfirmBody, { count: saved.version.targets.length }), notice].filter(Boolean).join(' ')}
          confirmLabel={dict.composer.publishConfirm}
          onConfirm={() => publishNow.mutate({ postId: saved.post.id, versionId: saved.version.id })}
          pending={publishNow.isPending}
          ready={savedPreview.data?.blocking === false}
        >
          <VersionText postId={saved.post.id} versionId={saved.version.id} version={saved.version} issues />
        </ConfirmDialog>
      ) : null}
      <ConfirmDialog
        open={confirm === 'save-reset' || confirm === 'submit-reset' || confirm === 'schedule-reset' || confirm === 'publish-reset'}
        onOpenChange={(open) => (open ? undefined : setConfirm(null))}
        title={confirm === 'submit-reset' ? dict.composer.actions.submit : confirm === 'schedule-reset' ? dict.composer.actions.schedule : confirm === 'publish-reset' ? dict.composer.actions.publishNow : dict.common.saveChanges}
        description={confirm === 'publish-reset' && losesTime ? dict.composer.publishLosesTime : confirm === 'schedule-reset' || confirm === 'publish-reset' || (confirm === 'save-reset' && mayPublish && status !== 'PENDING_REVIEW') ? dict.composer.publisherWillReset : dict.composer.approvalWillReset}
        confirmLabel={confirm === 'submit-reset' ? dict.composer.actions.submit : confirm === 'schedule-reset' ? dict.composer.actions.schedule : dict.common.save}
        destructive={false}
        onConfirm={() => {
          setConfirm(null)
          if (confirm === 'submit-reset') submit.mutate()
          else if (confirm === 'schedule-reset') goOn.mutate('schedule')
          else if (confirm === 'publish-reset') goOn.mutate('publish')
          else save.mutate({ snapshot: view, base: saved })
        }}
      />
      <AlertDialog open={conflict !== null}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{dict.composer.conflict.title}</AlertDialogTitle>
            <AlertDialogDescription>{t(dict.composer.conflict.body, { version: conflict ?? '' })}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <Button type="button" variant="outline" onClick={() => void reloadLatest().catch((error: unknown) => toast.error(errorMessage(error, dict)))} disabled={save.isPending}>
              {dict.composer.conflict.reload}
            </Button>
            <Button type="button" onClick={() => void overwrite().catch((error: unknown) => toast.error(errorMessage(error, dict)))} disabled={save.isPending}>
              {dict.composer.conflict.overwrite}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

/** Brings the first field with an error into view and puts the keyboard there; without one, the reasons below the form. */
function revealFirstError(form: HTMLElement | null, summary: HTMLElement | null) {
  const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  const target = form?.querySelector<HTMLElement>('[data-field-error], [aria-invalid="true"]')
  if (!target) {
    if (!summary?.firstElementChild) return
    summary.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'center' })
    summary.focus({ preventScroll: true })
    return
  }
  target.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: target.tagName === 'SECTION' ? 'start' : 'center' })
  const control = target.matches('input, textarea, select') ? target : target.querySelector<HTMLElement>('[role="checkbox"]:not(:disabled), a[href]')
  control?.focus({ preventScroll: true })
}

function Section({ title, titleId, description, invalid = false, children }: { title: string; titleId?: string; description?: string; invalid?: boolean; children: React.ReactNode }) {
  return (
    <section data-field-error={invalid ? '' : undefined} className={cn('scroll-mt-[calc(var(--below-bar)+1rem)] space-y-4 rounded-lg border bg-card p-4 sm:p-5', invalid ? 'border-destructive/50' : 'border-border')}>
      <div className="space-y-0.5">
        <h2 id={titleId} className="font-semibold">{title}</h2>
        {description ? <p className="text-sm text-muted-foreground">{description}</p> : null}
      </div>
      {children}
    </section>
  )
}

function ReadOnlyBanner({ postId, status }: { postId: string; status: string }) {
  const { dict, t } = useI18n()
  const { workspaceId, can } = useApp()
  const router = useRouter()
  const left = useLeft()
  const duplicate = useMutation({
    mutationFn: () => contentApi.posts.duplicate(workspaceId, postId),
    onSuccess: (result) => {
      toast.success(dict.postDetail.duplicated)
      if (!left.current) router.push(`/posts/new?post=${result.post.id}`)
    },
    onError: (error) => toast.error(errorMessage(error, dict)),
  })
  return (
    <div className="flex flex-wrap items-center gap-3 rounded-md border border-border bg-muted/50 px-4 py-3 text-sm">
      <p className="flex-1">{t(dict.composer.readOnly, { status: (dict.statuses as Record<string, string>)[status] ?? status })}</p>
      {can('posts.draft') ? (
        <Button type="button" size="sm" variant="outline" onClick={() => duplicate.mutate()} disabled={duplicate.isPending}>
          <Copy aria-hidden />
          {dict.composer.actions.duplicate}
        </Button>
      ) : null}
    </div>
  )
}
