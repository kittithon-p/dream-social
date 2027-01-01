'use client'

import { useQuery } from '@tanstack/react-query'
import { CalendarX2 } from 'lucide-react'
import { useId, useState } from 'react'

import { useApp } from '@/components/app/app-context'
import { Field } from '@/components/common/field'
import { RefreshFailed } from '@/components/common/refresh-failed'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { tiktokCreatorQuery } from '@/lib/api/content-hooks'
import type { SocialAccount } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'
import { TIKTOK_SELF_ONLY, YOUTUBE_LEVELS, audienceGone, isOn, optionText, plannedTime, tiktokAudiences, withSetting, type TargetOptions } from '@/lib/composer/target-options'
import { formatDateTime } from '@/lib/datetime'
import { Rich } from '@/lib/i18n/rich'

const MUSIC_TERMS = 'https://www.tiktok.com/legal/page/global/music-usage-confirmation/en'
const TITLE_LENGTH = 100
const BRANDED_TERMS = 'https://www.tiktok.com/legal/page/global/bc-policy/en'

export const hasAccountSettings = (account: Pick<SocialAccount, 'provider'>) => account.provider === 'youtube' || account.provider === 'tiktok'

/** What a platform wants a person to decide for each account, such as who can see the post. */
export function AccountSettings({ account, options, hasVideo, timeZone, onChange }: { account: SocialAccount; options: TargetOptions; hasVideo: boolean; timeZone: string; onChange: (options: TargetOptions) => void }) {
  const { dict, t } = useI18n()
  const titleId = useId()
  return (
    <section aria-labelledby={titleId} className="grid gap-3 rounded-md border border-border p-3">
      <h3 id={titleId} className="text-sm font-semibold">
        {t(dict.composer.accountSettings.for, { account: account.display_name })}
      </h3>
      {account.provider === 'youtube' ? <YouTube account={account} options={options} timeZone={timeZone} onChange={onChange} /> : <TikTok account={account} options={options} hasVideo={hasVideo} onChange={onChange} />}
    </section>
  )
}

function YouTube({ account, options, timeZone, onChange }: { account: SocialAccount; options: TargetOptions; timeZone: string; onChange: (options: TargetOptions) => void }) {
  const { dict, t, locale } = useI18n()
  const copy = dict.composer.accountSettings
  const title = optionText(options, 'title')
  const level = optionText(options, 'privacy_level') || 'private'
  // YouTube keeps a video with such a time private until then and makes it public after that, whatever is chosen here.
  const publicFrom = plannedTime(options)
  const gone = audienceGone(options, YOUTUBE_LEVELS)
  const [removed, setRemoved] = useState(false)
  return (
    <>
      {/* Counted as the server does: an emoji is one character here and two for the browser's own limit. */}
      <Field label={copy.videoTitle} hint={copy.videoTitleHint} error={Array.from(title).length > TITLE_LENGTH ? t(dict.validation.maxLength, { max: TITLE_LENGTH }) : undefined} optional>
        {(control) => <Input {...control} value={title} onChange={(event) => onChange(withSetting(options, 'title', event.target.value))} />}
      </Field>
      {publicFrom && !gone ? (
        <div className="grid justify-items-start gap-2 text-sm">
          <p suppressHydrationWarning>
            <span className="font-medium">{copy.visibility}</span>
            <br />
            {t(copy.publicFrom, { date: formatDateTime(publicFrom, { locale, timeZone }) })}
          </p>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              setRemoved(true)
              onChange(withSetting(options, 'scheduled_publish_time', ''))
            }}
          >
            <CalendarX2 aria-hidden />
            {copy.removeTime}
          </Button>
        </div>
      ) : (
        <Field label={copy.visibility} error={gone ? t(copy.audienceGone, { account: account.display_name }) : undefined}>
          {/* The button is gone after its click, so the focus goes to what can be chosen now. */}
          {(control) => <Levels {...control} autoFocus={removed} levels={YOUTUBE_LEVELS} value={level} onChange={(value) => onChange(withSetting(options, 'privacy_level', value))} />}
        </Field>
      )}
      <Choice label={copy.madeForKids} checked={isOn(options.made_for_kids)} onChange={(on) => onChange(withSetting(options, 'made_for_kids', on))} />
    </>
  )
}

