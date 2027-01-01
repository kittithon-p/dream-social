/**
 * For a tab (or anything else that opens something with data of its own): ask when the pointer or the keyboard gets
 * there, so the answer is there when it opens. Only reads; what is still fresh is not asked again.
 */
export function onReach(ask: () => unknown) {
  const run = () => void ask()
  return { onPointerEnter: run, onFocus: run }
}
