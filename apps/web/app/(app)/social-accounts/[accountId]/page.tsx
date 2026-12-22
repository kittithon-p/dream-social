import { redirect } from 'next/navigation'

/** Notification and email links point at one account; the list shows its health. */
export default function Page() {
  redirect('/social-accounts')
}
