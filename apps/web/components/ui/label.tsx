"use client"

import * as React from "react"
import { cn } from "@/lib/utils"
import { Label as LabelPrimitive } from "radix-ui"

function Label({
  className,
  ...props
}: React.ComponentProps<typeof LabelPrimitive.Root>) {
  return (
    <LabelPrimitive.Root
      data-slot="label"
      className={cn(
        "flex items-center gap-2 text-sm leading-none font-medium select-none group-data-[disabled=true]:pointer-events-none group-data-[disabled=true]:opacity-50 group-data-[disabled=true]:transition-opacity group-data-[disabled=true]:delay-400 peer-disabled:cursor-not-allowed peer-disabled:opacity-50 peer-disabled:transition-opacity peer-disabled:delay-400",
        className
      )}
      {...props}
    />
  )
}

export { Label }
