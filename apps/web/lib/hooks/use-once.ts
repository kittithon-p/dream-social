import { useCallback, useEffect, useRef } from 'react'

/**
 * For a request that can work only once, such as using up the link of an invitation. When the page it leads to was
 * stopped while loading, another press opens that page again with the same answer instead of sending the request again,
 * which would say that the link was used.
 */
export function useOnce<V, R>(send: (values: V) => Promise<R>): (values: V) => Promise<R> {
  const latest = useRef(send)
  const worked = useRef<{ answer: R } | null>(null)
  useEffect(() => {
    latest.current = send
  }, [send])
  return useCallback(async (values) => (worked.current ??= { answer: await latest.current(values) }).answer, [])
}