/** The choices TikTok asks every app to offer, with nothing chosen beforehand (Content Sharing Guidelines). */
function TikTok({ account, options, hasVideo, onChange }: { account: SocialAccount; options: TargetOptions; hasVideo: boolean; onChange: (options: TargetOptions) => void }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const copy = dict.composer.accountSettings
  const creator = useQuery(tiktokCreatorQuery(workspaceId, account.id))
  if (creator.isPending) return <LoadingState rows={2} />
  if (unreadable(creator)) return <ErrorState compact error={creator.error} onRetry={() => void creator.refetch()} />
  const { nickname, username, reviewed, max_video_seconds: seconds, ...off } = creator.data
  const set = (name: string, value: string | boolean) => onChange(withSetting(options, name, value))
  const branded = isOn(options.brand_content)
  const own = isOn(options.brand_organic)
  const commercial = isOn(options.commercial_content) || branded || own
  const chosen = optionText(options, 'privacy_level')
  const allow = (name: string, label: string, disabled: boolean) => (
    // What was allowed before stays visible and can be taken back: it would count again as soon as TikTok allows it.
    <Choice label={label} hint={disabled ? copy.switchedOff : undefined} disabled={disabled && !isOn(options[name])} checked={isOn(options[name])} onChange={(on) => set(name, on)} />
  )
  const offered = tiktokAudiences(creator.data)
  const gone = reviewed ? copy.audienceGone : dict.issueCodes.privacy_level_unreviewed
  const problem = audienceGone(options, offered) ? gone : branded && chosen === TIKTOK_SELF_ONLY ? dict.issueCodes.branded_content_private : null
  return (
    <>
      <RefreshFailed query={creator} />
      <p className="text-sm">
        <bdi>{nickname}</bdi> {username ? <bdi className="text-muted-foreground">@{username}</bdi> : null}
      </p>
      {reviewed ? null : <p className="text-sm text-warning-subtle-foreground">{copy.unreviewed}</p>}
      {reviewed || chosen ? (
        <Field label={copy.visibility} error={problem ? t(problem, { account: account.display_name }) : undefined} required>
          {(control) => <Levels {...control} levels={offered} value={chosen} placeholder={reviewed ? copy.pickVisibility : undefined} disabledLevel={branded ? TIKTOK_SELF_ONLY : undefined} onChange={(value) => set('privacy_level', value)} />}
        </Field>
      ) : null}
      <div className="grid gap-2">
        {allow('allow_comment', copy.comment, off.comment_disabled)}
        {hasVideo ? allow('allow_duet', copy.duet, off.duet_disabled) : null}
        {hasVideo ? allow('allow_stitch', copy.stitch, off.stitch_disabled) : null}
      </div>
      <Choice
        label={copy.commercial}
        hint={copy.commercialHint}
        checked={commercial}
        onChange={(on) => onChange(['brand_organic', 'brand_content'].reduce((rest, name) => (on ? rest : withSetting(rest, name, false)), withSetting(options, 'commercial_content', on)))}
      />
      {commercial ? (
        <div className="grid gap-2 ps-6">
          <Choice label={copy.ownBrand} hint={copy.ownBrandHint} checked={own} onChange={(on) => onChange(withSetting(withSetting(options, 'commercial_content', true), 'brand_organic', on))} />
          {/* Such a post may not be private, and without a review every post is. */}
          <Choice label={copy.paid} hint={reviewed ? copy.paidHint : copy.paidNeedsReview} disabled={!reviewed && !branded} checked={branded} onChange={(on) => onChange(withSetting(withSetting(options, 'commercial_content', true), 'brand_content', on))} />
          {!branded && !own ? (
            <p role="status" className="text-xs text-warning-subtle-foreground">
              {t(dict.issueCodes.commercial_content_unclear, { account: account.display_name })}
            </p>
          ) : null}
        </div>
      ) : null}
      <div className="space-y-1 text-xs text-muted-foreground">
        {hasVideo && seconds > 0 ? <p>{t(copy.maxVideo, { seconds })}</p> : null}
        <TikTokTerms branded={branded} />
      </div>
    </>
  )
}

type Destination = { provider: string; options: TargetOptions }
export const hasTerms = (targets: readonly { provider: string }[]) => targets.some((target) => target.provider === 'tiktok')

/** TikTok wants its terms next to every button that publishes. */
export function TermsFor({ targets }: { targets: readonly Destination[] }) {
  const tiktok = targets.filter((target) => target.provider === 'tiktok')
  if (tiktok.length === 0) return null
  return (
    <div className="space-y-1 text-xs text-muted-foreground">
      <TikTokTerms branded={tiktok.some((target) => isOn(target.options.brand_content))} />
    </div>
  )
}

function TikTokTerms({ branded }: { branded: boolean }) {
  const { dict } = useI18n()
  const copy = dict.composer.accountSettings
  const link = (href: string, label: string) => (
    <a href={href} target="_blank" rel="noopener noreferrer" className="text-primary underline underline-offset-2">
      {label}
    </a>
  )
  return (
    <>
      <p>
        <Rich template={branded ? copy.consentBranded : copy.consent} values={{ music: link(MUSIC_TERMS, copy.musicTerms), branded: link(BRANDED_TERMS, copy.brandedTerms) }} />
      </p>
      <p>{copy.delay}</p>
    </>
  )
}

function Levels({ levels, value, placeholder, disabledLevel, onChange, ...control }: Omit<React.ComponentProps<'select'>, 'onChange' | 'size'> & { levels: readonly string[]; value: string; placeholder?: string; disabledLevel?: string; onChange: (value: string) => void }) {
  const { dict } = useI18n()
  const names = new Map(Object.entries(dict.composer.sentSettings.levels))
  return (
    <NativeSelect {...control} className="w-full" value={value} onChange={(event) => onChange(event.target.value)}>
      {placeholder ? <NativeSelectOption value="">{placeholder}</NativeSelectOption> : null}
      {/* No longer offered: shown as what was chosen, but not to be chosen again. */}
      {(value && !levels.includes(value) ? [value, ...levels] : levels).map((level) => (
        <NativeSelectOption key={level} value={level} disabled={level === disabledLevel || !levels.includes(level)}>
          {names.get(level) ?? level}
        </NativeSelectOption>
      ))}
    </NativeSelect>
  )
}

function Choice({ label, hint, checked, disabled = false, onChange }: { label: string; hint?: string; checked: boolean; disabled?: boolean; onChange: (on: boolean) => void }) {
  const id = useId()
  return (
    <div className="flex items-start gap-2">
      <Checkbox id={id} className="mt-0.5" checked={checked} disabled={disabled} aria-describedby={hint ? `${id}-hint` : undefined} onCheckedChange={(value) => onChange(value === true)} />
      <div className="grid gap-0.5">
        <Label htmlFor={id} className="text-sm leading-snug font-normal">
          {label}
        </Label>
        {hint ? (
          <p id={`${id}-hint`} className="text-xs text-muted-foreground">
            {hint}
          </p>
        ) : null}
      </div>
    </div>
  )
}
