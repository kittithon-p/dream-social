import { redirect } from 'next/navigation'

/** Failure notifications link to one rule; the list shows it with its history. */
export default async function Page({ params }: { params: Promise<{ automationId: string }> }) {
  redirect(`/automation?history=${encodeURIComponent((await params).automationId)}`)
}
