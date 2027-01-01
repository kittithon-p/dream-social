'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { Check, Sparkles, TriangleAlert } from 'lucide-react'
import { useState } from 'react'

import { AiSetupHint } from '@/components/ai/ai-setup-hint'
import { useApp } from '@/components/app/app-context'
import { Field, FormError } from '@/components/common/field'
import { Waiting } from '@/components/common/waiting'
import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Textarea } from '@/components/ui/textarea'
import { aiApi, type AiResult, type AiTask } from '@/lib/api/ai'
import { errorMessage } from '@/lib/errors'
import { parseHashtagInput } from '@/lib/composer/render'

const TASKS: AiTask[] = ['caption', 'rewrite', 'shorten', 'expand', 'hashtags', 'cta', 'first_comment']

interface Props {
  brandId: string
  caption: string
  platform?: string
  onCaption: (text: string) => void
  onFirstComment: (text: string) => void
  onHashtags: (tags: string[]) => void
}

/** Model suggestions with the fact check beside them. Nothing changes until the writer chooses to use it. */
export function WritingHelp(props: Props) {
  const { dict } = useI18n()
  const copy = dict.writingHelp
  const { workspaceId, can } = useApp()
  const [open, setOpen] = useState(false)
  const status = useQuery({ queryKey: ['workspaces', workspaceId, 'ai', 'status'], queryFn: () => aiApi.status(workspaceId), enabled: can('ai.use'), refetchOnWindowFocus: 'always' })
  if (!can('ai.use') || !status.data) return null
  if (!status.data.configured) return <AiSetupHint />
  return (
    <>
      <Button type="button" variant="outline" size="sm" disabled={!props.brandId} onClick={() => setOpen(true)}>
        <Sparkles aria-hidden />
        {copy.button}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>{copy.button}</DialogTitle>
            <DialogDescription>{copy.intro}</DialogDescription>
          </DialogHeader>
          {open ? <HelpForm {...props} onClose={() => setOpen(false)} /> : null}
        </DialogContent>
      </Dialog>
    </>
  )
}

function HelpForm({ brandId, caption, platform, onCaption, onFirstComment, onHashtags, onClose }: Props & { onClose: () => void }) {
  const { dict } = useI18n()
  const copy = dict.writingHelp
  const { workspaceId } = useApp()
  const [task, setTask] = useState<AiTask>(caption.trim() ? 'rewrite' : 'caption')
  const [instructions, setInstructions] = useState('')
  const generate = useMutation({
    mutationFn: () => aiApi.generate(workspaceId, { brand_id: brandId, task, text: caption, instructions: instructions.trim(), ...(platform ? { platform } : {}) }),
  })
  // The model needs something to work from.
  const empty = !caption.trim() && !instructions.trim()
  const use = (result: AiResult) => {
    if (task === 'first_comment') onFirstComment(result.text)
    else if (task === 'hashtags') onHashtags(parseHashtagInput(result.text))
    else if (task === 'cta') onCaption([caption.trim(), result.text].filter(Boolean).join('\n\n'))
    else onCaption(result.text)
    onClose()
  }
  return (
    <div className="grid gap-4">
      <Field label={copy.task}>
        {(control) => (
          <NativeSelect {...control} className="w-full" value={task} onChange={(event) => setTask(event.target.value as AiTask)}>
            {TASKS.map((value) => (
              <NativeSelectOption key={value} value={value}>
                {dict.aiPage.tasks[value]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </Field>
      <Field label={copy.instructions} hint={copy.instructionsHint} optional>
        {(control) => <Textarea {...control} rows={3} value={instructions} maxLength={2000} onChange={(event) => setInstructions(event.target.value)} />}
      </Field>
      {empty ? <p className="text-sm text-muted-foreground">{copy.needInput}</p> : null}
      <FormError message={generate.isError ? errorMessage(generate.error, dict) : null} />
      <Button type="button" className="justify-self-start" disabled={generate.isPending || empty} aria-busy={generate.isPending} onClick={() => generate.mutate()}>
        <Waiting pending={generate.isPending} icon={<Sparkles aria-hidden />}>{generate.data ? copy.again : copy.suggest}</Waiting>
      </Button>
      {generate.data ? <Suggestion result={generate.data} onUse={() => use(generate.data)} /> : null}
    </div>
  )
}

function Suggestion({ result, onUse }: { result: AiResult; onUse: () => void }) {
  const { dict, t } = useI18n()
  const copy = dict.writingHelp
  const kinds = copy.issueKinds as Record<string, string>
  return (
    <section aria-label={copy.suggestion} className="space-y-3">
      <p dir="auto" className="rounded-md border border-border bg-muted/40 p-3 text-sm whitespace-pre-wrap">{result.text}</p>
      {result.issues.length > 0 ? (
        <div role="alert" className="space-y-1 rounded-md border border-warning/30 bg-warning-subtle px-3 py-2 text-sm text-warning-subtle-foreground">
          <p className="flex items-center gap-2 font-medium">
            <TriangleAlert className="size-4 shrink-0" aria-hidden />
            {copy.check}
          </p>
          <ul className="list-disc ps-6">
            {result.issues.map((issue, index) => (
              <li key={index}>
                {kinds[issue.kind] ?? issue.kind}: <bdi className="font-semibold">{issue.text}</bdi>
              </li>
            ))}
          </ul>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{copy.noIssues}</p>
      )}
      {result.truncated ? <p className="text-sm text-warning-subtle-foreground">{copy.truncated}</p> : null}
      <p className="text-xs text-muted-foreground">{t(copy.madeBy, { model: result.model })}</p>
      <Button type="button" onClick={onUse}>
        <Check aria-hidden />
        {copy.use}
      </Button>
    </section>
  )
}
