import { useEffect, useRef, type RefObject } from 'react'

/** True once the component is gone. An answer that comes late must not take the person away from where they are now. */
export function useLeft(): RefObject<boolean> {
  const left = useRef(false)
  useEffect(() => {
    left.current = false
    return () => {
      left.current = true
    }
  }, [])
  return left
}
