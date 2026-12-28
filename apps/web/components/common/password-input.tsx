'use client'

import { Eye, EyeOff } from 'lucide-react'
import { createContext, forwardRef, useContext, useState } from 'react'

import { useI18n } from '@/components/providers/i18n-provider'
import { Input } from '@/components/ui/input'

/** True where the fields are kept but off the screen (another tab is open): a password somebody made readable is covered again. */
export const PasswordsOffScreen = createContext(false)

export const PasswordInput = forwardRef<HTMLInputElement, Omit<React.ComponentProps<'input'>, 'type'>>(function PasswordInput(props, ref) {
  const { dict } = useI18n()
  const [visible, setVisible] = useState(false)
  const offScreen = useContext(PasswordsOffScreen)
  if (offScreen && visible) setVisible(false)
  return (
    <div className="relative">
      <Input ref={ref} type={visible ? 'text' : 'password'} className="pe-11" {...props} />
      <button
        type="button"
        onClick={() => setVisible((value) => !value)}
        aria-label={visible ? dict.common.hidePassword : dict.common.showPassword}
        aria-pressed={visible}
        className="absolute inset-y-0 end-0 flex w-10 items-center justify-center rounded-e-md text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ring"
      >
        {visible ? <EyeOff className="size-4" aria-hidden /> : <Eye className="size-4" aria-hidden />}
      </button>
    </div>
  )
})
