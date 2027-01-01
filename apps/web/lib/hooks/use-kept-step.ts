import { useEffect, useEffectEvent, useState } from 'react'

/**
 * A step pressed while the page was saving itself. It is kept and done once, as soon as that save has answered: two
 * writes never run at the same time, and `run` then sees the version the save gave. After a save that failed the step
 * runs as well and makes its own save, as it would without the autosave. Only a version conflict drops it: the person
 * is asked what to do with the two versions first, and nothing goes out before.
 */
export function useKeptStep<Step extends string>(saving: boolean, conflict: boolean, run: (step: Step) => void): [Step | null, (step: Step) => void] {
  const [kept, setKept] = useState<Step | null>(null)
  const done = useEffectEvent((step: Step) => {
    setKept(null)
    if (!conflict) run(step)
  })
  useEffect(() => {
    if (kept === null || saving) return
    // After this render: the step changes state of its own.
    const id = window.setTimeout(() => done(kept))
    return () => window.clearTimeout(id)
  }, [kept, saving])
  return [kept, setKept]
}
