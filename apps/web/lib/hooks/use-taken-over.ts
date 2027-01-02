import { useSyncExternalStore } from 'react'

const NEVER = () => () => {}

/** False on the page the server drew and until React has taken it over; true from the first picture of a page opened later. */
export function useTakenOver(): boolean {
  return useSyncExternalStore(
    NEVER,
    () => true,
    () => false,
  )
}
