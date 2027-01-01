'use client'

import * as React from "react"
import { useFieldError } from "@/components/ui/use-field-error"
import { cn } from "@/lib/utils"

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  const field = useFieldError<HTMLInputElement>(props)
  return (
    <>
    <input
      type={type}
      data-slot="input"
      dir={type === 'url' || type === 'email' || type === 'number' || type === 'password' ? 'ltr' : 'auto'}
      className={cn(
        "h-9 w-full min-w-0 rounded-md border border-input bg-transparent px-3 py-1 text-base transition-[color,box-shadow] outline-none selection:bg-primary selection:text-primary-foreground file:inline-flex file:h-7 file:border-0 file:bg-transparent file:text-sm file:font-medium file:text-foreground placeholder:text-muted-foreground disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50 disabled:transition-opacity disabled:delay-400 md:text-sm dark:bg-input/30",
        "focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
        // Date and time fields keep the focus on their inner parts, which does not count as the field being focused.
        "focus-within:border-ring focus-within:ring-[3px] focus-within:ring-ring/50",
        "aria-invalid:border-destructive aria-invalid:ring-destructive/20 dark:aria-invalid:ring-destructive/40",
        className
      )}
      {...props}
      {...field.attributes}
    />
    {field.message ? <p id={field.id} role="alert" className="text-xs text-destructive">{field.message}</p> : null}
    </>
  )
}

export { Input }
