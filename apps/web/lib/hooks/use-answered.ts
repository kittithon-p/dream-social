'use client'

import { useState } from 'react'

/**
 * `value` as it was when the answer on screen was asked for. While the previous answer is still shown for
 * a new question, what is said about that answer must not follow the new question yet.
 */
export function useAnswered<T>(value: T, stale: boolean): T {
  const [answered, setAnswered] = useState(value)
  if (!stale && !Object.is(answered, value)) setAnswered(value)
  return stale ? answered : value
}
