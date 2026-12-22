'use client'

import { Smile } from 'lucide-react'
import { useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'

/** Curated emoji set (no heavy picker dependency): common for TCAS/education and health content. */
export const EMOJI_GROUPS = {
  smileys: ['😀', '😄', '😊', '🥰', '😍', '🤩', '😎', '🤔', '😅', '😂', '🥹', '😢', '😮', '🥳', '😴', '🙏'],
  hands: ['👍', '👏', '🙌', '👉', '👇', '☝️', '✌️', '🤝', '💪', '✋', '👋', '🫶'],
  education: ['🎓', '📚', '📖', '✏️', '📝', '🏫', '🧑‍🎓', '📅', '⏰', '🗓️', '📌', '🔔', '🏆', '🎯', '💡', '🧠'],
  health: ['🩺', '💊', '🏃', '🧘', '🥗', '🍎', '💧', '😷', '❤️‍🩹', '🫀', '🦷', '🛌'],
  objects: ['📣', '📢', '🔗', '📎', '💻', '📱', '🎉', '🎁', '⭐', '🔥', '✨', '📈'],
  symbols: ['✅', '❌', '⚠️', '❗', '❓', '➡️', '⬇️', '🆕', '🆓', '💯', '🔴', '🟢', '🔵', '❤️', '💙', '💚'],
} as const

type GroupKey = keyof typeof EMOJI_GROUPS

export function EmojiPicker({ onPick, disabled = false }: { onPick: (emoji: string) => void; disabled?: boolean }) {
  const { dict } = useI18n()
  const [open, setOpen] = useState(false)
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button type="button" variant="ghost" size="sm" disabled={disabled} aria-label={dict.composer.emoji}>
          <Smile aria-hidden />
          <span className="hidden sm:inline">{dict.composer.emoji}</span>
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="max-h-80 w-80 overflow-y-auto p-3">
        {(Object.keys(EMOJI_GROUPS) as GroupKey[]).map((group) => (
          <div key={group} role="group" aria-label={dict.composer.emojiGroups[group]} className="mb-2">
            <p className="mb-1 text-xs font-medium text-muted-foreground">{dict.composer.emojiGroups[group]}</p>
            <div className="grid grid-cols-8 gap-0.5">
              {EMOJI_GROUPS[group].map((emoji) => (
                <button
                  key={emoji}
                  type="button"
                  className="flex size-8 items-center justify-center rounded text-lg hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring"
                  onClick={() => {
                    onPick(emoji)
                    setOpen(false)
                  }}
                >
                  <span aria-hidden>{emoji}</span>
                  <span className="sr-only">{emoji}</span>
                </button>
              ))}
            </div>
          </div>
        ))}
      </PopoverContent>
    </Popover>
  )
}
