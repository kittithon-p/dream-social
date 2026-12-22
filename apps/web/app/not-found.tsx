'use client'

import Link from 'next/link'

import { Illustration } from '@/components/common/illustration'
import { useI18n } from '@/components/providers/i18n-provider'

export default function NotFound() {
  const { dict } = useI18n()
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-4 px-6">
      <Illustration name="not-found" eager />
      <p className="font-mono text-sm text-muted-foreground">404</p>
      <h1 className="text-2xl font-semibold">{dict.notFound.title}</h1>
      <Link href="/dashboard" className="text-sm font-medium text-primary underline-offset-4 hover:underline">
        {dict.notFound.back}
      </Link>
    </main>
  )
}
