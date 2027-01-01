// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'

const cookie = () => /(?:^|; )ds_workspace=([^;]*)/.exec(document.cookie)?.[1]

/** The store as a page that has just been loaded gets it. */
async function openPage() {
  vi.resetModules()
  return (await import('@/lib/stores/workspace-store')).useWorkspaceStore
}

beforeEach(() => {
  document.cookie = 'ds_workspace=; Path=/; Max-Age=0'
  localStorage.clear()
})

describe('the brand somebody chose who never chose a workspace, because there is only one', () => {
  it('is found again by the next page', async () => {
    const store = await openPage()
    store.getState().setBrand('b1')
    expect(cookie()).toBe(':b1')
    expect((await openPage()).getState()).toMatchObject({ workspaceId: null, brandId: 'b1' })
  })

  it('is taken over from what an earlier version kept', async () => {
    localStorage.setItem('dream-social:workspace', JSON.stringify({ state: { workspaceId: null, brandId: 'b1' }, version: 0 }))
    expect((await openPage()).getState()).toMatchObject({ workspaceId: null, brandId: 'b1' })
    expect(cookie()).toBe(':b1')
  })

  it('goes when all brands are chosen again', async () => {
    const store = await openPage()
    store.getState().setBrand('b1')
    store.getState().setBrand('all')
    expect(cookie()).toBeUndefined()
  })

  it('does not follow into a workspace that is chosen later', async () => {
    const store = await openPage()
    store.getState().setBrand('b1')
    store.getState().setWorkspace('w2')
    expect(cookie()).toBe('w2:all')
  })
})
