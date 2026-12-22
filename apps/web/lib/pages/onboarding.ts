export type SetupStep = 'brand' | 'account' | 'post' | 'publish'

export interface SetupProgress {
  steps: { key: SetupStep; done: boolean }[]
  /** First step still to do, or null when the workspace is set up. */
  next: SetupStep | null
}

/** A new workspace needs a brand, then an account to publish to, then a first post, then that post published. */
export function setupProgress(counts: { brands: number; accounts: number; posts: number; published: number }): SetupProgress {
  const steps: SetupProgress['steps'] = [
    { key: 'brand', done: counts.brands > 0 },
    { key: 'account', done: counts.accounts > 0 },
    { key: 'post', done: counts.posts > 0 },
    { key: 'publish', done: counts.published > 0 },
  ]
  return { steps, next: steps.find((step) => !step.done)?.key ?? null }
}
