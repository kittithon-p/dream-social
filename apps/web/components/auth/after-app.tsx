'use client'

import { useEffect } from 'react'

import { reloadAfterApp } from '@/lib/auth-redirect'

/** A sign-in page that was reached inside the app's document is loaded anew. */
export function AfterApp() {
  useEffect(reloadAfterApp, [])
  return null
}
