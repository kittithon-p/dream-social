'use client'

import { useQuery } from '@tanstack/react-query'

import { useApp } from '@/components/app/app-context'
import { Field } from '@/components/common/field'
import { ErrorState, LoadingState } from '@/components/common/states'
import { useI18n } from '@/components/providers/i18n-provider'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { contentApi } from '@/lib/api/content-endpoints'
import { contentKeys } from '@/lib/api/content-keys'
import type { SocialAccount } from '@/lib/api/content-schemas'
import { unreadable } from '@/lib/api/query-state'

/** One board choice per selected Pinterest account (target option board_id). */
export function PinterestBoards({ accounts, values, onChange }: { accounts: SocialAccount[]; values: Record<string, string>; onChange: (accountId: string, boardId: string) => void }) {
  return (
    <>
      {accounts.map((account) => (
        <BoardSelect key={account.id} account={account} value={values[account.id] ?? ''} onChange={(boardId) => onChange(account.id, boardId)} />
      ))}
    </>
  )
}

function BoardSelect({ account, value, onChange }: { account: SocialAccount; value: string; onChange: (boardId: string) => void }) {
  const { dict, t } = useI18n()
  const { workspaceId } = useApp()
  const boards = useQuery({
    queryKey: [...contentKeys.socialAccountsRoot(workspaceId), account.id, 'boards'],
    queryFn: () => contentApi.socialAccounts.pinterestBoards(workspaceId, account.id),
    staleTime: 5 * 60_000,
  })
  if (boards.isPending) return <LoadingState rows={1} />
  if (unreadable(boards)) return <ErrorState compact error={boards.error} onRetry={() => void boards.refetch()} />
  return (
    <Field label={t(dict.directConnect.board, { account: account.display_name })} hint={boards.data.length === 0 ? dict.directConnect.noBoards : undefined} required>
      {(control) => (
        <NativeSelect {...control} className="w-full" value={value} onChange={(event) => onChange(event.target.value)}>
          <NativeSelectOption value="">{dict.directConnect.pickBoard}</NativeSelectOption>
          {value && !boards.data.some((board) => board.id === value) ? <NativeSelectOption value={value}>{value}</NativeSelectOption> : null}
          {boards.data.map((board) => (
            <NativeSelectOption key={board.id} value={board.id}>
              {board.name}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      )}
    </Field>
  )
}
