'use client'

import { Fragment } from 'react'

import { useApp } from './app-context'

/** Starts a page anew in another workspace: what was typed or opened in the last one belongs to that one. */
export function PerWorkspace({ children }: { children: React.ReactNode }) {
  const { workspaceId } = useApp()
  return <Fragment key={workspaceId}>{children}</Fragment>
}
